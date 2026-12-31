#!/bin/bash
# Builds Studio for the iPhone simulator, starts it there and checks that all of it works.
#   try_it.sh <runtime.zip> <an empty work folder>     see build.sh
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
"$here/build.sh" "$1" "$2"
cd "$2"
APP=uk.gorillagear.studio.test
failed=0
say() { if [ "$1" = 0 ]; then echo "ok   $2"; else echo "FAIL $2"; failed=1; fi; }

echo "== run"
xcrun -sdk iphonesimulator clang -target arm64-apple-ios17.0-simulator -dynamiclib -Wall "$here/like_a_phone.c" -o like_a_phone.dylib
export SIMCTL_CHILD_DYLD_INSERT_LIBRARIES=$PWD/like_a_phone.dylib
phone=$(xcrun simctl list devices available -j | python3 -c 'import json,sys; print([d["udid"] for v in json.load(sys.stdin)["devices"].values() for d in v if "iPhone" in d["name"]][-1])')
xcrun simctl boot "$phone" || true
xcrun simctl bootstatus "$phone" > /dev/null
xcrun simctl install "$phone" Studio.app
xcrun simctl privacy "$phone" grant microphone $APP
picture() {        # small, and in the log itself, for whoever can read only that
  xcrun simctl io "$phone" screenshot --type=jpeg "$1.jpg" > /dev/null 2>&1 || return 0
  sips -Z 900 -s formatOptions 60 "$1.jpg" > /dev/null
  echo "PICTURE $1 $(base64 -i "$1.jpg" | tr -d '\n')"
}
xcrun simctl launch "$phone" $APP > /dev/null
sleep 5
picture i0-choose
xcrun simctl terminate "$phone" $APP
SIMCTL_CHILD_GORILLAGEAR_WHERE=here SIMCTL_CHILD_GORILLAGEAR_TRY=1 SIMCTL_CHILD_GORILLAGEAR_TOUR=Prompter,Cameras,Sync xcrun simctl launch --console-pty "$phone" $APP > said.txt 2>&1 &
answers() { curl -fsS -m 5 "http://127.0.0.1:$1/api/ping" 2>/dev/null; }
until=$((SECONDS + 90))
for port in 8070 8000 8080 8060; do
  while [ $SECONDS -lt $until ]; do if answers $port; then echo "  <- $port"; break; fi; sleep 2; done
