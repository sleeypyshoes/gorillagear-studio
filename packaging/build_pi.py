#!/usr/bin/env python3
"""Makes the Raspberry Pi download, dist/GORILLAGEAR-Studio-X-pi.tar.gz: the hub (./build.sh first) and every part.

    python packaging/build_pi.py               on any computer: nothing in it is compiled here
    python packaging/build_pi.py --hub <program> --version <x>     another hub, for try_pi.sh
    python packaging/build_pi.py --lock        write packaging/pi/<part>.txt again, after fetch.py --newest (needs uv)

PiPrompter and Multicam are Python. Their own code goes in; the packages they use are not passed on, as some hold parts under other
licences (PyAV has x264 inside). The Pi gets those itself from pypi.org, only the ones listed in packaging/pi, by checksum.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path

from fetch import LIST, ROOT, fetch, parts, source

PI = ROOT / "packaging/pi"
EXTRAS = {"piprompter": ("director", "recorder", "ftp", "hear"), "multicam": ("dji", "lights", "relay")}
# Only published as source, and plain Python under the MIT licence: made ready here, so that a Pi never has to build anything
MADE_HERE = {"docopt", "pyftpdlib", "srt"}
OLDEST = "3.11"         # Raspberry Pi OS Bookworm's


def packages(app: str) -> list[str]:
    """packaging/pi/<part>.txt, one package at a time."""
    return re.split(r"\n(?=\S)", (PI / f"{app}.txt").read_text(encoding="utf-8").strip())


def on_a_pi(package: str) -> bool:
    """Not what only Windows and Macs need. Its line can say when it is wanted, after a semicolon."""
    from packaging.markers import Marker        # only for --lock
    when = package.split("\n")[0].rstrip(" \\").partition(";")[2].strip()
    pi = {"sys_platform": "linux", "platform_system": "Linux", "os_name": "posix", "platform_machine": "aarch64",
          "implementation_name": "cpython", "platform_python_implementation": "CPython"}
    return not when or any(Marker(when).evaluate({**pi, "python_version": f"3.{n}", "python_full_version": f"3.{n}.0"}) for n in range(11, 16))


def lock(work: Path) -> None:
    for app, extras in EXTRAS.items():
        said = subprocess.run(["uv", "pip", "compile", "-q", "--universal", "--python-version", OLDEST, "--only-binary", ":all:",
                               *[a for name in sorted(MADE_HERE) for a in ("--no-binary", name)],
                               *[a for name in extras for a in ("--extra", name)],
                               "--generate-hashes", "--no-header", "--no-annotate", "pyproject.toml"],
                              cwd=source(app, work), check=True, capture_output=True, text=True).stdout
        kept = [p for p in re.split(r"\n(?=\S)", said.strip()) if on_a_pi(p)]
        (PI / f"{app}.txt").write_text("\n".join(kept) + "\n", encoding="utf-8", newline="\n")
        print(PI / f"{app}.txt", len(kept), "packages")


def build(work: Path, hub: Path, version: str | None) -> Path:
    version = version or re.search(r'^\tVersion\s*= "(.*)"', (ROOT / "internal/hub/hub.go").read_text(encoding="utf-8"), re.M)[1]
    name = f"GORILLAGEAR-Studio-{version}-pi"
    to = work / name
    (to / "fonts").mkdir(parents=True)
    for f in (PI / "install.sh", ROOT / "LICENSE", ROOT / "NOTICE.md"):
        shutil.copy(f, to)
    shutil.copy(hub, to / "gorillagear-studio")
    for f in (ROOT / "internal/hub/web/fonts").glob("*.txt"):
        shutil.copy(f, to / "fonts")
    (to / "VERSION").write_text(version + "\n")
    parts(to / "Parts")
    for app in EXTRAS:
        folder = to / "Parts" / app
        folder.mkdir()
        code = source(app, work)
        wheel = [sys.executable, "-m", "pip", "wheel", "-q", "--no-deps", "--no-cache-dir", "--use-pep517", "-w", str(folder)]
        subprocess.run([*wheel, str(code)], check=True)
        if here := [p for p in packages(app) if p.split("==")[0] in MADE_HERE]:
            (work / "here.txt").write_text("\n".join(here) + "\n")
            subprocess.run([*wheel, "--no-binary", ":all:", "--require-hashes", "-r", str(work / "here.txt")], check=True)
        (folder / "packages.txt").write_text("\n".join(p for p in packages(app) if p.split("==")[0] not in MADE_HERE) + "\n", newline="\n")
        shutil.copy(code / "LICENSE", folder)
    packed, = fetch("pi", work)
    with tarfile.open(packed) as t:
        t.extractall(work, filter="data")
    anysync = to / "Parts/anysync"
    shutil.copytree(work / packed.name.removesuffix(".tar.gz"), anysync, ignore=shutil.ignore_patterns("install.sh", "READ ME.txt"))
    shutil.copy(anysync / "suite-app.json", to / "Parts/anysync.json")      # it says what the Pi's can do
    for f in ("gorillagear-studio", "install.sh"):
        (to / f).chmod(0o755)

    def nobodys(info: tarfile.TarInfo) -> tarfile.TarInfo:
        info.uid = info.gid = 0
        info.uname = info.gname = ""
        return info
    out = ROOT / "dist" / f"{name}.tar.gz"
    with tarfile.open(out, "w:gz") as t:
        t.add(to, name, filter=nobodys)
    Path(f"{out}.sha256").write_text(f"{hashlib.sha256(out.read_bytes()).hexdigest()}  {out.name}\n")
    print(out, f"{out.stat().st_size:,} bytes, with", ", ".join(f"{k} {v['version']}" for k, v in json.loads(LIST.read_text()).items()))
    return out


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description="Make the Raspberry Pi download")
    ap.add_argument("--lock", action="store_true")
    ap.add_argument("--hub", type=Path, default=ROOT / "dist/gorillagear-studio-pi")
    ap.add_argument("--version")
    args = ap.parse_args()
    with tempfile.TemporaryDirectory() as t:
        lock(Path(t)) if args.lock else build(Path(t), args.hub, args.version)
