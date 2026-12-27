"""This iPhone's or iPad's own camera, answered for Multicam the way a relay box answers for its camera. What is asked of it is in
Multicam's docs/own-camera.md, and the camera itself is in app/OwnCamera.swift.

The two talk over a pair of sockets (StudioCameraDoor in Engines.m). The app hands one out each time it is asked, opens the camera
for as long as it is held, and lets it go once it is closed. This end sends a line of JSON for each command, {"n", "do", ...}. The
app sends pieces: one letter, four bytes of length, then that many bytes. J is JSON: {"camera": as it is now} or {"n", "error"?,
"note"?}, the answer to a command. P is a picture, as a JPEG.
"""

from __future__ import annotations

import asyncio
import contextlib
import ctypes
import json
import os
import socket
from typing import Any

from aiohttp import WSMsgType, web

VERSION = "1"
BOUNDARY = "multicamframe"
LINGER = 1.5        # seconds the camera stays open once nobody is left: Multicam closes and opens again when something is changed
ID = "own"


class Refused(Exception):
    pass


def from_the_app() -> socket.socket:
    end = ctypes.CDLL(None).StudioCameraDoor()
    if end < 0:
        raise Refused("The camera can't be opened. Close Studio and open it again")
    return socket.socket(fileno=end)


class OwnCamera:
    def __init__(self, name: str, door=from_the_app) -> None:
        self.name, self.door = name, door
        self.away = {"id": ID, "name": name, "driver": "own", "driver_label": name,
                     "state": {"connected": False, "connecting": True, "note": "opening the camera", "model": name, "recording": False}}
        self.camera: dict[str, Any] = self.away
        self.viewers: set[web.WebSocketResponse] = set()
        self.picture: tuple[int, bytes] = (0, b"")
        self.came = asyncio.Condition()
        self.answers: dict[int, asyncio.Future[dict[str, Any]]] = {}
        self.asked = 0
        self.writer: asyncio.StreamWriter | None = None
        self.held: asyncio.Task[None] | None = None

    # ------------------------------------------------- the camera

    async def hold(self) -> None:
        """Keeps the camera open for as long as somebody is there."""
        try:
            while self.viewers:
                try:
                    reader, self.writer = await asyncio.open_unix_connection(sock=self.door())
                except (Refused, OSError) as e:
                    await self.changed({**self.away, "state": {**self.away["state"], "connecting": False, "error": str(e), "note": str(e)}})
                    await asyncio.sleep(3)
                    continue
                reading = asyncio.ensure_future(self.read(reader))
                try:
                    while not reading.done():
                        if not self.viewers and not self.camera["state"].get("recording"):
                            await asyncio.sleep(LINGER)
                            if not self.viewers and not self.camera["state"].get("recording"):
                                break
                        await asyncio.wait([reading], timeout=0.2)
                finally:
                    reading.cancel()
                    self.writer.close()
                    self.writer = None
                    for waiting in self.answers.values():
                        if not waiting.done():
                            waiting.set_exception(Refused("The camera was closed"))
                    self.answers.clear()
                    self.picture = (self.picture[0], b"")
                    await self.changed(self.away)
        finally:
            self.held = None
            if self.viewers:            # one came just as it was let go
                self.held = asyncio.ensure_future(self.hold())

    async def read(self, reader: asyncio.StreamReader) -> None:
        with contextlib.suppress(asyncio.IncompleteReadError, ConnectionError):
            while True:
                head = await reader.readexactly(5)
                data = await reader.readexactly(int.from_bytes(head[1:], "big"))
                if head[:1] == b"P":
                    async with self.came:
                        self.picture = (self.picture[0] + 1, data)
                        self.came.notify_all()
                    continue
                said = json.loads(data)
                if "camera" in said:
                    await self.changed({**said["camera"], "id": ID})
                waiting = self.answers.pop(said.get("n", 0), None)
                if waiting is not None and not waiting.done():
                    waiting.set_result(said)

    async def changed(self, camera: dict[str, Any]) -> None:
        self.camera = camera
        for ws in list(self.viewers):
            with contextlib.suppress(ConnectionError, RuntimeError):
                await ws.send_json({"type": "camera", "camera": camera})

    async def ask(self, do: str, **more: Any) -> dict[str, Any]:
        if self.writer is None:
            raise Refused("Turn the camera on first")
        self.asked += 1
        n, answer = self.asked, asyncio.get_running_loop().create_future()
        self.answers[n] = answer
        self.writer.write(json.dumps({"n": n, "do": do, **more}).encode() + b"\n")
        try:
            said = await asyncio.wait_for(answer, 20)
        except asyncio.TimeoutError:
            raise Refused("The camera didn't answer") from None
        finally:
            self.answers.pop(n, None)
        if said.get("error"):
            raise Refused(said["error"])
        return said

    # ------------------------------------------------- what Multicam asks

    async def ping(self, _request: web.Request) -> web.Response:
        return web.json_response({"app": "own-camera", "version": VERSION})

    async def state(self, _request: web.Request) -> web.Response:
        return web.json_response({"type": "snapshot", "version": VERSION, "cameras": [self.camera]})

    async def ws(self, request: web.Request) -> web.WebSocketResponse:
        ws = web.WebSocketResponse(heartbeat=20)
        await ws.prepare(request)
        await ws.send_json({"type": "snapshot", "version": VERSION, "cameras": [self.camera]})
        self.viewers.add(ws)
        if self.held is None:
            self.held = asyncio.ensure_future(self.hold())
        try:
            async for message in ws:
                if message.type == WSMsgType.ERROR:
                    break
        finally:
            self.viewers.discard(ws)
        return ws

    async def stream(self, request: web.Request) -> web.StreamResponse:
        answer = web.StreamResponse(headers={"Content-Type": f"multipart/x-mixed-replace; boundary={BOUNDARY}", "Cache-Control": "no-store"})
        await answer.prepare(request)
        shown = 0
        with contextlib.suppress(ConnectionError):
            while True:
                async with self.came:       # a slow viewer misses pictures, and never falls behind
                    await self.came.wait_for(lambda: self.picture[0] != shown and self.picture[1])
                    shown, jpeg = self.picture
                await answer.write(f"--{BOUNDARY}\r\nContent-Type: image/jpeg\r\nContent-Length: {len(jpeg)}\r\n\r\n".encode() + jpeg + b"\r\n")
        return answer

    async def command(self, request: web.Request) -> web.Response:
        try:
            body = await request.json()
            if not isinstance(body, dict):
                raise ValueError
            if request.path.endswith("/record"):
                if not isinstance(body.get("on"), bool):
                    raise ValueError
                said = await self.ask("record", on=body["on"])
            else:
                said = await self.ask("set", key=str(body["key"]), value=str(body["value"]))
        except (ValueError, KeyError):
            return web.json_response({"ok": False, "error": "That wasn't a command"}, status=400)
        except Refused as e:
            return web.json_response({"ok": False, "error": str(e)})
        return web.json_response({"ok": True, "camera": self.camera, **({"note": said["note"]} if said.get("note") else {})})

    def app(self) -> web.Application:
        app = web.Application()
        app.add_routes([
            web.get("/api/ping", self.ping),
            web.get("/api/state", self.state), web.get("/ws", self.ws), web.get(f"/stream/{ID}", self.stream),
            web.post(f"/api/cameras/{ID}/record", self.command), web.post(f"/api/cameras/{ID}/setting", self.command)])
        return app


async def serve() -> None:
    host, _, port = os.environ["GORILLAGEAR_OWN_CAMERA"].rpartition(":")
    runner = web.AppRunner(OwnCamera(f"This {os.environ.get('GORILLAGEAR_DEVICE', 'device')}").app(), access_log=None)
    await runner.setup()
    await web.TCPSite(runner, host, int(port)).start()       # this device only: nobody else on the Wi-Fi can turn its camera on
    await asyncio.Event().wait()


def main() -> None:
    asyncio.run(serve())
