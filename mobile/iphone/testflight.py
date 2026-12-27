"""Signs Studio for a real iPhone and sends it to TestFlight, for the account's owner only. On a Mac, from the "Phone app" workflow.

    testflight.py <Studio.app made by "build.sh ... real"> <build number>
    testflight.py ask       changes nothing: how Apple is getting on with what was sent, and what it found wrong, and where the app crashed for a tester

Needs a team key to App Store Connect in the environment: APPLE_KEY (the .p8 file's text), APPLE_KEY_ID and APPLE_ISSUER_ID. Apple keeps
the certificate itself ("cloud signing"), so there is none to look after. The build is marked for internal testing: it can't go to the App Store.

GitHub shows what this prints to everyone. So it never prints what Apple says as it is, only with the owner's name, address and team left out.
"""

from __future__ import annotations

import json
import os
import plistlib
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime
from pathlib import Path

import jwt      # pyjwt[crypto]

API = "https://api.appstoreconnect.apple.com/v1/"
GROUP = "Own iPhone"
private: set[str] = set()


def clean(text: str) -> str:
    text = re.sub(r"[\w.+-]+@[\w-]+\.[\w.-]+", "[address]", text)
    for word in sorted(private, key=len, reverse=True):
        text = re.sub(re.escape(word), "[left out]", text, flags=re.IGNORECASE)
    return text


def say(*words: object) -> None:
    print(clean(" ".join(map(str, words))), flush=True)


class Refused(Exception):
    """Apple's answer, without anything of the owner's."""


def ask(path: str, body: dict | None = None, **query: str) -> dict:
    now = int(time.time())
    token = jwt.encode({"iss": os.environ["APPLE_ISSUER_ID"].strip(), "iat": now, "exp": now + 600, "aud": "appstoreconnect-v1"},
                       os.environ["APPLE_KEY"].strip() + "\n", algorithm="ES256", headers={"kid": os.environ["APPLE_KEY_ID"].strip()})
    request = urllib.request.Request(API + path + ("?" + urllib.parse.urlencode(query) if query else ""), json.dumps(body).encode() if body else None,
                                     {"Authorization": f"Bearer {token}", "Content-Type": "application/json"})
    for again in (5, 20, 0):
        try:
            with urllib.request.urlopen(request, timeout=60) as answer:
                said = answer.read()
            return json.loads(said) if said else {}
        except urllib.error.HTTPError as e:
            if e.code >= 500 and again:
                time.sleep(again)
                continue
            try:
                why = "; ".join(f"{x.get('code')}: {x.get('detail') or x.get('title')}" for x in json.loads(e.read())["errors"])
            except (ValueError, KeyError):
                why = "no reason given"
            raise Refused(clean(f"{path.split('/')[0]}: {e.code} {why}")) from None
        except OSError:         # no answer at all. Only a question is asked again: a change may have been made
            if body is not None or not again:
                raise
            time.sleep(again)
    raise AssertionError


def owner() -> dict:
    """The account's owner. Their name and address are for Apple's own form, and are kept out of all that is printed."""
    people = ask("users", limit="200")["data"]
    for p in people:
        a = p["attributes"]
        private.update(w for w in (a.get("username"), a.get("firstName"), a.get("lastName")) if w and len(w) > 1)
    return next(p["attributes"] for p in people if "ACCOUNT_HOLDER" in p["attributes"]["roles"])


