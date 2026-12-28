#!/usr/bin/env python3
"""Make GORILLAGEAR Studio's one installer for a Mac: the hub, and whichever of its parts the person ticks.

    ./build.sh
    python packaging/build_mac.py --chip apple --apps PiPrompter-X-mac-apple.dmg Multicam-X-mac-apple.dmg AnySync-X-mac.dmg

Run on a Mac. It makes dist/GORILLAGEAR-Studio-X-mac-apple.pkg (or -intel). Only Studio
goes in Applications. The parts are programs of their own, in PARTS, and a copy of one in Applications from before is taken away.
What an installer puts there isn't held back by macOS, so a person says yes to an unsigned program once, not once a part.
With the certificates in MAC_SIGNING (sign_mac.py) it is signed and checked by Apple, and there is nothing to say yes to.
"""

from __future__ import annotations

import argparse
import hashlib
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from xml.sax.saxutils import quoteattr

import fetch
from sign_mac import Signer

ROOT = Path(__file__).resolve().parents[1]
HUB_APP = "GORILLAGEAR Studio"
PARTS = "/Library/Application Support/GORILLAGEAR Studio/Parts"
APPS = [("piprompter", "PiPrompter", "Prompter", "A teleprompter that follows your voice"),
        ("multicam", "Multicam", "Cameras and Lights", "See, record and switch all your cameras"),
        ("anysync", "AnySync", "Sync", "Lines up your footage and sound")]
# The hub goes on running when its window is closed, and macOS starts no second copy of an app that runs. This starts it and is
# done, so that opening the app again brings the window back.
START = '''#!/bin/sh
here=$(dirname "$0")
mkdir -p "$HOME/Library/Logs"
nohup "$here/gorillagear-studio" --installed >"$HOME/Library/Logs/GORILLAGEAR Studio.log" 2>&1 </dev/null &
'''

DONE = """<!DOCTYPE html><meta charset="utf-8"><body style="font-family:-apple-system;font-size:13px">
<h2>GORILLAGEAR Studio is ready.</h2><p>Open it from Applications. Everything you picked is inside it.</p>
<p>If you had PiPrompter, Multicam or AnySync before, they are part of Studio now. Your scripts, recordings and settings are kept.</p></body>
"""


def let_go(disk: Path) -> None:
    """Puts a disk image away. The Mac itself may still be looking through it ("Resource busy"), so it is asked for a while."""
    for wait in (2, 5, 10, 20):
        if not subprocess.run(["hdiutil", "detach", str(disk)], check=False).returncode:
            return
        time.sleep(wait)
    run("hdiutil", "detach", disk, "-force")       # only read from: nothing can be lost


def run(*command, **more) -> None:
    subprocess.run([str(c) for c in command], check=True, **more)


def hub_app(version: str, chip: str, into: Path) -> Path:
    from PIL import Image

    app = into / f"{HUB_APP}.app"
    programs, resources = app / "Contents/MacOS", app / "Contents/Resources"
    programs.mkdir(parents=True)
    resources.mkdir()
    shutil.copyfile(ROOT / f"dist/gorillagear-studio-mac-{chip}", programs / "gorillagear-studio")
    (programs / HUB_APP).write_text(START, encoding="utf-8")
    for p in programs.iterdir():
        p.chmod(0o755)
    Image.open(ROOT / "packaging/studio-1024.png").save(resources / "studio.icns")
    for text in (ROOT / "LICENSE", ROOT / "NOTICE.md", *(ROOT / "internal/hub/web/fonts").glob("*.txt")):
        shutil.copyfile(text, resources / text.name)
    with (app / "Contents/Info.plist").open("wb") as f:
        plistlib.dump({"CFBundleIdentifier": "uk.gorillagear.studio", "CFBundleName": HUB_APP, "CFBundleDisplayName": HUB_APP,
                       "CFBundleExecutable": HUB_APP, "CFBundleIconFile": "studio.icns", "CFBundlePackageType": "APPL",
                       "CFBundleShortVersionString": version, "CFBundleVersion": version, "LSMinimumSystemVersion": "11.0",
                       "LSUIElement": True, "NSHighResolutionCapable": True,
                       # Its parts are started by it, so macOS asks in its name
                       "NSCameraUsageDescription": "GORILLAGEAR Studio shows and records the webcams and USB cameras you add.",
                       "NSMicrophoneUsageDescription": "GORILLAGEAR Studio records sound with your webcams, and listens to you read.",
                       "NSLocalNetworkUsageDescription": "GORILLAGEAR Studio finds your other machines on your network."}, f)
    return app


