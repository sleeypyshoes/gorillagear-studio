#!/usr/bin/env python3
"""Try the Update button for real on Windows: install a released Studio, open its parts, and have it update itself to the newest one
that is out. It is the only test that goes by GitHub's own list of releases and its own files.

    python packaging/try_update.py old/GORILLAGEAR-Studio-Setup-0.9.0.exe

It installs for real: for a build machine only. A Mac asks for a password in a window, which nobody is there to give.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

from try_installer import QUIET, apps, ask, icons, install, need, waited

PARTS = ("piprompter", "multicam", "anysync")


def main() -> None:
    old = Path(sys.argv[1]).resolve()
    hub = Path(os.environ["LOCALAPPDATA"]) / "Programs/GORILLAGEAR Studio/gorillagear-studio.exe"
    install(old)
    subprocess.Popen([hub, "--installed"])
    need(waited(lambda: ask("/api/ping")["id"] == "hub"), "the hub opens")
    was = ask("/api/ping")["version"]
    ask("/api/settings", {"theme": "blue"})
    for name in PARTS:
        ask(f"/api/apps/{name}/section", {"view": ""})
    need(all(apps()[name]["running"] for name in PARTS), "every part is open")

    def update() -> dict:
        return ask("/api/state").get("update") or {}

    need(waited(lambda: update().get("version")), f"{was} sees that there is a newer one", json.dumps(update()))
    to = update()["version"]
    ask("/api/update", {"version": to})

    def ended() -> bool:
        return ask("/api/ping")["version"] == to or bool(update().get("problem"))

    log = Path(os.environ["LOCALAPPDATA"]) / "GORILLAGEAR/Studio"
    need(waited(ended, 900) and ask("/api/ping")["version"] == to, f"it updates itself from {was} to {to}", str(list(log.glob("*"))))
    need(waited(lambda: update().get("done") == to), "and says so", json.dumps(update()))
    need(ask("/api/state")["theme"] == "blue" and not icons(), "the settings are still there, and Studio is the only icon", str(icons()))
    for name in PARTS:
        ask(f"/api/apps/{name}/section", {"view": ""})
    need(all(apps()[name]["running"] for name in PARTS), "every part opens again")
    need(subprocess.run([hub.with_name("unins000.exe"), *QUIET], timeout=600).returncode == 0 and waited(lambda: not hub.exists(), 60), "Studio is removed")


if __name__ == "__main__":
    main()
