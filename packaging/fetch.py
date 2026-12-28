#!/usr/bin/env python3
"""Fetch the apps' own installers, which the one installer is made from. packaging/apps.json says which, each with its checksum.

    python packaging/fetch.py windows          into dist/apps (or mac-apple, mac-intel, pi, source)
    python packaging/fetch.py --newest         write each app's newest release into apps.json

GitHub is short of Macs, so an app's Mac files can come out after the others. --newest leaves out those that aren't there yet, and
fetching them later looks in the same release again.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LIST = ROOT / "packaging/apps.json"
# The Pi gets PiPrompter and Multicam from their code, at the release's own commit. "source" is the source of the FFmpeg inside, which goes out beside the installers. AnySync's own release says where its is.
APPS = {
    "piprompter": ("PiPrompter", {"windows": r"PiPrompter-Setup-.+\.exe", "mac-apple": r"PiPrompter-.+-mac-apple\.dmg",
                                  "mac-intel": r"PiPrompter-.+-mac-intel\.dmg", "source": r"ffmpeg-source\.tar\.gz"}),
    "multicam": ("multicam", {"windows": r"MulticamViewer-Setup-.+\.exe", "mac-apple": r"Multicam-.+-mac-apple\.dmg",
                              "mac-intel": r"Multicam-.+-mac-intel\.dmg", "source": r"multicam-ffmpeg-source\.zip"}),
    "anysync": ("AnySync", {"windows": r"AnySync-Setup-.+\.exe", "mac-apple": r"AnySync-.+-mac\.dmg", "pi": r"AnySync-.+-pi\.tar\.gz"}),
}


def github(path: str) -> dict | list:
    ask = urllib.request.Request(f"https://api.github.com/repos/sleeypyshoes/{path}")
    if token := os.environ.get("GH_TOKEN"):
        ask.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(ask, timeout=60) as r:
        return json.load(r)


def listed(release: dict, kinds: dict[str, str]) -> dict[str, dict]:
    """Where a release's files are, with their checksums. Only the Mac's may be missing."""
    files = {}
    for kind, name in kinds.items():
        there = [a for a in release["assets"] if re.fullmatch(name, a["name"])]
        if not there and kind.startswith("mac-"):
            continue
        asset, = there
        files[kind] = {"url": asset["browser_download_url"], "sha256": asset["digest"].removeprefix("sha256:")}
    return files


def newest() -> None:
    found = {}
    for app, (repo, kinds) in APPS.items():
        # Not GitHub's "latest": a release isn't marked as that until its Mac files are there
        out = [r for r in github(f"{repo}/releases?per_page=20") if not r["draft"] and re.fullmatch(r"v\d+(\.\d+)+", r["tag_name"]) and not r["prerelease"]]
        release = max(out, key=lambda r: [int(n) for n in r["tag_name"][1:].split(".")])
        files = listed(release, kinds)
        version = release["tag_name"].removeprefix("v")
        with urllib.request.urlopen(f"https://raw.githubusercontent.com/sleeypyshoes/{repo}/{release['tag_name']}/suite-app.json", timeout=60) as r:
            says = json.load(r)
        commit = github(f"{repo}/commits/{release['tag_name']}")["sha"]
        found[app] = {"version": version, "commit": commit, "files": files, "says": {**says, "version": version}}
        print(app, found[app]["version"], *(f"(no {kind} yet)" for kind in kinds if kind not in files))
    LIST.write_text(json.dumps(found, indent=2) + "\n", encoding="utf-8")


def came_later(kind: str) -> None:
    """Adds the files of this kind that weren't out yet when apps.json was written, from the very releases it names."""
    apps = json.loads(LIST.read_text(encoding="utf-8"))
    for app, (repo, kinds) in APPS.items():
        if kind not in kinds or kind in apps[app]["files"]:
            continue
        version = apps[app]["version"]
        if kind not in (files := listed(github(f"{repo}/releases/tags/v{version}"), {kind: kinds[kind]})):
            raise SystemExit(f"{app} {version} has no {kind} file yet")
        apps[app]["files"].update(files)
    LIST.write_text(json.dumps(apps, indent=2) + "\n", encoding="utf-8")


def parts(into: Path) -> dict[str, Path]:
    """What each part says about itself, as files to put beside Studio. That tells it which parts came with it, before each has been
    started for the first time."""
    into.mkdir(parents=True, exist_ok=True)
    made = {}
    for app, a in json.loads(LIST.read_text(encoding="utf-8")).items():
        made[app] = into / f"{app}.json"
        made[app].write_text(json.dumps(a["says"], indent=2) + "\n", encoding="utf-8")
    return made


def source(app: str, into: Path) -> Path:
    """A part's own code, as it was released."""
    commit = json.loads(LIST.read_text(encoding="utf-8"))[app]["commit"]
    to = into / app
    to.mkdir(parents=True)
    for args in (["init", "-q"], ["fetch", "-q", "--depth", "1", f"https://github.com/sleeypyshoes/{APPS[app][0]}", commit],
                 ["checkout", "-q", "FETCH_HEAD"]):
        subprocess.run(["git", *args], cwd=to, check=True)
    return to


def fetch(kind: str, into: Path) -> list[Path]:
    into.mkdir(parents=True, exist_ok=True)
    got = []
    for app in json.loads(LIST.read_text(encoding="utf-8")).values():
        if not (file := app["files"].get(kind)):
            continue
        # PiPrompter's source has a name that doesn't say whose it is
        name = file["url"].rsplit("/", 1)[1]
        path = into / (f"piprompter-{name}" if name.startswith("ffmpeg-source") else name)
        with urllib.request.urlopen(file["url"], timeout=120) as r, path.open("wb") as f:
            digest = hashlib.sha256()
            while part := r.read(1 << 20):
                digest.update(part)
                f.write(part)
        if digest.hexdigest() != file["sha256"]:
            path.unlink()
            raise SystemExit(f"{name} isn't the file that was expected: its checksum is {digest.hexdigest()}")
        print(path, f"{path.stat().st_size:,} bytes")
        got.append(path)
    return got


def main() -> None:
    ap = argparse.ArgumentParser(description="Fetch the apps' own installers")
    ap.add_argument("kind", nargs="?", choices=("windows", "mac-apple", "mac-intel", "pi", "source"))
    ap.add_argument("--newest", action="store_true")
    ap.add_argument("--into", type=Path, default=ROOT / "dist/apps")
    args = ap.parse_args()
    if args.newest:
        newest()
    if args.kind:
        if args.kind.startswith("mac-"):
            came_later(args.kind)
        fetch(args.kind, args.into)


if __name__ == "__main__":
    main()
