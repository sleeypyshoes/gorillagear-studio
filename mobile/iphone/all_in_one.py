"""PiPrompter and Multicam in one Python, each in a thread of its own: an iPhone app can't start other programs."""

import asyncio
import os
import runpy
import signal
import sys
import threading
import time
import traceback
from pathlib import Path

code = Path(sys.argv[1])
sys.path[:0] = [str(code / "piprompter"), str(code / "multicam")]


def not_here(*_a, **_k):
    raise NotImplementedError       # only a program's first thread can be told of signals; Windows refuses in the same way


asyncio.SelectorEventLoop.add_signal_handler = not_here
signal.signal = lambda *_a: None
os.environ["GORILLAGEAR_VOSK"] = ""


def piprompter() -> None:
    import start
    folder = start.home()
    folder.mkdir(parents=True, exist_ok=True)
    os.chdir(folder)
    start.first_settings()
    from autocue.main import main
    main()


def multicam() -> None:
    runpy.run_module("multicam", run_name="__main__", alter_sys=False)


def run(what, argv: list[str]) -> None:
    sys.argv = argv
    try:
        what()
    except BaseException:       # noqa: BLE001 - said, whatever it was
        traceback.print_exc()
    print(f"PROBE {what.__name__} stopped", flush=True)


def hear() -> None:
    import ctypes
    lib = ctypes.CDLL(None)
    lib.vosk_model_new.restype = ctypes.c_void_p
    model = lib.vosk_model_new(os.environ["PROBE_MODEL"].encode())
    print("PROBE speech model", "loaded" if model else "failed", flush=True)


for name in ("numpy", "aiohttp", "PIL._imaging", "ssl", "sqlite3"):
    try:
        __import__(name)
        print("PROBE import", name, "ok", flush=True)
    except Exception as e:      # noqa: BLE001
        print("PROBE import", name, "failed:", e, flush=True)

try:
    hear()
except Exception as e:      # noqa: BLE001
    print("PROBE speech failed:", e, flush=True)
threading.Thread(target=run, args=(piprompter, ["piprompter"]), daemon=True).start()
time.sleep(8)       # they share one sys.argv
threading.Thread(target=run, args=(multicam, ["multicam", "--config", str(Path.home() / ".multicam/config.json")]), daemon=True).start()
while True:
    time.sleep(60)
