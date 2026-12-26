#!/usr/bin/env python3
"""Try the one installer as a person would: over the last Studio with separate apps, and open each part inside it. Then install it
again while everything is open, as the Update button does. On Windows, remove it all too.

    python packaging/try_installer.py dist/GORILLAGEAR-Studio-Setup-X.exe [an older Studio's Setup]        (or the .pkgs, on a Mac)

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
    with urllib.request.urlopen(urllib.request.Request(HUB + path, data, {"Content-Type": "application/json"}), timeout=60) as r:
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


PROGRAMS = {"piprompter": "PiPrompter", "multicam": "Multicam Viewer", "anysync": "AnySync"}


def install(installer: Path, *more: str) -> None:
    if WINDOWS:
        log = Path(os.environ["TEMP"]) / "studio-setup.log"
        done = subprocess.run([installer, *QUIET, f"/LOG={log}", *more], timeout=1500)
        need(done.returncode == 0, f"{installer.name} installs", log.read_text(encoding="utf-8", errors="replace")[-6000:] if log.is_file() else "")
        print(*(line for line in log.read_text(encoding="utf-8", errors="replace").splitlines() if "left alone" in line or "code " in line), sep="\n")
    else:
        done = subprocess.run(["sudo", "installer", "-verbose", "-pkg", installer, "-target", "/"], timeout=1500, capture_output=True, text=True)
        log = Path("/var/log/install.log")
        need(done.returncode == 0, f"{installer.name} installs", done.stdout + done.stderr + (log.read_text(errors="replace")[-6000:] if log.is_file() else ""))


def icons() -> list[str]:
    """Where the parts still show as apps of their own."""
    if not WINDOWS:
        return [str(p) for name in PROGRAMS.values() if (p := Path(f"/Applications/{name}.app")).exists()]
    import winreg
    found = []
    for folder in (Path(os.environ["APPDATA"]) / "Microsoft/Windows/Start Menu/Programs", Path(os.environ["USERPROFILE"]) / "Desktop"):
        found += [str(p) for name in PROGRAMS.values() for p in folder.rglob(f"{name}.lnk")]
    lines = r"Software\Microsoft\Windows\CurrentVersion\Uninstall"
    with winreg.OpenKey(winreg.HKEY_CURRENT_USER, lines) as all_:
        for i in range(winreg.QueryInfoKey(all_)[0]):
            with winreg.OpenKey(all_, winreg.EnumKey(all_, i)) as line:
                says = {winreg.EnumValue(line, n)[0]: winreg.EnumValue(line, n)[1] for n in range(winreg.QueryInfoKey(line)[1])}
            if says.get("DisplayName", "").startswith(tuple(PROGRAMS.values())) and not says.get("SystemComponent"):
                found.append(says["DisplayName"])
    return found


def end(name: str) -> None:
    """Ends a program from before Studio could ask it to close, as a person closes its window."""
    subprocess.run(["taskkill", "/F", "/T", "/IM", f"{name}.exe"] if WINDOWS else ["pkill", "-f", f"/{name}.app/"], capture_output=True)


def main() -> None:
    installer = Path(sys.argv[1]).resolve()
    before = Path(sys.argv[2]).resolve() if len(sys.argv) > 2 else None
    listed = json.loads((Path(__file__).with_name("apps.json")).read_text(encoding="utf-8"))
    kind = "windows" if WINDOWS else "mac-intel" if "intel" in installer.name else "mac-apple"
    versions = {name: a["version"] for name, a in listed.items() if kind in a["files"]}
    programs = Path(os.environ["LOCALAPPDATA"]) / "Programs" if WINDOWS else Path("/Library/Application Support/GORILLAGEAR Studio/Parts")
    hub = programs / "GORILLAGEAR Studio/gorillagear-studio.exe" if WINDOWS else Path("/Applications/GORILLAGEAR Studio.app")

    def start() -> None:
        subprocess.Popen([hub, "--installed"]) if WINDOWS else subprocess.run(["open", hub], check=True)
        need(waited(lambda: ask("/api/ping")["id"] == "hub"), "the hub opens")

    if before:
        install(before)
        need(icons(), "the separate apps have icons")
        start()
        ask("/api/settings", {"theme": "blue"})
        for name in versions:
            ask(f"/api/apps/{name}/open", {"mode": "window"})
            need(waited(lambda name=name: apps()[name]["running"]), f"the old {name} opens")
        for name in PROGRAMS.values():
            end(name)
        time.sleep(3)
    install(installer)
    need(hub.exists() and not icons(), "Studio is the only icon", str(icons()))
    start()
    there = apps()
    need(all(there[name]["installed"] and there[name]["framed"] and there[name]["version"] == v for name, v in versions.items()),
         f"it has {', '.join(versions)}, each the new version", json.dumps(there, indent=1))
    if before:
        need(ask("/api/state")["theme"] == "blue", "the settings are still there")

    def open_all() -> None:
        for name, version in versions.items():
            page = ask(f"/api/apps/{name}/section", {"view": ""})["url"]
            with urllib.request.urlopen(page, timeout=30) as r:
                need(r.status == 200 and b"<html" in r.read().lower(), f"{name} opens inside Studio")
            need(apps()[name]["version"] == version, f"it is {version}", json.dumps(apps()[name]))

    open_all()
    time.sleep(10)
    need(all(apps()[name]["running"] for name in versions), "all are still open a while after", json.dumps(apps(), indent=1))
    install(installer, "/RELAUNCH=1")
    if WINDOWS:
        need(waited(lambda: ask("/api/ping")["id"] == "hub", 30), "Studio comes back by itself after an update")
    else:
        start()
    need(not any(apps()[name]["running"] for name in versions), "its parts were closed for it", json.dumps(apps(), indent=1))
    need(not icons(), "still the only icon", str(icons()))
    open_all()
    if WINDOWS:
        need(subprocess.run([hub.with_name("unins000.exe"), *QUIET], timeout=600).returncode == 0 and waited(lambda: not hub.exists(), 60), "Studio is removed")
        need(waited(lambda: not any((programs / p).exists() for p in ("PiPrompter/PiPrompter.exe", "Multicam Viewer/Multicam Viewer.exe", "AnySync/AnySync.exe")), 60), "its parts too")
        need((Path(os.environ["USERPROFILE"]) / "PiPrompter").is_dir(), "what was made in them is not")


if __name__ == "__main__":
    main()