done
sections() {       # sections <what it said> <what the pictures are called>
  for name in Prompter Cameras Sync; do
    for _ in $(seq 90); do if grep -q "TOUR $name" "$1"; then break; fi; sleep 1; done
    grep -q "TOUR $name ok" "$1" && got=0 || got=1
    say $got "$name opens as a section ($2)"
    picture "$2-$name"
  done
}
sections said.txt i
for _ in $(seq 90); do if grep -q "TRIED sync" said.txt && grep -q "TRIED network" said.txt; then break; fi; sleep 3; done
for port in 8070 8000 8080 8060; do
  answers $port > /dev/null && got=0 || got=1
  say $got "$port answers"
  # The simulator shares this Mac's own address, so this is another app on the phone
  code=$(curl -s -m 5 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/" || true)
  [ "$code" = 403 ] && got=0 || got=1
  say $got "$port keeps other apps on the phone out ($code)"
done
for want in "speech ok" "video ok" "video in asyncio ok" "microphone ok" "speaker ok" "sync ok" "camera ok" "network ok"; do grep -q "TRIED $want" said.txt && got=0 || got=1; say $got "$want"; done
ps -axo rss,command | grep '[S]tudio.app/Studio' || say 1 "the app is still open"
# Joining: another Studio, on this Mac, in place of the phone's own
xcrun simctl terminate "$phone" $APP || true         # it may have closed by itself: what it said comes last
(cd "$here/../.." && go build -o "$OLDPWD/other-studio" .)
./other-studio -service -kind computer -machine other-studio -dir "$PWD/other" > /dev/null 2>&1 &
other=$!
for _ in $(seq 20); do if answers 8070 | grep -q other-studio; then break; fi; sleep 1; done
SIMCTL_CHILD_GORILLAGEAR_WHERE=http://127.0.0.1:8070 xcrun simctl launch "$phone" $APP > /dev/null
sleep 12
picture i-joined
kill $other
xcrun simctl shutdown "$phone"         # or both would answer on this Mac's own address

echo "== iPad"
phone=$(xcrun simctl list devices available -j | python3 -c 'import json,sys; print([d["udid"] for v in json.load(sys.stdin)["devices"].values() for d in v if "iPad" in d["name"]][-1])')
xcrun simctl boot "$phone" || true
xcrun simctl bootstatus "$phone" > /dev/null
xcrun simctl install "$phone" Studio.app
xcrun simctl privacy "$phone" grant microphone $APP         # no one is there to say yes
xcrun simctl privacy "$phone" grant camera $APP || true
xcrun simctl launch "$phone" $APP > /dev/null
sleep 5
picture ipad-choose
xcrun simctl terminate "$phone" $APP
shoot="$(xcrun simctl get_app_container "$phone" $APP data)/Documents/PiPrompter/sessions/Bike review, day 1"
mkdir -p "$shoot"
echo '{"format":"shoot","version":1,"id":"try","name":"Bike review","started":{"ts":1798300000000},"takes":[],"devices":[]}' > "$shoot/shoot.json"
SIMCTL_CHILD_GORILLAGEAR_WHERE=here SIMCTL_CHILD_GORILLAGEAR_TOUR=Prompter,Cameras,Sync xcrun simctl launch --console-pty "$phone" $APP > ipad.txt 2>&1 &
for _ in $(seq 45); do if answers 8070 > /dev/null; then break; fi; sleep 2; done
sections ipad.txt ipad
# What opens a window on a computer. The last of it leaves Studio for the Files app
for what in Script Home Interview; do
  for _ in $(seq 60); do if grep -qE "TOUR ($what (ok|didn't)|over)" ipad.txt; then break; fi; sleep 1; done
  sleep 2
  picture "ipad-$what"
done
# Another machine asks for this iPad's camera, and gets a moving picture of it
papers="$(xcrun simctl get_app_container "$phone" $APP data)/Documents"
left() { for _ in $(seq 180); do if [ -e "$papers/$1" ]; then return 0; fi; if grep -q "TOUR over" ipad.txt; then return 1; fi; sleep 1; done; return 1; }
if left tour-asked; then sleep 1; picture ipad-Asked; rm "$papers/tour-asked"; fi
if left tour-lent; then
  read -r key lent < "$papers/tour-lent" || true
  curl -sS -m 8 -H "X-Gorillagear-Door: $key" -H "X-Studio-Name: Desktop" "http://127.0.0.1:8070/api/lend/cam/$lent/stream/$lent" -o lent.mjpeg || true      # it never ends by itself
  picture ipad-Lent
  rm "$papers/tour-lent"
fi
pictures=$(python3 -c 'import sys; print(open(sys.argv[1], "rb").read().count(b"Content-Type: image/jpeg"))' lent.mjpeg || echo 0)
[ "$pictures" -ge 5 ] && got=0 || got=1; say $got "its camera is seen from another machine, $pictures pictures (ipad)"
for _ in $(seq 90); do if grep -q "TOUR over" ipad.txt; then break; fi; sleep 1; done
sleep 4
picture ipad-Files
for what in Script Home Interview Recording Back List "This iPad again" "Asked for its camera" "Question gone"; do grep -q "TOUR $what ok" ipad.txt && got=0 || got=1; say $got "$what, all in the one window (ipad)"; done
grep -q "HANDED shareddocuments ok" ipad.txt && got=0 || got=1; say $got "a shoot's folder is shown in Files (ipad)"
grep -E "TOUR|HANDING|HANDED|ASKED|WENT|FAILED|ENDED" ipad.txt | cut -c1-600
for port in 8070 8000 8080 8060; do answers $port > /dev/null && got=0 || got=1; say $got "$port still answers (ipad)"; done
grep REFUSED said.txt ipad.txt && say 1 "nothing a real one would end the app for" || say 0 "nothing a real one would end the app for"
grep TRIED said.txt || true         # first, and whole: two engines can write on one line
[ $failed = 0 ] || python3 "$here/crashed.py" "$HOME/Library/Logs/DiagnosticReports" || true
grep -v VoskAPI said.txt | grep -v aiohttp.access | tail -120 | cut -c1-400
exit $failed
