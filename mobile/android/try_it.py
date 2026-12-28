#!/usr/bin/env python3
"""
Puts the test app on a running Android phone or emulator and checks that all of Studio works in it, using nothing but adb:

    python3 try_it.py app/build/outputs/apk/debug/app-debug.apk [--shoot <folder of clips>] [--out <folder for pictures and logs>]

It needs the test version (a debug build): only that lets adb look inside the app. Leaves with 1 if anything failed.
"""

from __future__ import annotations

import argparse
import base64
import io
import json
import os
import re
import shlex
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

APP = "uk.gorillagear.studio.test"
SERVERS = {"studio": 8070, "piprompter": 8000, "multicam": 8080}
ANYSYNC = 8060         # only while its section is open
failed: list[str] = []


def adb(*command: str, check: bool = True, timeout: float = 300, **more) -> subprocess.CompletedProcess:
    return subprocess.run(["adb", *command], capture_output=True, check=check, timeout=timeout, **more)


def shell(command: str, check: bool = True, timeout: float = 300) -> str:
    return adb("shell", command, check=check, timeout=timeout).stdout.decode(errors="replace").strip()


def inside(command: str, timeout: float = 300) -> str:
    """As the app itself, with what it gives its own programs to go by."""
    return shell(f"run-as {APP} sh -c {shlex.quote(command)} 2>&1", check=False, timeout=timeout)


def say(name: str, good: bool, more: object = "") -> bool:
    print(f"{'ok  ' if good else 'FAIL'} {name}{f'  ({more})' if more != '' else ''}", flush=True)
    if not good:
        failed.append(name)
    return good


def wait(what, seconds: float):
    """The first true answer, or the last one."""
    until = time.monotonic() + seconds
    while True:
        try:
            got = what()
        except (OSError, ValueError, subprocess.SubprocessError):
            got = None
        if got or time.monotonic() > until:
            return got
        time.sleep(1)


def asked(port: int, path: str, key: str = "") -> int:
    """How one of its programs answers another app on the phone, which has no key, or one of its own."""
    ask = urllib.request.Request(f"http://127.0.0.1:{10000 + port}{path}", headers={"X-Gorillagear-Door": key} if key else {})
    try:
        with urllib.request.urlopen(ask, timeout=10) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


def section(app: str, key: str) -> str:
    """The address Studio gives for an app's part of its own page, having started it if need be."""
    ask = urllib.request.Request(f"http://127.0.0.1:{10000 + SERVERS['studio']}/api/apps/{app}/section", b"{}", method="POST",
                                 headers={"X-Gorillagear-Door": key, "Content-Type": "application/json", "Host": "127.0.0.1:8070"})
    try:
        with urllib.request.urlopen(ask, timeout=60) as r:
            return json.load(r)["url"]
    except urllib.error.HTTPError as e:
        return f"{e.code} {e.read().decode(errors='replace')[:200]}"
    except OSError as e:
        return str(e)


def of_multicam(path: str, key: str, body: dict | None = None):
    ask = urllib.request.Request(f"http://127.0.0.1:{10000 + SERVERS['multicam']}{path}", json.dumps(body).encode() if body is not None else None,
                                 headers={"X-Gorillagear-Door": key, "Content-Type": "application/json", "Host": f"127.0.0.1:{SERVERS['multicam']}"})
    try:
        return urllib.request.urlopen(ask, timeout=30)
    except urllib.error.HTTPError as e:
        return e


