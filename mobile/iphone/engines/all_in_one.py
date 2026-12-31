"""Starts PiPrompter and Multicam on an iPhone, in one Python:   all_in_one.py <the folder their code is in>

An iPhone app can't start other programs, so each has a thread here. phone.py does this on Android, where each has a program.
"""

from __future__ import annotations

import os

# A real iPhone or iPad ends an app at once for this one call (the simulator doesn't). Without it, both asyncio and aiohttp send a file
# piece by piece themselves. Before all other imports, as some look for it only then.
del os.sendfile

import argparse
import asyncio
import contextlib
import runpy
import signal
import sys
import threading
import traceback
from pathlib import Path

import door
import video

code = Path(sys.argv[1])
words: dict[int, list[str]] = {}         # each one's own command line, by thread


def alone() -> None:
    """What a program may do to its whole self, and one of several in a program may not."""
    def no_signals(*_a, **_k):
        raise NotImplementedError       # Windows says the same, and both know what to do then

    asyncio.SelectorEventLoop.add_signal_handler = no_signals
    signal.signal = lambda *_a: None
    kill = os.kill

    def not_all(pid: int, number: int) -> None:
        if pid == os.getpid() and number:       # how one of them stops or restarts itself. Here it would close all of Studio
            print("Not stopped: it shares this app with the others", flush=True)
            return
        kill(pid, number)

    os.kill = not_all
    parse = argparse.ArgumentParser.parse_args
    argparse.ArgumentParser.parse_args = lambda self, args=None, namespace=None: parse(
        self, words.get(threading.get_ident()) if args is None else args, namespace)


def piprompter() -> None:
    import start        # its installed app's own start
    folder = start.home()
    folder.mkdir(parents=True, exist_ok=True)
    os.chdir(folder)
    start.first_settings()
    from autocue.main import main
    words[threading.get_ident()] = []
    main()


def multicam() -> None:
    words[threading.get_ident()] = ["--config", str(Path.home() / ".multicam/config.json")]
    runpy.run_module("multicam", run_name="__main__", alter_sys=False)


def own_camera() -> None:
    import own_camera as camera
    camera.main()


def run(what) -> None:
    try:
        what()
    except BaseException:       # noqa: BLE001 - said, whatever it was
        traceback.print_exc()
    print(what.__name__, "stopped", flush=True)


async def filmed() -> str:
    """This device's own camera (a pretend one in the simulator), all the way from Multicam's button to PiPrompter's sessions."""
    import aiohttp
    clips, sessions, at = Path(os.environ["GORILLAGEAR_OWN_CLIPS"]), Path(os.environ["PIPROMPTER_HOME"]) / "takes", "http://127.0.0.1:8080"
    async with aiohttp.ClientSession() as ask:
        async def camera() -> dict:
            async with ask.get(at + "/api/state") as r:
                return next((c for c in (await r.json())["cameras"] if c["driver"] == "device"), {})

        async def until(what, seconds: float):
            for _ in range(int(seconds * 2)):
                with contextlib.suppress(aiohttp.ClientError, asyncio.TimeoutError):
                    if got := await what():
                        return got
                await asyncio.sleep(0.5)
            return None

        async def post(what: str, **body) -> dict:
            async with ask.post(f"{at}/api/cameras/{own['id']}/{what}", json=body) as r:
                return await r.json(content_type=None)

        own = await until(camera, 120)
        if not own:
            return "is not in Multicam's list"
        if own["state"]["connected"]:
            return "was on before anyone turned it on"
        await post("enabled", on=True)

        async def ready() -> bool:
            return (await camera())["state"]["connected"]
        if not await until(ready, 20):
            return f"didn't open: {(await camera())['state']}"
        async with ask.get(f"{at}/stream/{own['id']}") as r:
            got = await asyncio.wait_for(r.content.readexactly(20000), 20)
            if b"\xff\xd8" not in got:
                return "sends no picture"
        said = await post("setting", key="lens", value="Back")
        lenses = next((e for e in (await camera())["state"]["extra"] if e["key"] == "lens_zoom"), None)
        if not said.get("ok") or not lenses or lenses["options"] != ["0.5×", "1×"]:
            return f"didn't flip to the back and its two lenses: {said} {lenses}"
        said = await post("record", on=True)
        if not said.get("ok"):
            return f"didn't record: {said}"
        await asyncio.sleep(6)
        flipped, zoomed = await post("setting", key="lens", value="Front"), await post("setting", key="lens_zoom", value="0.5×")
        if flipped.get("ok") or not zoomed.get("ok"):
            return f"while recording, the flip said {flipped} and the lens {zoomed}"
        await asyncio.sleep(6)
        said = await post("record", on=False)
        if not said.get("ok"):
            return f"didn't stop: {said}"

        async def filed() -> list[Path]:
            return [p for p in sessions.resolve().rglob("*.mov") if p.stat().st_size > 10000]
        found = await until(filed, 150)
        await post("enabled", on=False)
        if not found:
            return f"filmed, and it was not put with a session: {[str(p) for p in clips.rglob('*')]}"
        left = [p.name for p in clips.rglob("*.mov")]
        if left:
            return f"is kept twice: {left}"
        did, said = await edited(ask, found[0])
        return f"{'ok ' if did else ''}{found[0].relative_to(sessions.resolve())}, and {said}"


