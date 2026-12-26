"""Puts the app's libraries where an iPhone app must have them: each in a framework of its own, in Frameworks. For build.sh.

    pack.py plist <Studio.app> <iphoneos or iphonesimulator> <app id> [<more.plist>]
    pack.py framework <Studio.app> <name> <library>
    pack.py python <Studio.app>       every compiled module of Python's, leaving a .fwork note where it was, as Python itself looks for on iOS
"""

from __future__ import annotations

import plistlib
import re
import shutil
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def said(*command: str) -> str:
    return subprocess.run(command, check=True, capture_output=True, text=True).stdout.strip()


def built_with(sdk: str) -> dict:
    """What Xcode writes in everything it builds, and Apple's upload looks for."""
    version, build = re.fullmatch(r"Xcode ([\d.]+)\nBuild version (\w+)", said("xcodebuild", "-version")).groups()
    major, minor, patch = (version + ".0.0").split(".")[:3]
    about = {w: said("xcrun", "--sdk", sdk, f"--show-sdk-{w}") for w in ("version", "build-version")}
    return {
        "BuildMachineOSBuild": said("sw_vers", "-buildVersion"),
        "CFBundleSupportedPlatforms": [{"iphoneos": "iPhoneOS", "iphonesimulator": "iPhoneSimulator"}[sdk]],
        "DTCompiler": "com.apple.compilers.llvm.clang.1_0",
        "DTPlatformName": sdk, "DTPlatformVersion": about["version"], "DTPlatformBuild": about["build-version"],
        "DTSDKName": sdk + about["version"], "DTSDKBuild": about["build-version"],
        "DTXcode": f"{int(major):02}{minor}{patch}", "DTXcodeBuild": build,
    }


def app_plist(app: Path, sdk: str, name: str, *more: str) -> None:
    all_of_it = plistlib.loads((HERE / "Info.plist").read_bytes()) | built_with(sdk) | {"CFBundleIdentifier": name}
    for part in more:
        all_of_it |= plistlib.loads(Path(part).read_bytes())
    (app / "Info.plist").write_bytes(plistlib.dumps(all_of_it))


def framework(app: Path, name: str, library: Path) -> Path:
    """`library` moves into a framework called `name`. Gives where it is now."""
    of_app = plistlib.loads((app / "Info.plist").read_bytes())
    folder = app / "Frameworks" / f"{name}.framework"
    folder.mkdir(parents=True)
    there = folder / name
    shutil.move(library, there)
    there.chmod(0o755)
    subprocess.run(["install_name_tool", "-id", f"@rpath/{name}.framework/{name}", there], check=True, stderr=subprocess.DEVNULL)
    plist = {k: v for k, v in of_app.items() if k.startswith(("DT", "CFBundleShort", "CFBundleVersion", "CFBundleSupported", "MinimumOS", "BuildMachine"))}
    plist |= {"CFBundleExecutable": name, "CFBundleName": name, "CFBundlePackageType": "FMWK", "CFBundleInfoDictionaryVersion": "6.0",
              "CFBundleIdentifier": f"{of_app['CFBundleIdentifier']}.{name.replace('_', '-')}"}
    (folder / "Info.plist").write_bytes(plistlib.dumps(plist))
    return there


def python(app: Path) -> int:
    modules = app / "python/lib/python3.15"
    found = sorted(modules.rglob("*.so"))
    for so in found:
        where = so.relative_to(modules)
        parts = [p for p in where.parts[:-1] if p not in ("lib-dynload", "site-packages")]
        name = ".".join([*parts, so.name.split(".")[0]])
        note = so.with_suffix(".fwork")
        privacy = so.with_name(so.name.split(".")[0] + ".xcprivacy")
        there = framework(app, name, so)
        note.write_text(f"{there.relative_to(app)}\n")
        there.with_name(name + ".origin").write_text(f"{note.relative_to(app)}\n")
        if privacy.exists():
            shutil.move(privacy, there.with_name("PrivacyInfo.xcprivacy"))
    return len(found)


if __name__ == "__main__":
    what, app = sys.argv[1], Path(sys.argv[2])
    if what == "plist":
        app_plist(app, *sys.argv[3:])
    elif what == "framework":
        framework(app, sys.argv[3], Path(sys.argv[4]))
    else:
        print(python(app), "of Python's modules are frameworks")