def package(app: Path, name: str, into: Path, signer: Signer) -> tuple[str, str]:
    """One app's own package: its identifier and version. The hub's goes in Applications, and any other is a part of it."""
    with (app / "Contents/Info.plist").open("rb") as f:
        info = plistlib.load(f)
    root = into / f"{name}-root"
    root.mkdir()
    run("ditto", app, root / app.name)
    signer.app(root / app.name)
    scripts = into / f"{name}-scripts"
    scripts.mkdir()
    if name == "hub":
        shutil.copyfile(ROOT / "packaging/mac/preinstall", scripts / "preinstall")
        shutil.copyfile(root / app.name / "Contents/MacOS/gorillagear-studio", scripts / "gorillagear-studio")
    else:
        shutil.copyfile(ROOT / f"dist/parts/{name}.json", root / f"{name}.json")
        script = (ROOT / "packaging/mac/postinstall").read_text(encoding="utf-8")
        script = script.replace("NAME", app.stem).replace("VERSION", info["CFBundleShortVersionString"])
        (scripts / "postinstall").write_text(script, encoding="utf-8")
    for p in scripts.iterdir():
        p.chmod(0o755)
    parts = into / f"{name}.plist"
    run("pkgbuild", "--analyze", "--root", root, parts)
    with parts.open("rb") as f:
        listed = plistlib.load(f)
    for part in listed:         # not checked for its version, so that Studio can go back to the one before
        part.update(BundleIsRelocatable=False, BundleIsVersionChecked=False, BundleOverwriteAction="upgrade")
    with parts.open("wb") as f:
        plistlib.dump(listed, f)
    identifier, version = f"uk.gorillagear.pkg.{name}", info["CFBundleShortVersionString"]
    run("pkgbuild", "--root", root, "--component-plist", parts, "--install-location", "/Applications" if name == "hub" else PARTS,
        "--scripts", scripts, "--identifier", identifier, "--version", version, into / f"{name}.pkg")
    return identifier, version


def main() -> None:
    ap = argparse.ArgumentParser(description="Make the one Mac installer")
    ap.add_argument("--chip", choices=("apple", "intel"), required=True)
    ap.add_argument("--apps", type=Path, nargs="+", required=True, help="the apps' disk images, for the same chip")
    args = ap.parse_args()
    if sys.platform != "darwin":
        sys.exit("Build this on a Mac")
    hub = re.search(r'Version\s+= "(.+)"', (ROOT / "internal/hub/hub.go").read_text(encoding="utf-8"))[1]
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        fetch.parts(ROOT / "dist/parts")
        signer = Signer(work)
        made = {"hub": package(hub_app(hub, args.chip, work), "hub", work, signer)}
        for name, starts, *_ in APPS:
            found = [p for p in args.apps if p.name.startswith(f"{starts}-") and p.is_file()]
            if len(found) > 1:
                sys.exit(f"Only one {starts}-X.dmg, not {len(found)}")
            if not found:       # AnySync is made for Apple chips only
                print(f"without {starts}")
                continue
            disk = work / f"{name}-disk"
            run("hdiutil", "attach", found[0], "-nobrowse", "-readonly", "-mountpoint", disk)
            try:
                made[name] = package(next(disk.glob("*.app")), name, work, signer)
            finally:
                let_go(disk)
        titles = {"hub": f"{HUB_APP} {made['hub'][1]}", **{n: f"{part} ({t} {made[n][1]})" for n, t, part, _ in APPS if n in made}}
        says = {"hub": "The one app that everything opens in", **{n: what for n, _, _, what in APPS}}
        choices = "\n".join(f'  <choice id="{n}" title={quoteattr(titles[n])} description={quoteattr(says[n])}'
                            f'{" enabled=" + quoteattr("false") if n == "hub" else ""}><pkg-ref id="{made[n][0]}"/></choice>\n'
                            f'  <pkg-ref id="{made[n][0]}" version="{made[n][1]}">{n}.pkg</pkg-ref>' for n in made)
        distribution = work / "distribution.xml"
        distribution.write_text(f"""<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
  <title>{HUB_APP}</title>
  <conclusion file="done.html" mime-type="text/html"/>
  <options customize="always" require-scripts="false" hostArchitectures="{'arm64' if args.chip == 'apple' else 'x86_64'}"/>
  <domains enable_localSystem="true"/>
  <volume-check><allowed-os-versions><os-version min="11.0"/></allowed-os-versions></volume-check>
  <choices-outline>{''.join(f'<line choice="{n}"/>' for n in made)}</choices-outline>
{choices}
</installer-gui-script>
""", encoding="utf-8")
        pages = work / "pages"
        pages.mkdir()
        (pages / "done.html").write_text(DONE, encoding="utf-8")
        out = ROOT / f"dist/GORILLAGEAR-Studio-{hub}-mac-{args.chip}.pkg"
        run("productbuild", "--distribution", distribution, "--package-path", work, "--resources", pages, work / out.name)
        signer.installer(work / out.name, out)
        signer.close()
    digest = hashlib.sha256(out.read_bytes()).hexdigest()
    Path(f"{out}.sha256").write_text(f"{digest}  {out.name}\n", encoding="utf-8")
    print(out, f"{out.stat().st_size:,} bytes", digest)


if __name__ == "__main__":
    main()
