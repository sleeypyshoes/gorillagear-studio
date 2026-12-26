#!/bin/bash
# Tries the Raspberry Pi download on a 64-bit ARM Linux machine with systemd, such as GitHub's. Never on a Pi that is used: it
# puts Studio on and takes it off, and makes and removes services called autocue and multicam.
#   packaging/try_pi.sh     after ./build.sh
set -euo pipefail
cd "$(dirname "$0")/.."
[ -n "${CI:-}" ] || { echo "Only for a build machine"; exit 1; }
work=$(mktemp -d)
base=$HOME/.local/share/gorillagear/app
shared=$HOME/.local/share/gorillagear/studio
system=/etc/systemd/system
export XDG_RUNTIME_DIR=/run/user/$(id -u)
json='Content-Type: application/json'

ok() { echo "ok   $*"; }
bad() {
  echo "BAD  $*"
  for u in autocue multicam gorillagear-studio; do echo "--- $u"; sudo journalctl -u $u --no-pager -n 40 || true; done
  echo "--- the person's own"; journalctl --user --no-pager -n 60 || true
  exit 1
}
is() { # port, id, version: within two minutes
  for _ in $(seq 120); do
    curl -fs "http://127.0.0.1:$1/api/ping" 2>/dev/null | python3 -c 'import json, sys; p = json.load(sys.stdin); sys.exit((p["id"], p["version"]) != (sys.argv[1], sys.argv[2]))' "$2" "$3" 2>/dev/null && return
    sleep 1
  done
  bad "$2 $3 doesn't answer at $1"
}
says() { python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "$base/current/Parts/$1.json"; }
opens() { # a part, as a section of Studio
  curl -fs -X POST -H "$json" -d '{}' "http://127.0.0.1:8070/api/apps/$1/section" | grep -q '?in=studio' || bad "$1 doesn't open inside Studio"
  ok "$1 opens inside Studio"
}
all_of() { # Studio's version
  is 8070 hub "$1"; is 8000 piprompter "$(says piprompter)"; is 8080 multicam "$(says multicam)"
  ok "Studio $1 runs, with PiPrompter $(says piprompter) and Multicam $(says multicam)"
}
at() { [ "$(readlink "$base/current")" = "versions/$1" ] || bad "current is $(readlink "$base/current"), not $1"; }
ask_update() { curl -fsS -X POST -H "$json" -d "{\"version\":\"$1\"}" http://127.0.0.1:8070/api/update >/dev/null; }
update_now() { curl -fs http://127.0.0.1:8070/api/state | python3 -c 'import json, sys; print(json.dumps(json.load(sys.stdin).get("update") or {}))'; }

# Three downloads: 1.0.0, 1.0.1, and 1.0.2, whose Cameras don't start. They look for new versions in a stand-in for GitHub
page=http://127.0.0.1:8999/releases.json
for v in 1.0.0 1.0.1 1.0.2; do
  CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-X github.com/sleeypyshoes/gorillagear-studio/internal/hub.Version=$v -X github.com/sleeypyshoes/gorillagear-studio/internal/hub.releasesPage=$page" -o "$work/hub-$v" .
  python3 packaging/build_pi.py --hub "$work/hub-$v" --version $v >/dev/null
  mkdir "$work/$v"
  tar -C "$work/$v" --strip-components=1 -xzf "dist/GORILLAGEAR-Studio-$v-pi.tar.gz"
done
rm -f dist/GORILLAGEAR-Studio-1.0.?-pi.tar.gz.sha256
echo 'raise SystemExit("this one is broken")' > "$work/broken.py"
python3 - "$work/1.0.2/Parts/multicam" "$work/broken.py" <<'END'
import pathlib, sys, zipfile
wheel, = pathlib.Path(sys.argv[1]).glob("multicam*.whl")
with zipfile.ZipFile(wheel) as z:
    files = {n: z.read(n) for n in z.namelist()}
# --help still works, as install.sh asks it that much, but it doesn't start
name = "multicam/__main__.py"
files[name] = files[name].replace(b"from __future__ import annotations\n", b"from __future__ import annotations\nimport sys as _s\nif '--help' not in _s.argv: raise SystemExit('broken for the test')\n", 1)
assert b"broken for the test" in files[name]
with zipfile.ZipFile(wheel, "w") as z:
    for n, held in files.items():
        z.writestr(n, held)
END
tar -C "$work" --transform 's,^1.0.2,GORILLAGEAR-Studio-1.0.2-pi,' -czf dist/GORILLAGEAR-Studio-1.0.2-pi.tar.gz 1.0.2
mv dist/GORILLAGEAR-Studio-1.0.?-pi.tar.gz "$work/"
python3 - "$work" <<'END'
import hashlib, json, pathlib, sys
folder, out = pathlib.Path(sys.argv[1]), []
for v in ("1.0.2", "1.0.1", "1.0.0"):
    f = folder / f"GORILLAGEAR-Studio-{v}-pi.tar.gz"
    out.append({"tag_name": f"v{v}", "html_url": "http://127.0.0.1:8999/", "assets": [{"name": f.name, "browser_download_url": f"http://127.0.0.1:8999/{f.name}",
                "digest": "sha256:" + hashlib.sha256(f.read_bytes()).hexdigest(), "size": f.stat().st_size}]})
(folder / "all.json").write_text(json.dumps(out))
(folder / "releases.json").write_text(json.dumps(out[1:]))
END
python3 -m http.server 8999 --bind 127.0.0.1 --directory "$work" >/dev/null 2>&1 &
server=$!
trap 'kill $server' EXIT

echo "== A clean Pi"
"$work/1.0.0/install.sh"
at 1.0.0; all_of 1.0.0
for u in autocue multicam gorillagear-studio; do systemctl is-enabled -q $u || bad "$u doesn't start with the Pi"; done
for p in piprompter multicam anysync; do opens $p; done
"$work/1.0.0/install.sh" >/dev/null; all_of 1.0.0; ok "it goes in again over itself"
"$work/1.0.0/install.sh" remove
if curl -fs http://127.0.0.1:8070/api/ping || curl -fs http://127.0.0.1:8000/api/ping || [ -e $system/autocue.service ] || [ -e "$base/versions" ]; then bad "something is left of it"; fi
[ -d "$HOME/PiPrompter" ] || bad "the person's own folder went with it"
ok "it comes off, and leaves the person's own files"

echo "== A Pi that has the apps already, each on its own"
mkdir -p "$HOME/project" "$HOME/.config/multicam" "$HOME/.config/systemd/user"
echo 'theme: {}' > "$HOME/project/.autocue.yaml"
for a in autocue multicam; do
  p=$([ $a = autocue ] && echo piprompter || echo multicam)
  python3 -m venv "$HOME/$a-venv"
  "$HOME/$a-venv/bin/pip" install -q --no-deps --only-binary :all: --require-hashes -r "$work/1.0.0/Parts/$p/packages.txt"
  "$HOME/$a-venv/bin/pip" install -q --no-deps --no-index "$work/1.0.0/Parts/$p"/*.whl
done
unit() { printf '[Unit]\nDescription=%s\n[Service]\nUser=%s\nWorkingDirectory=%s\nExecStart=%s\nRestart=on-failure\n[Install]\nWantedBy=multi-user.target\n' "$1" "$(id -un)" "$2" "$3" | sudo tee "$system/$1.service" >/dev/null; }
unit autocue "$HOME/project" "$HOME/autocue-venv/bin/autocue --host 0.0.0.0 --port 8000 --model-id vosk-en-gb-small"
unit multicam "$HOME" "$HOME/multicam-venv/bin/python -m multicam --config $HOME/.config/multicam/config.json --host 0.0.0.0 --port 8080"
mkdir -p "$base"; cp "$work/hub-1.0.0" "$base/gorillagear-studio"
printf '[Service]\nExecStart=%s --service --installed\nRestart=on-failure\n[Install]\nWantedBy=default.target\n' "$base/gorillagear-studio" > "$HOME/.config/systemd/user/gorillagear-studio.service"
sudo loginctl enable-linger "$(id -un)"
for _ in $(seq 20); do [ -S "$XDG_RUNTIME_DIR/bus" ] && break; sleep 1; done
sudo systemctl daemon-reload; sudo systemctl enable -q --now autocue multicam
systemctl --user daemon-reload; systemctl --user enable -q --now gorillagear-studio
is 8070 hub 1.0.0; is 8000 piprompter "$(python3 -c 'import json;print(json.load(open("packaging/apps.json"))["piprompter"]["version"])')"
"$work/1.0.0/install.sh"
at 1.0.0; all_of 1.0.0
[ ! -e $system/gorillagear-studio.service ] || bad "there is a second Studio"
[ "$(readlink "/proc/$(systemctl show -p MainPID --value autocue)/cwd")" = "$HOME/project" ] || bad "PiPrompter lost its own folder"
tr '\0' ' ' < "/proc/$(systemctl show -p MainPID --value autocue)/cmdline" | grep -q "current/Parts/piprompter.*--model-id vosk-en-gb-small" || bad "PiPrompter isn't the new one, or lost how it was started"
ok "it takes over what was there, with its settings"

echo "== The Update button, with no password to be had"
sudo -k
shows() { for _ in $(seq 40); do update_now | grep -q "$1" && return; sleep 1; done; bad "the update says $(update_now), not $1"; }
shows '"version": "1.0.1"'
ask_update 1.0.1
for _ in $(seq 300); do curl -fs http://127.0.0.1:8070/api/ping | grep -q '"version":"1.0.1"' && break; sleep 1; done
all_of 1.0.1; at 1.0.1; shows '"done": "1.0.1"'; opens anysync
ok "it updates itself and every part"

cp "$work/all.json" "$work/releases.json"
systemctl --user restart gorillagear-studio; is 8070 hub 1.0.1; shows '"version": "1.0.2"'
ask_update 1.0.2
for _ in $(seq 300); do curl -fs http://127.0.0.1:8070/api/ping | grep -q '"version":"1.0.2"' && break; sleep 1; done
ok "one whose cameras don't start goes in"
for _ in $(seq 400); do curl -fs http://127.0.0.1:8070/api/ping | grep -q '"version":"1.0.1"' && break; sleep 1; done
all_of 1.0.1; at 1.0.1; shows "didn.t go in"
ok "and it goes back by itself, and says so"

ask_update 1.0.0
for _ in $(seq 100); do curl -fs http://127.0.0.1:8070/api/ping | grep -q '"version":"1.0.0"' && break; sleep 1; done
all_of 1.0.0; at 1.0.0; ok "the person can go back"

"$base/current/install.sh" remove
is 8070 hub 1.0.0
tr '\0' ' ' < "/proc/$(systemctl show -p MainPID --value autocue)/cmdline" | grep -q "$HOME/autocue-venv" || bad "PiPrompter isn't what it was before"
[ -e "$HOME/project/.autocue.yaml" ] || bad "PiPrompter's settings went"
ok "taken off, the apps that were there run as they did"
