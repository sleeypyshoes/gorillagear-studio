#!/usr/bin/env python3
"""Try the Microsoft Store package as a person would: install it, open Studio and each part inside it, and remove it. Then run
Microsoft's own check of it, the one the Store starts with.

    python packaging/try_store.py dist/GORILLAGEAR-Studio-X-store.msix

For a build machine: it signs a copy with a certificate of its own and makes Windows trust that, as the Store's isn't there yet.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import time
import xml.etree.ElementTree as xml
from pathlib import Path

from build_store import ROOT, tool
from try_installer import apps, ask, need, waited

IDENTITY = json.loads((ROOT / "packaging/store.json").read_text(encoding="utf-8"))
SHARED = Path(os.environ["LOCALAPPDATA"]) / "GorillaGear/Studio"
KIT = Path(os.environ["ProgramFiles(x86)"]) / "Windows Kits/10/App Certification Kit/appcert.exe"


def shell(command: str) -> str:
    done = subprocess.run(["pwsh", "-NoProfile", "-Command", f"$ErrorActionPreference='Stop'; {command}"], capture_output=True, text=True, timeout=600)
    need(done.returncode == 0, command.split()[0].strip("$("), done.stdout + done.stderr)
    return done.stdout.strip()


def signed(package: Path) -> Path:
    copy = package.with_name("trial.msix")
    shutil.copyfile(package, copy)
    mark = shell(f"(New-SelfSignedCertificate -Type Custom -Subject '{IDENTITY['publisher']}' -KeyUsage DigitalSignature -CertStoreLocation Cert:\\CurrentUser\\My "
                 "-TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3','2.5.29.19={text}')).Thumbprint")
    certificate = package.with_name("trial.cer")
    shell(f"Export-Certificate -Cert Cert:\\CurrentUser\\My\\{mark} -FilePath '{certificate}' | Out-Null")
    shell(f"Import-Certificate -FilePath '{certificate}' -CertStoreLocation Cert:\\LocalMachine\\TrustedPeople | Out-Null")
    subprocess.run([tool("signtool"), "sign", "/fd", "SHA256", "/sha1", mark, copy], check=True)
    return copy


def around() -> str:
    """What there is to go on when a part doesn't open."""
    found = [subprocess.run(["pwsh", "-NoProfile", "-Command", "Get-CimInstance Win32_Process | Where-Object CommandLine -match 'WindowsApps|AnySync|PiPrompter|Multicam' | "
                             "Format-List ProcessId,CreationDate,CommandLine; Get-WinEvent -FilterHashtable @{LogName='Application';Level=2} -MaxEvents 5 | Format-List TimeCreated,Message"],
                            capture_output=True, text=True).stdout]
    for folder in (SHARED / "running", SHARED / "apps", Path(os.environ["APPDATA"]) / "AnySync"):
        for file in sorted(folder.glob("*")):
            if file.is_file():
                found.append(f"{file} {file.stat().st_size}" + (f"\n{file.read_text(encoding='utf-8', errors='replace')[-1500:]}" if file.suffix in (".json", ".log", ".txt") else ""))
    trial = Path.home() / "anysync-trial.log"      # TRIAL, not for main
    found.insert(0, trial.read_text(encoding="utf-8", errors="replace") if trial.is_file() else "AnySync never started")
    return "\n".join(found)


def microsofts_check(package: Path) -> None:
    said = ROOT / "dist/store-check.xml"
    said.unlink(missing_ok=True)
    subprocess.run([KIT, "reset"], stdout=subprocess.DEVNULL)
    subprocess.run([KIT, "test", "-appxpackagepath", package, "-reportoutputpath", said], stdout=subprocess.DEVNULL, timeout=1500)
    report = xml.parse(said).getroot()
    failed = []
    for test in report.iter("TEST"):
        result, optional = test.findtext("RESULT").strip(), test.get("OPTIONAL") == "TRUE"
        if result != "PASS":
            print(f"{result}{' (advice)' if optional else ''}: {test.get('NAME')}", *(m.get("TEXT") for m in list(test.iter("MESSAGE"))[:8]), sep="\n    ")
        if result == "FAIL" and not optional:
            failed.append(test.get("NAME"))
    need(not failed, "Microsoft's own check passes", ", ".join(failed))


def main() -> None:
    package = signed(Path(sys.argv[1]).resolve())
    versions = {name: a["version"] for name, a in json.loads((ROOT / "packaging/apps.json").read_text(encoding="utf-8")).items()}
    shutil.rmtree(SHARED.parent, ignore_errors=True)        # what the parts' own Setups may have left
    shell(f"Add-AppxPackage '{package}'")
    family = shell(f"(Get-AppxPackage '{IDENTITY['name']}').PackageFamilyName")
    subprocess.run(["explorer.exe", f"shell:AppsFolder\\{family}!Studio"])
    need(waited(lambda: ask("/api/ping")["id"] == "hub"), "Studio opens")
    there = apps()
    need(all(there[name]["installed"] and there[name]["framed"] and there[name]["version"] == v for name, v in versions.items()),
         f"it has {', '.join(versions)}", json.dumps(there, indent=1))
    need("update" not in ask("/api/state"), "it leaves updating to the Store")
    ask("/api/settings", {"theme": "blue"})
    for go in range(2):
        for name, version in versions.items():
            started = time.monotonic()
            try:
                page = ask(f"/api/apps/{name}/section", {"view": ""})["url"]
            except OSError as e:
                need(False, f"{name} opens inside Studio", f"{e}\n{around()}")
            need(page and waited(lambda name=name: apps()[name]["running"]), f"{name} opens inside Studio")
            print(f"     in {time.monotonic() - started:.1f} seconds", flush=True)
            need(apps()[name]["version"] == version, f"it is {version}", json.dumps(apps()[name]))
        time.sleep(10)
        need(all(apps()[name]["running"] for name in versions), "all are still open a while after", json.dumps(apps(), indent=1))
        if go == 0:
            paths = subprocess.run(["pwsh", "-NoProfile", "-Command", "(Get-Process PiPrompter,'Multicam Viewer',AnySync).Path"], capture_output=True, text=True).stdout.split("\n")
            need(all("WindowsApps" in p for p in paths if p.strip()), "they are the package's own", "\n".join(paths))
            for program in ("PiPrompter", "Multicam Viewer", "AnySync"):
                subprocess.run(["taskkill", "/F", "/T", "/IM", f"{program}.exe"], capture_output=True)
            need(waited(lambda: not any(apps()[name]["running"] for name in versions)), "stopped, to open them again")
    kept = [p for p in SHARED.rglob("*") if p.is_file()]
    need(kept, "settings are in the ordinary folder", str(SHARED))
    shell(f"Get-AppxPackage '{IDENTITY['name']}' | Remove-AppxPackage")
    need(waited(lambda: not subprocess.run(["pwsh", "-NoProfile", "-Command", f"Get-AppxPackage '{IDENTITY['name']}'"], capture_output=True, text=True).stdout.strip()), "Studio is removed")
    need((SHARED / "settings.json").is_file() or any(p.exists() for p in kept if p.suffix == ".json"), "what was made in it is not", "\n".join(map(str, kept)))
    microsofts_check(package)


if __name__ == "__main__":
    main()
