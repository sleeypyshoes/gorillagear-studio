#!/usr/bin/env python3
"""Make the Premiere part of the Windows installer: the program that talks to Premiere, Node.js to run it, and Studio's panel, signed.

    python packaging/premiere.py                 into dist/premiere: program/ and panel/
    python packaging/premiere.py --unsigned      the same with no signature, for a look on another system. Premiere won't load that panel.

It needs git and Node.js. Adobe's signing tool only runs on Windows. The signature is by a certificate made here and thrown away, which
Adobe allows: it lets Premiere load the panel with its safety setting left alone. So a signed panel's files can't be changed afterwards.
"""

from __future__ import annotations

import argparse
import hashlib
import re
import secrets
import shutil
import subprocess
import tempfile
import time
import urllib.request
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROGRAM = ("https://github.com/sleeypyshoes/premiere-pro-mcp", "a381559abf8a80f5e3e3c97ca1a91ba103e08c99")
NODE = "v24.24.0"
FILES = {   # each with the checksum its makers give, or, for Adobe's, the one it had when it was chosen
    "node.zip": (f"https://nodejs.org/dist/{NODE}/node-{NODE}-win-x64.zip", "97cde0e6f2bfc44422cdb37ea507ca06f257b8bd70852ee532d44684e46561fc"),
    "ZXPSignCmd.exe": ("https://raw.githubusercontent.com/Adobe-CEP/CEP-Resources/ab5e4e3e53a42fad08e1225a22a991bb1ffe73f6/ZXPSignCMD/4.1.103/win64/ZXPSignCmd.exe",
                       "dc2e711a46504830062ac1afede1f8ee08c1e21399b6c30d7d38cf907c35bcf5"),
}
# Adobe's tool often can't use the servers that put the time on a signature, so there is none, and the panel loads for as long as the
# certificate lasts. Each version of Studio has a new one.
DAYS = "3650"
PANEL = ("CSXS/manifest.xml", "index.html", "panel.js", "bridge-directory-security.cjs", "LICENSE.txt")


def run(*command: str | Path, cwd: Path | None = None) -> str:
    # npm is a script on Windows, which only starts by its full name
    first = shutil.which(str(command[0])) or str(command[0])
    done = subprocess.run([first, *map(str, command[1:])], cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace")
    if done.returncode:
        raise SystemExit(f"{Path(first).name} {command[1]} failed ({done.returncode}):\n{done.stdout}")
    return done.stdout


def fetch(name: str, into: Path) -> Path:
    url, expected = FILES[name]
    path = into / name
    for wait in (5, 20, 60, None):   # a busy server often answers a moment later
        try:
            with urllib.request.urlopen(url, timeout=120) as r, path.open("wb") as f:
                shutil.copyfileobj(r, f)
            break
        except OSError as e:
            if wait is None or getattr(e, "code", 500) < 500:
                raise
            print(f"{name}: {e}. Trying again in {wait} seconds", flush=True)
            time.sleep(wait)
    with path.open("rb") as f:
        digest = hashlib.file_digest(f, "sha256").hexdigest()
    if digest != expected:
        raise SystemExit(f"{name} isn't the file that was expected: its checksum is {digest}")
    return path


def program(work: Path, out: Path) -> None:
    source = work / "source"
    url, commit = PROGRAM
    run("git", "clone", "--quiet", "--filter=blob:none", "--no-checkout", url, source)
    run("git", "checkout", "--quiet", commit, cwd=source)
    run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund", cwd=source)
    run("node", source / "node_modules/typescript/bin/tsc", cwd=source)
    run("node", "scripts/copy-adobe-uxp-coverage.mjs", cwd=source)
    run("npm", "prune", "--omit=dev", "--ignore-scripts", "--no-audit", "--no-fund", cwd=source)
    # What only a developer needs stays behind
    skip = shutil.ignore_patterns("*.map", "*.d.ts", "*.d.mts", "*.d.cts", ".bin", ".package-lock.json")
    for folder in ("dist", "node_modules"):
        shutil.copytree(source / folder, out / folder, ignore=skip)
    for folder in sorted((p for p in out.rglob("*") if p.is_dir()), reverse=True):
        if not any(folder.iterdir()):
            folder.rmdir()
    for name in ("package.json", "LICENSE"):
        shutil.copy(source / name, out / name)
    with zipfile.ZipFile(fetch("node.zip", work)) as z:
        for name, to in (("node.exe", "studio-premiere.exe"), ("LICENSE", "LICENSE-node.txt")):
            (out / to).write_bytes(z.read(f"node-{NODE}-win-x64/{name}"))


def panel(work: Path, out: Path, signed: bool) -> None:
    version = re.search(r'Version\s+= "(.+)"', (ROOT / "internal/hub/hub.go").read_text(encoding="utf-8"))[1]
    plain = work / "panel" if signed else out
    for name in PANEL:
        (plain / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(ROOT / "premiere-panel" / name, plain / name)
    manifest = plain / "CSXS/manifest.xml"
    manifest.write_text(manifest.read_text(encoding="utf-8").replace('Version="0.0.0"', f'Version="{version}"'), encoding="utf-8", newline="\n")
    if not signed:
        return
    tool, certificate, made, word = fetch("ZXPSignCmd.exe", work), work / "certificate.p12", work / "panel.zxp", secrets.token_hex(16)
    run(tool, "-selfSignedCert", "GB", "England", "GORILLAGEAR", "GORILLAGEAR Studio", word, certificate, "-validityDays", DAYS)
    run(tool, "-sign", plain, made, certificate, word)
    said = run(tool, "-verify", made, "-certInfo")
    print(said)
    if "verified successfully" not in said or "Signing Certificate: Valid" not in said:
        raise SystemExit("The panel's signature isn't right")
    with zipfile.ZipFile(made) as z:
        z.extractall(out)


def main() -> None:
    ap = argparse.ArgumentParser(description="Make the Premiere part of the Windows installer")
    ap.add_argument("--unsigned", action="store_true")
    ap.add_argument("--into", type=Path, default=ROOT / "dist/premiere")
    args = ap.parse_args()
    if args.into.exists():
        raise SystemExit(f"{args.into} is there already")
    for part in ("program", "panel"):
        (args.into / part).mkdir(parents=True)
    # Git leaves files that Windows won't delete, and they are in a folder that goes with the machine
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as work:
        panel(Path(work), args.into / "panel", not args.unsigned)
        program(Path(work), args.into / "program")
    for part in ("program", "panel"):
        files = [p for p in (args.into / part).rglob("*") if p.is_file()]
        print(part, len(files), "files", f"{sum(p.stat().st_size for p in files):,} bytes")


if __name__ == "__main__":
    main()