def archive(app: Path, build: str, team: str, into: Path) -> tuple[Path, dict]:
    """Studio.app as Xcode would leave it, for Xcode to sign and send."""
    made = into / "Studio.xcarchive"
    there = made / "Products/Applications/Studio.app"
    there.parent.mkdir(parents=True)
    subprocess.run(["ditto", app, there], check=True)
    about = plistlib.loads((there / "Info.plist").read_bytes())
    about["CFBundleVersion"] = build
    (there / "Info.plist").write_bytes(plistlib.dumps(about))
    name = about["CFBundleIdentifier"]
    rights = into / "rights.plist"
    rights.write_bytes(plistlib.dumps({"application-identifier": f"{team}.{name}", "com.apple.developer.team-identifier": team, "get-task-allow": False}))
    subprocess.run(["codesign", "--force", "-s", "-", "--entitlements", rights, there], check=True)       # nobody's yet, but it says what Xcode's is to allow
    (made / "Info.plist").write_bytes(plistlib.dumps({
        "ArchiveVersion": 2, "Name": "Studio", "SchemeName": "Studio", "CreationDate": datetime.now(),
        "ApplicationProperties": {"ApplicationPath": "Applications/Studio.app", "Architectures": ["arm64"], "CFBundleIdentifier": name,
                                  "CFBundleShortVersionString": about["CFBundleShortVersionString"], "CFBundleVersion": build, "SigningIdentity": "-", "Team": team},
    }))
    return made, about