def own_camera(key: str) -> None:
    """The phone's own camera (the emulator has a pretend one), from Multicam's button to PiPrompter's sessions."""
    def camera() -> dict:
        with of_multicam("/api/state", key) as r:
            return next((c for c in json.load(r)["cameras"] if c["driver"] == "device"), {})

    own = wait(camera, 30)
    if not say("Multicam has the phone's own camera, turned off", bool(own) and not own["state"]["connected"], own and own["name"]):
        return
    adb("forward", "tcp:18090", "tcp:8090")
    say("it answers no other app on the phone", asked(8090, "/api/state") == 403)
    of_multicam(f"/api/cameras/{own['id']}/enabled", key, {"on": True}).close()
    if not say("it opens when it is turned on", bool(wait(lambda: camera()["state"]["connected"], 30)), camera()["state"].get("note") or ""):
        return
    with of_multicam(f"/stream/{own['id']}", key) as r:
        say("it sends its picture", b"\xff\xd8" in r.read(20000))
    side = next((e for e in camera()["state"]["extra"] if e["key"] == "lens"), {"options": []})
    if say("it has a front and a back", len(side["options"]) > 1, ", ".join(side["options"])):
        to = next(o for o in side["options"] if o != side["value"])
        with of_multicam(f"/api/cameras/{own['id']}/setting", key, {"key": "lens", "value": to}) as r:
            said = json.load(r)
        def flipped() -> bool:      # what it said just before the flip can still arrive after it
            state = camera()["state"]
            return state["connected"] and next(e for e in state["extra"] if e["key"] == "lens")["value"] == to

        say("it flips to its other side", said.get("ok") is True and bool(wait(flipped, 30)), said.get("error") or to)
    for on in (True, False):
        with of_multicam(f"/api/cameras/{own['id']}/record", key, {"on": on}) as r:
            said = json.load(r)
        say("it records" if on else "it stops, and the clip is whole", said.get("ok") is True, said.get("error") or "")
        time.sleep(12 if on else 0)
    clips = wait(lambda: inside("find -L files/home/PiPrompter -name '*.mp4' -size +10k 2>/dev/null"), 150)
    say("PiPrompter puts it with a session", bool(clips) and "/" in clips, clips or inside("find files/home/Videos files/recording -name '*.mp4'; tail -5 files/home/logs/piprompter.log"))
    say("and it isn't kept twice", "mp4" not in inside("find files/home/Videos/Camera files/recording -name '*.mp4' 2>/dev/null"))
    of_multicam(f"/api/cameras/{own['id']}/enabled", key, {"on": False}).close()


def ping(port: int) -> dict:
    with urllib.request.urlopen(f"http://127.0.0.1:{10000 + port}/api/ping", timeout=5) as r:
        return json.load(r)


def picture(out: Path, name: str) -> None:
    (out / f"{name}.png").write_bytes(adb("exec-out", "screencap", "-p").stdout)


def program(name: str) -> str:
    """The process number of one of the app's programs."""
    for line in inside("ps -A -o PID,ARGS").splitlines():
        number, _, command = line.strip().partition(" ")
        if number.isdigit() and name in command and "sh -c" not in command:
            return number
    return ""


def keep_logs(out: Path) -> None:
    for name in SERVERS:
        (out / f"{name}.log").write_text(inside(f"cat files/home/logs/{name}.log"))
    (out / "logcat.txt").write_bytes(adb("logcat", "-d", check=False).stdout)


def finish(out: Path) -> None:
    if os.environ.get("GITHUB_ACTIONS"):        # small copies in the log itself, for whoever can read only that
        from PIL import Image
        for f in sorted(out.glob("*.png")):
            small = io.BytesIO()
            picture = Image.open(f).convert("RGB")
            picture.thumbnail((900, 900))
            picture.save(small, "JPEG", quality=60)
            print("PICTURE", f.stem, base64.b64encode(small.getvalue()).decode())
    print(f"\n{len(failed)} failed" + "".join(f"\n  {f}" for f in failed) if failed else "\nAll of it works")
    sys.exit(bool(failed))


