#!/usr/bin/env python3
"""Make GORILLAGEAR Studio's one installer for a Mac: the hub, and whichever of the apps the person ticks.

    ./build.sh
    python packaging/build_mac.py --chip apple --apps PiPrompter-X-mac-apple.dmg Multicam-X-mac-apple.dmg AnySync-X-mac.dmg

Run on a Mac. It makes dist/GORILLAGEAR-Studio-X-mac-apple.pkg (or -intel). An app that is newer already is left alone. What
an installer puts in Applications isn't held back by macOS, so a person says yes to an unsigned program once, not once an app.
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
from pathlib import Path
from xml.sax.saxutils import quoteattr

from sign_mac import Signer

ROOT = Path(__file__).resolve().parents[1]
HUB_APP = "GORILLAGEAR Studio"
APPS = [("piprompter", "PiPrompter", "a teleprompter that follows your voice"),
        ("multicam", "Multicam", "see, record and switch all your cameras"),
        ("anysync", "AnySync", "lines up your footage and sound")]
# The hub goes on running when its window is closed, and macOS starts no second copy of an app that runs. This starts it and is
# done, so that opening the app again brings the window back.
START = '''#!/bin/sh
here=$(dirname "$0")
mkdir -p "$HOME/Library/Logs"
nohup "$here/gorillagear-studio" --installed >"$HOME/Library/Logs/GORILLAGEAR Studio.log" 2>&1 </dev/null &
'''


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
                       "NSLocalNetworkUsageDescription": "GORILLAGEAR Studio finds your other machines on your network."}, f)
    return app


def package(app: Path, name: str, into: Path, signer: Signer) -> tuple[str, str]:
    """One app's own package: its identifier and version."""
    with (app / "Contents/Info.plist").open("rb") as f:
        info = plistlib.load(f)
    root = into / f"{name}-root"
    root.mkdir()
    run("ditto", app, root / app.name)
    signer.app(root / app.name)
    parts = into / f"{name}.plist"
    run("pkgbuild", "--analyze", "--root", root, parts)
    with parts.open("rb") as f:
        listed = plistlib.load(f)
    for part in listed:
        part.update(BundleIsRelocatable=False, BundleIsVersionChecked=True, BundleOverwriteAction="upgrade")
    with parts.open("wb") as f:
        plistlib.dump(listed, f)
    identifier, version = f"uk.gorillagear.pkg.{name}", info["CFBundleShortVersionString"]
    run("pkgbuild", "--root", root, "--component-plist", parts, "--install-location", "/Applications", "--identifier", identifier,
        "--version", version, into / f"{name}.pkg")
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
        signer = Signer(work)
        made = {"hub": package(hub_app(hub, args.chip, work), "hub", work, signer)}
        for name, starts, _ in APPS:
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
                run("hdiutil", "detach", disk)
        titles = {"hub": f"{HUB_APP} {made['hub'][1]}", **{n: f"{t} {made[n][1]}" for n, t, _ in APPS if n in made}}
        says = {"hub": "Finds your apps and opens them", **{n: f"{t}: {what}" for n, t, what in APPS}}
        choices = "\n".join(f'  <choice id="{n}" title={quoteattr(titles[n])} description={quoteattr(says[n])}'
                            f'{" enabled=" + quoteattr("false") if n == "hub" else ""}><pkg-ref id="{made[n][0]}"/></choice>\n'
                            f'  <pkg-ref id="{made[n][0]}" version="{made[n][1]}">{n}.pkg</pkg-ref>' for n in made)
        distribution = work / "distribution.xml"
        distribution.write_text(f"""<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
  <title>{HUB_APP}</title>
  <options customize="always" require-scripts="false" hostArchitectures="{'arm64' if args.chip == 'apple' else 'x86_64'}"/>
  <domains enable_localSystem="true"/>
  <volume-check><allowed-os-versions><os-version min="11.0"/></allowed-os-versions></volume-check>
  <choices-outline>{''.join(f'<line choice="{n}"/>' for n in made)}</choices-outline>
{choices}
</installer-gui-script>
""", encoding="utf-8")
        out = ROOT / f"dist/GORILLAGEAR-Studio-{hub}-mac-{args.chip}.pkg"
        run("productbuild", "--distribution", distribution, "--package-path", work, work / out.name)
        signer.installer(work / out.name, out)
        signer.close()
    digest = hashlib.sha256(out.read_bytes()).hexdigest()
    Path(f"{out}.sha256").write_text(f"{digest}  {out.name}\n", encoding="utf-8")
    print(out, f"{out.stat().st_size:,} bytes", digest)


if __name__ == "__main__":
    main()
