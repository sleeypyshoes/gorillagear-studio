"""Sign the Mac apps and their installer as Apple wants, so that macOS opens them without "Open Anyway".

The environment's MAC_SIGNING is what packaging/mac-signing.sh made: the certificates and the key to Apple's checking service.
Without it the apps get "no one's" signature ("-"), as an Apple chip won't run a program with none, and nothing is sent to Apple.
Either way the apps run under the same limits (the "hardened runtime"), so a build without the certificates tries those too.
"""

from __future__ import annotations

import base64
import json
import os
import plistlib
import re
import secrets
import subprocess
import time
import urllib.request
from pathlib import Path

# What the apps do that those limits would stop: Electron and Python make code as they run, and the apps hear and see
ALLOWED = ("com.apple.security.cs.allow-jit", "com.apple.security.cs.allow-unsigned-executable-memory",
           "com.apple.security.device.audio-input", "com.apple.security.device.camera")
# A program with no one's signature may load only Apple's libraries, not its own, unless this is said
NO_ONE = "com.apple.security.cs.disable-library-validation"
MACH_O = {b"\xcf\xfa\xed\xfe", b"\xce\xfa\xed\xfe", b"\xca\xfe\xba\xbe", b"\xca\xfe\xba\xbf"}
BUNDLES = {".app", ".framework", ".bundle", ".xpc", ".plugin"}
APPLES_CA = "https://www.apple.com/certificateauthority/DeveloperIDG2CA.cer"


def run(*command, **more) -> subprocess.CompletedProcess:
    return subprocess.run([str(c) for c in command], check=True, **more)


def said(*command) -> str:
    return run(*command, capture_output=True, text=True).stdout


def programs(bundle: Path) -> tuple[list[Path], list[Path]]:
    """Every program and library in it, and every bundle including itself, each before what holds it."""
    files, bundles = [], [bundle]
    for p in bundle.rglob("*"):
        if p.is_symlink():
            continue
        if p.is_dir():
            if p.suffix in BUNDLES and (p.suffix == ".framework" or (p / "Contents/Info.plist").is_file()):
                bundles.append(p)
        elif p.is_file():
            with p.open("rb") as f:
                start = f.read(8)
            # A Java class starts as a program for two chips does, but then has its version where that has a small number
            if start[:4] in MACH_O and not (start[:3] == b"\xca\xfe\xba" and int.from_bytes(start[4:8], "big") > 20):
                files.append(p)
    mains = {main_of(b) for b in bundles}
    deepest = lambda p: -len(p.parts)       # noqa: E731
    return sorted((f for f in files if f not in mains), key=deepest), sorted(bundles, key=deepest)


def main_of(bundle: Path) -> Path | None:
    """The program that is signed with its bundle."""
    if bundle.suffix == ".framework":
        return (bundle / bundle.stem).resolve()
    with (bundle / "Contents/Info.plist").open("rb") as f:
        name = plistlib.load(f).get("CFBundleExecutable")
    return bundle / "Contents/MacOS" / name if name else None


