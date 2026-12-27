"""own_camera.py with a pretend app at the other end:   python3 -m unittest test_own_camera     (needs aiohttp)"""

import asyncio
import json
import socket
import threading
import unittest

from aiohttp import ClientSession, web

import own_camera


class App:
    """The app's end: counts how often the camera is opened, and does as it is told."""
    def __init__(self):
        self.opened = 0
        self.closed = threading.Event()

    def door(self):
        mine, theirs = socket.socketpair()
        self.opened += 1
        self.closed.clear()
        threading.Thread(target=self.run, args=(mine,), daemon=True).start()
        return theirs

    def run(self, mine):
        recording, lines = False, mine.makefile("rb")

        def piece(kind, data):
            mine.sendall(kind + len(data).to_bytes(4, "big") + data)

        def camera():
            piece(b"J", json.dumps({"camera": {"name": "iPad", "state": {"connected": True, "recording": recording}}}).encode())
        camera()
        piece(b"P", b"\xff\xd8 one")
        for line in lines:
            asked = json.loads(line)
            if asked["do"] == "record":
                recording = asked["on"]
                camera()
                piece(b"J", json.dumps({"n": asked["n"]}).encode())
            else:
                piece(b"J", json.dumps({"n": asked["n"], "error": "Stop recording first"} if recording else {"n": asked["n"], "note": "Done"}).encode())
        self.closed.set()


class Test(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        self.app = App()
        self.camera = own_camera.OwnCamera("This iPad", self.app.door)
        self.runner = web.AppRunner(self.camera.app(), shutdown_timeout=0.1)
        await self.runner.setup()
        site = web.TCPSite(self.runner, "127.0.0.1", 0)
        await site.start()
        self.at = f"http://127.0.0.1:{site._server.sockets[0].getsockname()[1]}"
        self.page = ClientSession()

    async def asyncTearDown(self):
        await self.page.close()
        await self.runner.cleanup()

    async def until(self, what, seconds=5):
        async with asyncio.timeout(seconds):
            while not what():
                await asyncio.sleep(0.02)

    async def post(self, what, **body):
        async with self.page.post(f"{self.at}/api/cameras/own/{what}", json=body) as r:
            return await r.json()

    async def test_open_only_while_someone_is_there(self):
        async with self.page.get(self.at + "/api/state") as r:
            self.assertFalse((await r.json())["cameras"][0]["state"]["connected"])
        self.assertEqual(self.app.opened, 0)
        self.assertIn("first", (await self.post("record", on=True))["error"])
        ws = await self.page.ws_connect(self.at + "/ws")
        await self.until(lambda: self.camera.camera["state"]["connected"])
        async with self.page.get(self.at + "/stream/own") as r:
            self.assertIn(b"\xff\xd8 one", await r.content.readuntil(b"one"))
        await ws.close()
        await self.until(self.app.closed.is_set)
        self.assertFalse(self.camera.camera["state"]["connected"])
        self.assertEqual(self.app.opened, 1)

    async def test_a_recording_goes_on_until_it_is_stopped(self):
        ws = await self.page.ws_connect(self.at + "/ws")
        await self.until(lambda: self.camera.camera["state"]["connected"])
        self.assertTrue((await self.post("record", on=True))["camera"]["state"]["recording"])
        self.assertEqual(await self.post("setting", key="lens", value="Back"), {"ok": False, "error": "Stop recording first"})
        await ws.close()
        await asyncio.sleep(own_camera.LINGER + 0.5)
        self.assertFalse(self.app.closed.is_set())      # nobody is watching, and it still films
        self.assertFalse((await self.post("record", on=False))["camera"]["state"]["recording"])
        await self.until(self.app.closed.is_set)

    async def test_what_makes_no_sense_is_refused(self):
        self.assertEqual((await self.post("record", on="yes"))["error"], "That wasn't a command")
        self.assertEqual((await self.post("setting", key="lens"))["error"], "That wasn't a command")


if __name__ == "__main__":
    unittest.main()
