#!/usr/bin/env python3
"""Make GORILLAGEAR Studio's package for the Microsoft Store: the hub with all three parts beside it, and one icon.

    python packaging/fetch.py windows
    python packaging/build_store.py            dist/GORILLAGEAR-Studio-X-store.msix

Run on a Windows build machine, as it runs the parts' own Setup files. The Store signs the package itself, so it isn't signed here.
It isn't for giving to people by hand. Who it is from is in store.json, as Partner Center gives it under Product identity.
"""

from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path
from xml.sax.saxutils import escape

import fetch

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = ROOT / "dist/store"
QUIET = ["/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/NOLAUNCH=1"]
PARTS = {"PiPrompter": "PiPrompter-Setup-", "Multicam Viewer": "MulticamViewer-Setup-", "AnySync": "AnySync-Setup-"}
# Windows removes and updates the package as a whole. AnySync's uninstaller stays: without it AnySync takes itself for a copy that
# was only unpacked, and doesn't tell Studio where it is
NOT_NEEDED = ("unins*.exe", "unins*.dat", "unins*.msg", "resources/elevate.exe", "resources/app-update.yml")


def store_version(version: str) -> str:
    """The Store wants four numbers, the first not 0 and the last 0. So 0.9.1 is 1.9.1.0 there, and 1.0.0 will be 2.0.0.0."""
    major, minor, patch = (int(n) for n in version.split("."))
    return f"{major + 1}.{minor}.{patch}.0"


def tool(name: str) -> Path:
    found = sorted(Path(os.environ["ProgramFiles(x86)"], "Windows Kits/10/bin").glob(f"10.*/x64/{name}.exe"))
    if not found:
        sys.exit(f"{name} isn't here: it comes with the Windows SDK")
    return found[-1]


def put_in(setup: Path, folder: Path) -> None:
    program = folder / f"{folder.name}.exe"
    if setup.name.startswith("AnySync"):        # its Setup starts another and is done, and wants the folder last, without quotes
        subprocess.run(f'"{setup}" /S /D={folder}', check=True)
        done = folder / "Uninstall AnySync.exe"
    else:
        subprocess.run([setup, *QUIET, f"/DIR={folder}"], check=True)
        done = program
    until = time.monotonic() + 180
    while not done.is_file():
        if time.monotonic() > until:
            sys.exit(f"{setup.name} didn't put anything in {folder}")
        time.sleep(1)
    time.sleep(3)
    subprocess.run(["taskkill", "/F", "/T", "/IM", program.name], capture_output=True)     # if it was opened
    time.sleep(1)
    for name in NOT_NEEDED:
        for file in folder.glob(name):
            file.unlink()
    if not program.is_file():
        sys.exit(f"{program} isn't there")


