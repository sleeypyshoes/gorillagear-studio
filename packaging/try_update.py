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
import urllib.request
from pathlib import Path

from try_installer import QUIET, apps, ask, icons, install, need, waited

PARTS = ("piprompter", "multicam", "anysync")
RELEASES = "https://api.github.com/repos/sleeypyshoes/gorillagear-studio/releases?per_page=20"


def listed() -> bool:
    """GitHub answers only so many questions an hour from one address, which build machines share. Studio asks once an hour."""
    try:
        with urllib.request.urlopen(RELEASES, timeout=20) as answer:
            return answer.status == 200
    except OSError as why:
        print(f"     GitHub's list of releases: {why}", flush=True)
        return False


def main() -> None:
    old = Path(sys.argv[1]).resolve()
    hub = Path(os.environ["LOCALAPPDATA"]) / "Programs/GORILLAGEAR Studio/gorillagear-studio.exe"
    install(old)
    need(waited(listed, 900, 30), "GitHub gives this machine its list of releases")
    subprocess.Popen([hub, "--installed"])
    need(waited(lambda: ask("/api/ping")["id"] == "hub"), "the hub opens")
    was = ask("/api/ping")["version"]
    ask("/api/settings", {"theme": "blue"})
    ask("/api/connector/ais", {"name": "Claude", "can": "all"})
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
    connector = ask("/api/connector")
    need(connector["on"] and len(connector["ais"]) == 1, "the connector is still on, with the AI that was let in", json.dumps(connector))
    need(ask("/api/state")["theme"] == "blue" and not icons(), "the settings are still there, and Studio is the only icon", str(icons()))
    for name in PARTS:
        ask(f"/api/apps/{name}/section", {"view": ""})
    need(all(apps()[name]["running"] for name in PARTS), "every part opens again")
    need(subprocess.run([hub.with_name("unins000.exe"), *QUIET], timeout=600).returncode == 0 and waited(lambda: not hub.exists(), 60), "Studio is removed")


if __name__ == "__main__":
    main()