def send(made: Path, team: str, into: Path) -> None:
    key = into / f"AuthKey_{os.environ['APPLE_KEY_ID'].strip()}.p8"
    key.touch(0o600)
    key.write_text(os.environ["APPLE_KEY"].strip() + "\n")
    wishes = into / "wishes.plist"
    wishes.write_bytes(plistlib.dumps({"method": "app-store-connect", "destination": "upload", "signingStyle": "automatic", "teamID": team,
                                       "testFlightInternalTestingOnly": True, "uploadSymbols": False, "manageAppVersionAndBuildNumber": False}))
    try:
        done = subprocess.run(["xcodebuild", "-exportArchive", "-archivePath", made, "-exportPath", into / "out", "-exportOptionsPlist", wishes, "-allowProvisioningUpdates",
                               "-authenticationKeyPath", key, "-authenticationKeyID", os.environ["APPLE_KEY_ID"].strip(), "-authenticationKeyIssuerID", os.environ["APPLE_ISSUER_ID"].strip()],
                              text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    finally:
        key.unlink()
    telling = [line for line in done.stdout.splitlines() if re.search(r"error|warning|ITMS|EXPORT|Upload|invalid|missing", line, re.IGNORECASE)]
    say("\n".join(telling[-60:]))
    if done.returncode:
        raise SystemExit("Apple didn't take it. The lines above say why.")


def for_the_owner(app: str, who: dict) -> None:
    """A group of one, that gets every build."""
    groups = ask(f"apps/{app}/betaGroups", limit="200")["data"]
    group = next((g for g in groups if g["attributes"]["name"] == GROUP), None) or ask("betaGroups", {"data": {
        "type": "betaGroups", "attributes": {"name": GROUP, "isInternalGroup": True, "hasAccessToAllBuilds": True},
        "relationships": {"app": {"data": {"type": "apps", "id": app}}}}})["data"]
    if not ask(f"betaGroups/{group['id']}/betaTesters", limit="10")["data"]:
        ask("betaTesters", {"data": {"type": "betaTesters", "attributes": {"email": who["username"], "firstName": who["firstName"], "lastName": who["lastName"]},
                                     "relationships": {"betaGroups": {"data": [{"type": "betaGroups", "id": group["id"]}]}}}})


def look(app: str) -> None:
    """What Apple says of the last few uploads, and of the builds that came of them."""
    try:
        for u in ask(f"apps/{app}/buildUploads", limit="10")["data"]:
            a = u["attributes"]
            say("Upload", a.get("cfBundleShortVersionString"), f"({a.get('cfBundleVersion')})", a.get("platform"), a.get("uploadedDate"), json.dumps(a.get("state")))
    except Refused as e:
        say("Uploads:", e)
    builds = ask("builds", **{"filter[app]": app, "limit": "10", "include": "buildBetaDetail"})
    for b in builds["data"]:
        a = b["attributes"]
        say("Build", a["version"], a["processingState"], a["uploadedDate"], "encryption:", a.get("usesNonExemptEncryption"), "expired:", a.get("expired"))
    for d in builds.get("included", []):
        say("For testers:", json.dumps(d.get("attributes")))
    if not builds["data"]:
        say("No builds yet")
    for g in ask(f"apps/{app}/betaGroups", limit="200")["data"]:
        say("Group", g["attributes"]["name"], "with", len(ask(f"betaGroups/{g['id']}/betaTesters", limit="10")["data"]), "in it")


def crashes(app: str) -> None:
    """Where the app stopped, in the last few reports testers sent. Only the lines about the app: a report also says whose device it was, and what they wrote."""
    for c in ask(f"apps/{app}/betaFeedbackCrashSubmissions", limit="5", sort="-createdDate")["data"]:
        a = c["attributes"]
        say("Crash", a.get("createdDate"), a.get("deviceModel"), a.get("osVersion"))
        log = ask(f"betaFeedbackCrashSubmissions/{c['id']}/crashLog")["data"]["attributes"].get("logText") or ""
        for line in log.splitlines():
            if re.match(r"(Version|Exception|Termination|Triggered by|VM Region|Application Specific|Last Exception|abort|dyld)", line):
                say(" ", line)
        for part in re.split(r"\n\s*\n", log):
            if re.search(r"^(Thread \d+ Crashed|Last Exception Backtrace|Application Specific Information)", part, re.MULTILINE):
                say("\n".join(part.splitlines()[:60]))
        for line in log.splitlines():       # where each of our own files was in memory, to turn an address into a line of code
            if re.search(r"/Studio\.app/", line) and line.lstrip().startswith("0x"):
                say(" ", re.sub(r"/\S*/Studio\.app/", "", line))


def main(app: Path | None, build: str) -> None:
    missing = [k for k in ("APPLE_KEY", "APPLE_KEY_ID", "APPLE_ISSUER_ID") if not os.environ.get(k, "").strip()]
    if missing:
        raise SystemExit(f"These secrets aren't in the repository yet: {', '.join(missing)}")
    name = plistlib.loads((app / "Info.plist").read_bytes())["CFBundleIdentifier"] if app else "uk.gorillagear.studio"
    who = owner()
    ids = [i["attributes"] for i in ask("bundleIds", **{"filter[identifier]": name, "limit": "200"})["data"] if i["attributes"]["identifier"] == name]
    if not ids:
        raise SystemExit(f"{name} isn't registered with Apple yet")
    team = ids[0]["seedId"]
    private.add(team)
    apps = [a["id"] for a in ask("apps", **{"filter[bundleId]": name})["data"] if a["attributes"]["bundleId"] == name]
    if not apps:
        raise SystemExit(f"App Store Connect has no app for {name} yet")
    if not app:
        look(apps[0])
        return crashes(apps[0])
    with tempfile.TemporaryDirectory() as t:
        made, about = archive(app, build, team, Path(t))
        say("Sending", about["CFBundleShortVersionString"], f"({build})")
        send(made, team, Path(t))
    try:
        for_the_owner(apps[0], who)
        say("The owner is a tester")
    except Refused as e:
        say("::warning::The owner has to be added as a tester by hand, in TestFlight:", e)
    for _ in range(40):
        there = ask("builds", **{"filter[app]": apps[0], "filter[version]": build})["data"]
        state = there[0]["attributes"]["processingState"] if there else "not there yet"
        sent = [u["attributes"]["state"] for u in ask(f"apps/{apps[0]}/buildUploads", limit="50")["data"] if u["attributes"].get("cfBundleVersion") == build]
        if any(s["state"] == "FAILED" for s in sent):        # it never becomes a build then
            say(json.dumps(sent))
            raise SystemExit("Apple turned it down after looking at it. The line above says why.")
        if state not in ("PROCESSING", "not there yet"):
            say("Apple says", state)
            if state != "VALID":
                raise SystemExit("Apple turned it down after looking at it. It writes to the owner to say why.")
            if there[0]["attributes"].get("usesNonExemptEncryption") is None:
                say("::warning::Before it can be tested, the owner has to answer Apple's question about encryption, in TestFlight")
            return
        time.sleep(30)
    say("::warning::Apple has it, and is still looking at it")
    look(apps[0])


if __name__ == "__main__":
    try:
        main(*(None, "") if sys.argv[1] == "ask" else (Path(sys.argv[1]).resolve(), sys.argv[2]))
    except Refused as e:
        raise SystemExit(f"Apple said no. {e}") from None