async def edited(ask, clip: Path) -> tuple[bool, str]:
    """
    The edit of it, by PiPrompter's own queue, as its Make button and Studio's Try again ask for it. It was a program of its own, which an
    iPad refuses (27 December). A clip with no prompter sound is passed over there, so then the edit is also made straight away. Nobody
    speaks here: what works ends with no read being heard.
    """
    from autocue.conform import apart
    silent = "none of the reads was heard"
    at = "http://127.0.0.1:8000/jobs"

    async def job() -> dict:
        async with ask.get(at) as r:
            jobs = (await r.json())["jobs"]
        return next((j for j in jobs if (root := j["facts"].get("session") or j["facts"].get("shoot")) and Path(root).resolve() in clip.resolve().parents), {})
    if not (found := await job()):
        return False, "PiPrompter has no job for it"
    async with ask.post(at, json={"stamp": found["stamp"], "stage": "conform"}) as r:
        if r.status != 200 and "Already at it" not in (why := await r.text()):       # it had begun by itself, as it may
            return False, f"the edit wasn't taken on: {why}"
    for _ in range(240):
        edit = (await job())["stages"]["conform"]
        if edit["state"] in ("done", "failed", "skipped"):
            break
        await asyncio.sleep(0.5)
    said = f"its edit in the queue is {edit['state']}: {edit['message']}"
    if edit["state"] != "skipped":
        return edit["state"] == "done" or silent in edit["message"], said
    session = next((p.parent for p in clip.parents if p.name == "Footage"), clip.parent)
    try:
        return True, f"{said}. Straight away: {(await apart.make(session, edits=session.parent, without=[], alone='all')).name}"
    except Exception as why:        # noqa: BLE001 - said, whatever it was
        return silent in str(why), f"{said}. Straight away: {why!r}"


async def reached() -> str:
    """A laptop takes a shoot over from PiPrompter here ("Fetch from another device"): not before others are let in, and then it can."""
    from urllib.parse import urlsplit

    import aiohttp
    here = "http://127.0.0.1:8000"
    async with aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=10)) as ask:
        async with ask.get(here + "/remote-address") as r:
            at = urlsplit((await r.json())["url"])

        async def alone() -> bool:
            async with ask.get(f"http://{at.hostname}:8000/ping") as r:
                return "here_alone" in await r.text()

        async def let(on: bool) -> int:
            async with ask.post(here + "/camera-access", json={"do": "others", "on": on}) as r:
                return r.status
        if at.hostname in (None, "127.0.0.1", "localhost"):
            return f"says no address on the network: {at.geturl()}"
        before, said, after, back = await alone(), await let(True), await alone(), await let(False)
        return "ok" if (before, said, after, back) == (True, 200, False, 200) else f"gave {before} {said} {after} {back}"


def tell(*what: object) -> None:
    """In one go and on a line of its own: print sends a line in pieces, and what another thread says came in between (31 December)."""
    os.write(1, ("\nTRIED " + " ".join(map(str, what)) + "\n").encode())


def tried() -> None:
    """For try_it.sh: do the speech engine and the microphone work in here?"""
    import time

    import sounddevice
    import vosk
    try:
        vosk.Model(str(next(p for p in Path(os.environ["AUTOCUE_MODELS"]).iterdir() if p.is_dir())))
        tell("speech ok")
        import subprocess
        made = str(Path.home() / "tried.mp4")
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=d=2", "-f", "lavfi", "-i", "sine=d=2", "-c:v", "h264_videotoolbox",
                        "-allow_sw", "1", "-b:v", "1M", "-pix_fmt", "yuv420p", made], check=True)
        said = subprocess.run(["ffprobe", "-v", "error", "-count_frames", "-show_entries", "stream=codec_name,nb_read_frames", "-of", "csv=p=0", made],
                              capture_output=True, text=True, check=True).stdout.split()
        tell("video", "ok" if "h264,50" in said and len(said) == 2 else "gave", said)

        async def heard() -> int:
            tool = await asyncio.create_subprocess_exec("ffmpeg", "-v", "error", "-i", made, "-map", "0:a", "-ar", "8000", "-f", "s16le", "-", stdout=subprocess.PIPE)
            return len((await tool.communicate())[0]) if not tool.returncode else 0

        size = asyncio.run(heard())
        tell("video in asyncio", "ok" if 31000 < size < 33000 else "gave", size)
        tell("sound", [d["name"] for d in sounddevice.query_devices()])
        got: list[int] = []
        microphone = sounddevice.RawInputStream(16000, 1600, channels=1, callback=lambda data, *_: got.append(len(data)))
        microphone.start()
        time.sleep(3)
        microphone.close()
        tell("microphone", "ok" if len(got) > 20 and set(got) == {3200} else "gave", len(got), "blocks")
        speaker = sounddevice.RawOutputStream(16000, channels=1)
        began = time.monotonic()
        speaker.write(bytes(32000))
        speaker.stop()
        speaker.close()
        tell("speaker", "ok" if 0.8 < time.monotonic() - began < 15 else "took", round(time.monotonic() - began, 1))
        tell("camera", asyncio.run(filmed()))
        tell("network", asyncio.run(reached()))
    except Exception:      # noqa: BLE001
        traceback.print_exc()


sys.argv = ["studio"]
sys.path[:0] = [str(code / "piprompter"), str(code / "multicam")]
alone()
door.install()
video.install()
threads = [threading.Thread(target=run, args=(what,), name=what.__name__, daemon=True) for what in (own_camera, piprompter, multicam)]
for t in threads:
    t.start()
if os.environ.get("GORILLAGEAR_TRY"):
    tried()
for t in threads:
    t.join()
