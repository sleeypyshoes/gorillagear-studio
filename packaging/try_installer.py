#!/usr/bin/env python3
"""Try the one installer as a person would: install, open the hub, and open each app from it. On Windows, remove the hub too.

    python packaging/try_installer.py dist/GORILLAGEAR-Studio-Setup-X.exe        (or the .pkg, on a Mac)

It installs for real: for a build machine, not for a computer that has any of the apps.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

WINDOWS = sys.platform == "win32"
QUIET = ["/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"]
HUB = "http://127.0.0.1:8070"


def need(true: object, what: str, more: str = "") -> None:
    print("ok  " if true else "FAIL", what, flush=True)
    if not true:
        print(more.encode("ascii", "replace").decode())
        sys.exit(1)


def ask(path: str, body: dict | None = None) -> dict:
    data = None if body is None else json.dumps(body).encode()
    with urllib.request.urlopen(urllib.request.Request(HUB + path, data, {"Content-Type": "application/json"}), timeout=30) as r:
        return json.load(r)


def apps() -> dict[str, dict]:
    return {a["id"]: a for a in ask("/api/state")["apps"]}


def waited(what, seconds: float = 90) -> bool:
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        try:
            if what():
                return True
        except OSError:
            pass
        time.sleep(1)
    return False


def main() -> None:
    installer = Path(sys.argv[1]).resolve()
    listed = json.loads((Path(__file__).with_name("apps.json")).read_text(encoding="utf-8"))
    kind = "windows" if WINDOWS else "mac-intel" if "intel" in installer.name else "mac-apple"
    versions = {name: a["version"] for name, a in listed.items() if kind in a["files"]}
    if WINDOWS:
        programs = Path(os.environ["LOCALAPPDATA"]) / "Programs"
        hub = programs / "GORILLAGEAR Studio/gorillagear-studio.exe"
        log = Path(os.environ["TEMP"]) / "studio-setup.log"
        done = subprocess.run([installer, *QUIET, f"/LOG={log}"], timeout=1500)
        need(done.returncode == 0 and hub.is_file(), "installs", log.read_text(encoding="utf-8", errors="replace")[-6000:] if log.is_file() else "")
        subprocess.Popen([hub, "--installed"])
    else:
        done = subprocess.run(["sudo", "installer", "-verbose", "-pkg", installer, "-target", "/"], timeout=1500, capture_output=True, text=True)
        app = Path("/Applications/GORILLAGEAR Studio.app")
        need(done.returncode == 0 and app.is_dir(), "installs", done.stdout + done.stderr)
        subprocess.run(["open", app], check=True)
    need(waited(lambda: ask("/api/ping")["id"] == "hub"), "the hub opens")
    there = apps()
    need(all(there[name]["installed"] for name in versions), f"the hub finds {', '.join(versions)}", json.dumps(there, indent=1))
    for name, version in versions.items():
        ask(f"/api/apps/{name}/open", {"mode": "window"})
        need(waited(lambda name=name: apps()[name]["running"]), f"{name} opens from the hub", json.dumps(apps()[name]))
        need(waited(lambda name=name, version=version: apps()[name]["version"] == version, 20), f"it is {version}", json.dumps(apps()[name]))
    time.sleep(10)
    there = apps()
    need(all(there[name]["running"] for name in versions), "all are still open a while after", json.dumps(there, indent=1))
    if WINDOWS:
        need(subprocess.run([hub.with_name("unins000.exe"), *QUIET], timeout=600).returncode == 0 and waited(lambda: not hub.exists(), 60), "the hub is removed")
        need((programs / "PiPrompter/PiPrompter.exe").is_file() and (programs / "Multicam Viewer/Multicam Viewer.exe").is_file(), "the apps are not")


if __name__ == "__main__":
    main()