def pictures(work: Path) -> None:
    """The icon in the sizes Windows asks for, and the list that says which is which."""
    from PIL import Image

    assets = work / "Assets"
    assets.mkdir(parents=True)
    icon = Image.open(ROOT / "packaging/studio-1024.png").convert("RGBA")
    sizes = {f"{name}.scale-{scale}": size * scale // 100 for name, size in (("StoreLogo", 50), ("Square44", 44), ("Square150", 150)) for scale in (100, 200)}
    for size in (16, 24, 32, 48, 256):
        sizes |= {f"Square44.targetsize-{size}": size, f"Square44.targetsize-{size}_altform-unplated": size}
    for name, size in sizes.items():
        icon.resize((size, size), Image.LANCZOS).save(assets / f"{name}.png")


def main() -> None:
    if sys.platform != "win32":
        sys.exit("Build the Store package on Windows")
    version = re.search(r'Version\s+= "(.+)"', (ROOT / "internal/hub/hub.go").read_text(encoding="utf-8"))[1]
    shutil.rmtree(PACKAGE, ignore_errors=True)
    parts = PACKAGE / "Parts"
    parts.mkdir(parents=True)
    shutil.copy(ROOT / "dist/gorillagear-studio.exe", PACKAGE)
    for text in ("LICENSE", "NOTICE.md"):
        shutil.copy(ROOT / text, PACKAGE)
    (PACKAGE / "fonts").mkdir()
    for text in (ROOT / "internal/hub/web/fonts").glob("*.txt"):
        shutil.copy(text, PACKAGE / "fonts")
    fetch.parts(parts)
    for name, start in PARTS.items():
        setup, = (ROOT / "dist/apps").glob(f"{start}*.exe")
        put_in(setup, parts / name)
        print("put in", setup.name, flush=True)
    # TRIAL, not for main: AnySync with its fix, before it is released
    import urllib.request
    res = parts / "AnySync/resources"
    subprocess.run(f'npx --yes @electron/asar extract "{res / "app.asar"}" "{res / "app"}"', shell=True, check=True)
    (res / "app.asar").unlink()
    new = urllib.request.urlopen("https://raw.githubusercontent.com/sleeypyshoes/anysync/claude/project-thread-2fecrh/src/page/kept.js").read()
    assert b"sandbox: false" in new
    (res / "app/src/page/kept.js").write_bytes(new)
    main = res / "app/src/main/main.js"
    code = main.read_text(encoding="utf-8")
    note = """const note = (...a) => { try { require('fs').appendFileSync(require('path').join(require('os').homedir(), 'anysync-trial.log'), new Date().toISOString() + ' ' + process.pid + ' ' + a.join(' ') + '\\\\n'); } catch (_) {} };
note('start', process.execPath, process.argv.join(' '));
{ let n = 0; const beat = setInterval(() => { note('alive', ++n); if (n > 14) clearInterval(beat); }, 2000); }
process.on('uncaughtException', (e) => note('uncaught', e && e.stack)); process.on('unhandledRejection', (e) => note('unhandled', e && e.stack));
"""
    for old, new_text in (("'use strict';\n", "'use strict';\n" + note),
                          ("if (!app.requestSingleInstanceLock(", "note('lock');\nif (!app.requestSingleInstanceLock("),
                          ("function servePage() {\n", "function servePage() {\n  note('servePage', 'inStudio', inStudio, 'packaged', app.isPackaged, 'can', updates.canSelfUpdate());\n  try { note('beside', require('fs').readdirSync(path.dirname(process.execPath)).join('|')); } catch (e) { note('beside', e.message); }\n"),
                          ("      const port = await pages.start({", "      note('kept', JSON.stringify(kept));\n      const port = await pages.start({"),
                          ("      if (inStudio) studio.started(launch(), port);", "      note('port', port);\n      if (inStudio) studio.started(launch(), port);\n      note('said');"),
                          ("app.whenReady().then(() => {\n", "app.on('child-process-gone', (_e, d) => note('gone', JSON.stringify(d)));\napp.on('render-process-gone', (_e, _w, d) => note('page gone', JSON.stringify(d)));\napp.whenReady().then(() => {\n  note('ready');\n"),
                          ("function logProblem(kind, err) {", "function logProblem(kind, err) {\n  note('problem', kind, err && err.stack);")):
        assert code.count(old) == 1, old
        code = code.replace(old, new_text)
    main.write_text(code, encoding="utf-8")

    manifest = (ROOT / "packaging/AppxManifest.xml").read_text(encoding="utf-8")
    given = {**json.loads((ROOT / "packaging/store.json").read_text(encoding="utf-8")), "version": store_version(version)}
    for key, value in given.items():
        manifest = manifest.replace(f"@{key.upper()}@", escape(value, {'"': "&quot;"}))
    work = ROOT / "dist/store-pictures"
    shutil.rmtree(work, ignore_errors=True)
    pictures(work)
    for folder in (work, PACKAGE):
        (folder / "AppxManifest.xml").write_text(manifest, encoding="utf-8")
    # made apart from the package, or every file of the parts is taken for a picture
    config = ROOT / "dist/priconfig.xml"
    subprocess.run([tool("makepri"), "createconfig", "/cf", config, "/dq", "en-GB", "/o"], check=True, stdout=subprocess.DEVNULL)
    subprocess.run([tool("makepri"), "new", "/pr", work, "/cf", config, "/mn", work / "AppxManifest.xml", "/of", PACKAGE / "resources.pri", "/o"],
                   check=True, stdout=subprocess.DEVNULL)
    shutil.copytree(work / "Assets", PACKAGE / "Assets")

    out = ROOT / f"dist/GORILLAGEAR-Studio-{version}-store.msix"
    subprocess.run([tool("makeappx"), "pack", "/o", "/d", PACKAGE, "/p", out], check=True, stdout=subprocess.DEVNULL)
    print(out, f"{out.stat().st_size:,} bytes")


if __name__ == "__main__":
    main()