class Signer:
    def __init__(self, work: Path) -> None:
        self.work, self.app_id, self.installer_id, self.keychain = work, "-", "", None
        given = os.environ.pop("MAC_SIGNING", "").strip()       # not for the programs this starts
        self.on = bool(given)
        self.rights = work / "rights.plist"
        with self.rights.open("wb") as f:
            plistlib.dump({r: True for r in (*ALLOWED, *(() if self.on else (NO_ONE,)))}, f)
        if self.on:
            self.unlock(json.loads(base64.b64decode(given)))
        else:
            print("NOT SIGNED BY APPLE: there is no MAC_SIGNING", flush=True)

    def unlock(self, given: dict) -> None:
        def kept(name: str, content: bytes) -> Path:
            path = self.work / name
            path.touch(0o600)
            path.write_bytes(content)
            return path

        for secret in ("password", "key_id", "issuer"):     # GitHub hides these too if a step that fails shows its command
            print(f"::add-mask::{given[secret]}", flush=True)
        self.key = kept("notary.p8", base64.b64decode(given["key"]))
        self.key_id, self.issuer = given["key_id"], given["issuer"]
        both = kept("signing.p12", base64.b64decode(given["p12"]))
        password = secrets.token_hex(16)
        self.keychain = self.work / "signing.keychain-db"
        run("security", "create-keychain", "-p", password, self.keychain)
        run("security", "set-keychain-settings", "-lut", "7200", self.keychain)
        run("security", "unlock-keychain", "-p", password, self.keychain)
        with urllib.request.urlopen(APPLES_CA, timeout=60) as r:
            run("security", "import", kept("apple.cer", r.read()), "-k", self.keychain)
        run("security", "import", both, "-k", self.keychain, "-P", given["password"], "-T", "/usr/bin/codesign", "-T", "/usr/bin/productsign")
        both.unlink()
        run("security", "set-key-partition-list", "-S", "apple-tool:,apple:", "-s", "-k", password, self.keychain, stdout=subprocess.DEVNULL)
        others = re.findall(r'"(.+)"', said("security", "list-keychains", "-d", "user"))
        run("security", "list-keychains", "-d", "user", "-s", self.keychain, *others)
        there = said("security", "find-identity", "-v", self.keychain)
        for kind in ("Application", "Installer"):
            found = re.search(rf'"(Developer ID {kind}: .+)"', there)
            if not found:
                raise SystemExit(f"MAC_SIGNING has no Developer ID {kind} certificate that is valid now")
            setattr(self, "app_id" if kind == "Application" else "installer_id", found[1])

    def close(self) -> None:
        if self.keychain:
            run("security", "delete-keychain", self.keychain)

    def codesign(self, *what) -> None:
        for go in range(4):         # Apple's clock is asked each time, and may not answer
            try:
                run("codesign", "--force", "--options", "runtime", *(["--timestamp"] if self.on else []), "--sign", self.app_id, *what)
                return
            except subprocess.CalledProcessError:
                if go == 3:
                    raise
                time.sleep(10)

    def app(self, app: Path) -> None:
        """Sign an app, and everything in it that runs."""
        files, bundles = programs(app)
        for f in files:
            runs = b"executable" in run("file", "-b", f, capture_output=True).stdout
            self.codesign(*(["--entitlements", self.rights] if runs else []), f)
        for b in bundles:
            self.codesign(*(["--entitlements", self.rights] if b.suffix == ".app" else []), b)
        run("codesign", "--verify", "--deep", "--strict", app)
        print(f"signed {app.name}: {len(files) + len(bundles)} parts", flush=True)

    def installer(self, made: Path, out: Path) -> None:
        """Sign the installer, have Apple check it, and put Apple's answer in it."""
        if not self.on:
            made.replace(out)
            return
        run("productsign", "--sign", self.installer_id, "--keychain", self.keychain, "--timestamp", made, out)
        key = ("--key", self.key, "--key-id", self.key_id, "--issuer", self.issuer)
        asked = subprocess.run(["xcrun", "notarytool", "submit", str(out), *map(str, key), "--wait", "--timeout", "60m", "--output-format", "json"],
                               capture_output=True, text=True)
        try:
            answer = json.loads(asked.stdout)
        except ValueError:
            answer = {}
        if answer.get("id"):        # it says which file is wrong, and warns of what will be refused later
            print(subprocess.run(["xcrun", "notarytool", "log", answer["id"], *map(str, key)], capture_output=True, text=True).stdout, flush=True)
        if answer.get("status") != "Accepted":
            raise SystemExit(f"Apple didn't accept it: {answer or asked.stderr or asked.stdout}")
        run("xcrun", "stapler", "staple", out)
        run("spctl", "--assess", "--type", "install", "-vv", out)       # what a Mac asks when a person opens it
        print("signed and checked by Apple", flush=True)
