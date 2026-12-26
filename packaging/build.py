#!/usr/bin/env python3
"""Make GORILLAGEAR Studio's one Setup file for Windows, from the hub (./build.sh first), the Premiere part (premiere.py first)
and the apps' own Setup files.

    python packaging/build.py --iscc <command that runs ISCC.exe> PiPrompter-Setup-X.exe MulticamViewer-Setup-X.exe AnySync-Setup-X.exe

The apps' versions are read from the file names. On Linux, ISCC.exe runs under Wine: give a script that starts it.
"""

from __future__ import annotations

import argparse
import hashlib
import re
import subprocess
import sys
from pathlib import Path

import fetch

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    ap = argparse.ArgumentParser(description="Make the one Setup file")
    ap.add_argument("--iscc", nargs="+", required=True)
    ap.add_argument("--setups", type=Path, nargs=3, required=True)
    args = ap.parse_args()
    here = lambda p: str(p.resolve()) if sys.platform == "win32" else "Z:" + str(p.resolve()).replace("/", "\\")     # noqa: E731 - as Wine names it
    hub = re.search(r'Version\s+= "(.+)"', (ROOT / "internal/hub/hub.go").read_text(encoding="utf-8"))[1]
    fetch.parts(ROOT / "dist/parts")
    told = [f"/DHubVersion={hub}"]
    for key, start in (("PiPrompter", "PiPrompter-Setup-"), ("Multicam", "MulticamViewer-Setup-"), ("AnySync", "AnySync-Setup-")):
        found = [p for p in args.setups if p.name.startswith(start) and p.suffix == ".exe" and p.is_file()]
        if len(found) != 1:
            sys.exit(f"One {start}X.exe is needed, and there are {len(found)}")
        told += [f"/D{key}Setup={here(found[0])}", f"/D{key}Version={found[0].stem.removeprefix(start)}"]
        print(found[0].name, hashlib.sha256(found[0].read_bytes()).hexdigest())
    subprocess.run([*args.iscc, "/Q", *told, here(ROOT / "packaging/studio.iss")], check=True)
    made = ROOT / f"dist/GORILLAGEAR-Studio-Setup-{hub}.exe"
    digest = hashlib.sha256(made.read_bytes()).hexdigest()
    Path(f"{made}.sha256").write_text(f"{digest}  {made.name}\n", encoding="utf-8")
    print(made, f"{made.stat().st_size:,} bytes", digest)


if __name__ == "__main__":
    main()