def tap(words: str, among: bool = False, below: int = 0, was: int = -1) -> bool:
    """Presses what has these words on it, or `among` others, scrolling down for it up to `below` times. A web page gives its words only once it has been asked, so it is asked again."""
    rest = '[^"]*' if among else ""
    before = None
    for _ in range(5):
        said = shell("rm -f /sdcard/screen.xml; uiautomator dump /sdcard/screen.xml 2>&1", check=False)
        found = re.search(rf'(?:text|content-desc)="{rest}{re.escape(words)}{rest}"[^>]*?bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', shell("cat /sdcard/screen.xml", check=False))
        if found and (not below or found.groups() == before):       # on a page that scrolls, once it has stopped moving
            break
        before = found and found.groups()
        time.sleep(0.5 if found else 2)
    else:
        print(said, re.findall(r'(?:text|content-desc)="([^"]+)"', shell("cat /sdcard/screen.xml 2>&1", check=False))[:40])
        return False
    left, top, right, bottom = map(int, found.groups())
    if below:                       # further down the page, or behind the bar at the bottom: scrolled to, as a person would
        wide, high = map(int, re.findall(r"(\d+)x(\d+)", shell("wm size"))[-1])
        if bottom <= top or (top + bottom) // 2 > high * 0.85 and top != was:      # one that stays where it was is at the page's end
            # From where there is nothing to press: a swipe that began on a list opened it
            nodes = re.findall(r'<node [^>]*clickable="true"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', shell("cat /sdcard/screen.xml", check=False))
            taken = [(t, b) for l, t, r, b in (map(int, n) for n in nodes) if l <= wide // 2 <= r and b - t < high // 4]
            start = next((y for y in range(high * 7 // 10, high * 45 // 100, -20) if not any(t - 20 <= y <= b + 20 for t, b in taken)), high * 7 // 10)
            shell(f"input swipe {wide // 2} {start} {wide // 2} {start - high * 3 // 10} 600")
            time.sleep(1.5)
            return below > 1 and tap(words, among, below - 1, top)
    shell(f"input tap {(left + right) // 2} {(top + bottom) // 2}")
    return True


def gone(words: str) -> bool:
    """Whether nothing on the screen says this any more."""
    shell("rm -f /sdcard/screen.xml; uiautomator dump /sdcard/screen.xml 2>&1", check=False)
    screen = shell("cat /sdcard/screen.xml", check=False)
    return "<node" in screen and f'text="{words}"' not in screen


HEAR = """
import json, time, sounddevice as s
got = []
print(json.dumps([d["name"] for d in s.query_devices()]))
m = s.RawInputStream(16000, 1600, channels=1, callback=lambda data, n, t, st: got.append(len(data)))
m.start(); time.sleep(3); m.close()
print(len(got), "blocks")
"""


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("apk", type=Path)
    p.add_argument("--shoot", type=Path)
    p.add_argument("--join", help="the address of a Studio on another machine, as the phone sees it")
    p.add_argument("--out", type=Path, default=Path("tried"))
    a = p.parse_args()
    a.out.mkdir(parents=True, exist_ok=True)

    adb("uninstall", APP, check=False)
    adb("install", "-g", str(a.apk), timeout=600)
    adb("logcat", "-c", check=False)
    shell("settings put secure immersive_mode_confirmations confirmed")     # Android's own tip would cover the pictures
    began = time.monotonic()
    shell(f"am start -W -n {APP}/gorillagear.studio.MainActivity")
    time.sleep(3)
    picture(a.out, "0-choose")
    shell(f"am force-stop {APP}; am start -W -n {APP}/gorillagear.studio.MainActivity --es where here")
    for port in SERVERS.values():
        adb("forward", f"tcp:{10000 + port}", f"tcp:{port}")
    time.sleep(3)
    picture(a.out, "1-starting")
    until = began + 240
    for name, port in SERVERS.items():
        got = wait(lambda port=port: ping(port), max(5, until - time.monotonic()))
        say(f"{name} answers", bool(got), f"{got.get('version')}, {time.monotonic() - began:.0f} s after opening the app" if got else "no answer")
    time.sleep(10)
    picture(a.out, "2-studio")
    if failed:              # nothing after this would say more than the logs do
        keep_logs(a.out)
        print(shell(f"logcat -d -t 2000 | grep -E 'Studio|AndroidRuntime|DEBUG|gorillagear' | tail -60", check=False))
        for name in SERVERS:
            print(f"--- {name}\n" + (a.out / f"{name}.log").read_text()[-2500:])
        finish(a.out)
    say("the service stays in front", "isForeground=true" in shell(f"dumpsys activity services {APP}"))

    # The surroundings the app gives its programs, borrowed from one of them
    number = program("phone.py")
    env = [e for e in inside(f"tr '\\0' '\\n' < /proc/{number}/environ").splitlines() if "=" in e] if number else []
    given = "".join(f"export {shlex.quote(e)}; " for e in env)
    say("its programs can be looked at", len(env) > 5, f"{len(env)} settings")

    key = dict(e.split("=", 1) for e in env).get("GORILLAGEAR_DOOR_KEY", "")
    for name, port in SERVERS.items():
        without, with_it = asked(port, "/"), asked(port, "/", key)
        say(f"{name} keeps other apps on the phone out", (without, with_it) == (403, 200), f"{without} without the key, {with_it} with it")

    holds = inside(given + 'cat "$GORILLAGEAR_STUDIO_DIR/apps/hub.json"')
    say("none of it updates itself", all(f'"{name}"' in holds.split('"holds"')[-1].split("]")[0] for name in ("piprompter", "multicam", "anysync")) and '"holds"' in holds, holds[-300:])
    adb("forward", f"tcp:{10000 + ANYSYNC}", f"tcp:{ANYSYNC}")
    for name, port in (("piprompter", 8000), ("multicam", 8080), ("anysync", ANYSYNC)):
        at = section(name, key)
        good = at.startswith(f"http://127.0.0.1:{port}/")
        path = at.split(f":{port}", 1)[-1] if good else ""
        say(f"{name} opens as a section", good and (asked(port, path), asked(port, path, key)) == (403, 200), at)

    print(inside(given + "for p in python3 node ffmpeg; do readlink $(command -v $p); done"))
    heard = inside(given + f"python3 -c {shlex.quote(HEAR)}", 60)
    say("the microphone reaches Python", any(line.endswith("blocks") and int(line.split()[0]) > 20 for line in heard.splitlines()), heard[-600:])
    numbers = inside(given + "node -e 'let s; s |= 0; console.log(s, Buffer.alloc(9000, 65).toString(\"utf8\").length)'")
    say("Node works things out right", numbers == "0 9000", numbers)
    if a.shoot:
        shell("rm -rf /data/local/tmp/shoot")
        adb("push", str(a.shoot), "/data/local/tmp/shoot")
        shell("chmod -R a+rX /data/local/tmp/shoot")
        said = inside(given + 'mkdir -p "$HOME/Videos/Shoots" && cp -r /data/local/tmp/shoot "$HOME/Videos/Shoots/Try" && '
                      'node "$(dirname "$PYTHONHOME")/anysync/src/cli.js" --sync "$HOME/Videos/Shoots/Try" --time', 300)
        last = said.splitlines()[-1:] or [""]
        say("AnySync syncs a shoot", '"result":"check"' in last[0] or '"result":"ready"' in last[0], said[-900:])
        print(inside(given + 'cd "$HOME/Videos/Shoots/Try" && find . -type f'))
        adb("logcat", "-c", check=False)
        made = inside(given + 'cd "$TMPDIR"; ffmpeg -nostdin -hide_banner -y -t 4 -i "$HOME/Videos/Shoots/Try/Camera A/A001.MP4" -an -pix_fmt nv12 -c:v h264_mediacodec -b:v 2M t.mp4; echo "left with $?"; '
                      'ffprobe -v error -count_packets -show_entries stream=codec_name,nb_read_packets -of csv=p=0 t.mp4', 120)
        say("FFmpeg makes a small copy with the phone's own encoder", made.splitlines()[-1:] == ["h264,100"], made[-1500:])
        if "FFmpeg" in "".join(failed):
            print(shell("logcat -d | grep -iE 'ffmpeg|codec|DEBUG|avc' | tail -50", check=False))

    made = inside(given + 'cd "$(dirname "$PYTHONHOME")/anysync" && node -e \'require("./src/engine/practice-shoot").makePracticeShoot(process.env.TMPDIR)'
                  '.then(() => console.log("made"), (e) => console.log(e.message))\'; ls -l "$TMPDIR"', 200)
    say("AnySync makes videos with the phone's encoder", "made" in made.splitlines(), made[-900:])

    # Another app in front and the screen off, for long enough that Android would have stopped an ordinary one
    shell("input keyevent HOME; sleep 2; input keyevent SLEEP; dumpsys deviceidle force-idle", check=False)
    time.sleep(75)
    for name, port in SERVERS.items():
        say(f"{name} still answers with the screen off", bool(wait(lambda port=port: ping(port), 10)))
    shell("dumpsys deviceidle unforce; input keyevent WAKEUP; wm dismiss-keyguard", check=False)
    print(inside("ps -A -o PID,RSS,ARGS"))

    # As a person would: through the bar at the bottom of Studio's page
    shell(f"am start -W -n {APP}/gorillagear.studio.MainActivity")
    time.sleep(3)
    tap("Skip")
    for page, words in (("3-prompter", "Prompter"), ("4-cameras", "Cameras"), ("5-sync", "Sync")):
        if words == "Sync":         # under More on a phone, where the bar has room for four. From Home, as Cameras has a More of its own
            for first in ("Home", "More"):
                tap(first)
                time.sleep(2)
        say(f"Studio's bar has {words}", tap(words))
        time.sleep(12)
        picture(a.out, page)

    # What opens a window on a computer. A phone has the one, so each takes the page's place and leads back
    say("Studio's page has Home", tap("Home"))
    time.sleep(3)
    say("Home has the script", tap("Script full screen"))
    time.sleep(12)
    picture(a.out, "5a-script")
    say("PiPrompter's welcome can be skipped", tap("I know my way round", among=True))
    time.sleep(3)
    say("the script takes the screen, and leads back", tap("Home"))
    time.sleep(6)
    ask = urllib.request.Request(f"http://127.0.0.1:{10000 + SERVERS['studio']}/api/interview/invite", json.dumps({"name": "Try", "host": "Sam", "questions": ["One?", "Two?"]}).encode(),
                                 method="POST", headers={"X-Gorillagear-Door": key, "Content-Type": "application/json", "Host": "127.0.0.1:8070"})
    try:
        with urllib.request.urlopen(ask, timeout=20) as r:
            say("a new phone can hold an interview", r.status == 200)
    except urllib.error.HTTPError as e:
        say("a new phone can hold an interview", False, e.read().decode(errors="replace"))
    tap("More")
    time.sleep(1)
    say("Studio's page has Podcast", tap("Podcast"))
    time.sleep(3)
    say("the call screen can be opened", tap("Open the call screen", below=8))
    time.sleep(12)
    picture(a.out, "5b-call")
    ready = tap("Ready", below=8)
    time.sleep(5)
    picture(a.out, "5c-call")
    say("it can use the camera and the microphone", ready and bool(wait(lambda: gone("Ready"), 20)))
    say("and leads back", tap("Back to Studio", below=8))

    own_camera(key)
    shell(f"am force-stop {APP}")       # the camera's own screen, next, uses the same address

    # The phone as a camera, with the emulator's pretend one. Only the app itself or root may open that screen
    if "root" in adb("root", check=False).stdout.decode():
        adb("wait-for-device")
        adb("forward", "tcp:18090", "tcp:8090")
        shell(f"am start -W -n {APP}/multicam.phone.CameraActivity")
        time.sleep(8)
        picture(a.out, "6-camera")
        try:
            with urllib.request.urlopen("http://127.0.0.1:18090/", timeout=5) as r:
                answer = str(r.status)
        except urllib.error.HTTPError as e:
            answer = str(e.code)            # it answers: a camera has no page
        except OSError as e:
            answer = ""
            print(e)
        say("the phone's camera answers", bool(answer), answer)

    if a.join:
        shell(f"am force-stop {APP}; am start -W -n {APP}/gorillagear.studio.MainActivity --es where ''")
        time.sleep(3)
        tap("Join a Raspberry Pi or computer")
        time.sleep(12)          # it looks round the network first
        picture(a.out, "7-looking")
        tap("Address, like 192.168.0.10")
        shell(f"input text {shlex.quote(a.join)}; input keyevent ENTER")
        time.sleep(8)
        picture(a.out, "8-joined")
        said = shell("uiautomator dump /sdcard/screen.xml >/dev/null; cat /sdcard/screen.xml", check=False)
        say("it joins another Studio", "Join a Raspberry Pi" not in said and "Address, like" not in said and "WebView" in said)

    keep_logs(a.out)
    finish(a.out)


if __name__ == "__main__":
    main()
