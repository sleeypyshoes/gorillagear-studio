#!/bin/bash
# Puts GORILLAGEAR Studio on a Raspberry Pi with all its parts, and starts them with the Pi. Run it again to update.
# Run it as the person the Pi's apps run as, not as root: it asks for the password itself, once.
#   ./install.sh            put it on, or update it
#   ./install.sh remove     take it off again. Apps that were there before it run as they did
#   ./install.sh prepare    only get this version ready beside the one that runs (Studio's own Update button does this)
#
# Everything is in one folder of that person's: versions/<version>, and "current", which says which of them runs. So an update
# changes "current" and needs no password, and the version before stays there to go back to. Settings, scripts, recordings and
# shoots are elsewhere and are left alone.
# Every removal names its folders as ${x:?}, which stops the script rather than remove something else if one is ever empty.
set -euo pipefail
here=$(cd "$(dirname "$(readlink -f "$0")")" && pwd)
base=${GORILLAGEAR_STUDIO_APP:-$HOME/.local/share/gorillagear/app}
shared=${GORILLAGEAR_STUDIO_DIR:-$HOME/.local/share/gorillagear/studio}
system=/etc/systemd/system
own=$HOME/.config/systemd/user
ours=studio.conf                    # the small file beside a service that was here already
mark="# Written by GORILLAGEAR Studio's install.sh"
this=$(cat "$here/VERSION")

say() { echo "$*"; }
stop() { echo "$*" >&2; exit 1; }
[ "$(id -u)" != 0 ] || stop "Run this without sudo, as the person the apps run as."
[[ $this =~ ^[0-9]+(\.[0-9]+)+$ ]] || stop "This download is damaged. Get it again."

# The person's own service that runs the hub, on a Pi where it was put on that way
user_service() { grep -ls "^ExecStart=.*gorillagear-studio" "$own"/*.service 2>/dev/null | head -n 1 || true; }
there() { systemctl cat "$1" >/dev/null 2>&1; }

prepare() {
  local p to=$base/versions/$this
  if [ -e "$to/.ready" ]; then say "Studio $this is ready."; return; fi
  python3 -c 'import sys; sys.exit(sys.version_info < (3, 11))' || stop "This needs Raspberry Pi OS Bookworm or newer."
  [ "$(df -Pk "$HOME" | awk 'NR==2{print $4}')" -gt 2500000 ] || stop "This needs 2.5 GB free. Nothing was changed."
  say "Getting Studio $this ready. This takes some minutes, and nothing that runs is touched."
  rm -rf "${base:?}/versions/${this:?}"          # one that was cut short
  mkdir -p "$to"
  cp -R "$here"/{gorillagear-studio,install.sh,VERSION,LICENSE,NOTICE.md,fonts,Parts} "$to/"
  for p in piprompter multicam; do
    python3 -m venv "$to/Parts/$p/venv"
    "$to/Parts/$p/venv/bin/pip" install -q --disable-pip-version-check --no-deps --only-binary :all: --require-hashes -r "$to/Parts/$p/packages.txt"
    "$to/Parts/$p/venv/bin/pip" install -q --disable-pip-version-check --no-deps --no-index "$to/Parts/$p"/*.whl
    "$to/Parts/$p/venv/bin/pip" check --disable-pip-version-check >/dev/null        # nothing they need is missing
  done
  cat > "$to/Parts/anysync/anysync" <<'END'
#!/bin/sh
exec node "$(dirname "$(readlink -f "$0")")/src/cli.js" "$@"
END
  chmod +x "$to/Parts/anysync/anysync"
  # Each has to start here before it may take the place of one that works
  "$to/gorillagear-studio" --version >/dev/null
  "$to/Parts/piprompter/venv/bin/autocue" --help >/dev/null
  "$to/Parts/multicam/venv/bin/python" -m multicam --help >/dev/null
  node --check "$to/Parts/anysync/src/cli.js"
  touch "$to/.ready"
}

# What a service that was here already runs, with only the program changed: its settings and addresses stay
same_but_ours() { # service, part
  local line program rest bin=$base/current/Parts/$2/venv/bin
  line=$(systemctl cat "$1" | awk -v ours="/$1.service.d/$ours" '/^# \//{skip = index($0, ours)} !skip && /^ExecStart=./' | tail -n 1)
  line=${line#ExecStart=}
  program=${line%% *}; rest=${line#"$program"}
  case "$2:$(basename "$program")$rest" in
    piprompter:autocue*) echo "$bin/autocue$rest" ;;
    piprompter:python*" -m autocue"*|multicam:python*" -m multicam"*) echo "$bin/python$rest" ;;
    multicam:multicam*) echo "$bin/multicam$rest" ;;
    *) return 1 ;;
  esac
}

beside() { # the file, what to run
  printf '%s\n[Service]\nExecStart=\nExecStart=%s\nRestart=always\nRestartSec=2\n' "$mark" "$2" > "$1"
}

service() { # the file, its name, where it works, what to run
  cat > "$1" <<END
$mark
[Unit]
Description=$2
After=network-online.target sound.target
Wants=network-online.target

[Service]
User=$(id -un)
WorkingDirectory=$3
ExecStart=$4
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
END
}

answers() { # port, version
  local i
  for i in $(seq 90); do curl -fs "http://127.0.0.1:$1/api/ping" 2>/dev/null | grep -Eq "\"version\": ?\"$2\"" && return; sleep 1; done
  return 1
}
version_of() { python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "$base/current/Parts/$1.json"; }
port_of() { python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["port"])' "$shared/running/$1.json" 2>/dev/null || echo "$2"; }

point() { # current at a version
  ln -sfn "versions/$1" "$base/current.new"
  mv -T "$base/current.new" "$base/current"
}

# AnySync has no service: the others start it, by this note
note() { # the program, what it says about itself
  mkdir -p "$shared/apps"
  python3 - "$shared/apps/anysync.json" "$1" "$2" <<'END'
import json, os, sys, time
path, launch, says = sys.argv[1:]
note = {**json.load(open(says)), "launch": [launch], "installed_at": time.strftime("%Y-%m-%dT%H:%M:%S%z")}
with open(path + ".new", "w") as f:
    json.dump(note, f, indent=2)
os.replace(path + ".new", path)
END
}

restart_hub() { # its unit, if it is the person's own
  [ -n "$1" ] || return 0
  systemctl --user daemon-reload
  systemctl --user restart "$(basename "$1")"
}

install_all() {
  local work before unit part name line old bad="" missing=() did=() code=0
  [ "$(uname -m)" = aarch64 ] || stop "This needs 64-bit Raspberry Pi OS."
  command -v node >/dev/null || missing+=(nodejs)
  command -v ffmpeg >/dev/null || missing+=(ffmpeg)
  command -v curl >/dev/null || missing+=(curl)
  python3 -c 'import ensurepip' 2>/dev/null || missing+=(python3-venv)
  [[ $(/sbin/ldconfig -p) == *libportaudio.so.2* ]] || missing+=(libportaudio2)
  if [ ${#missing[@]} -gt 0 ]; then
    say "Studio needs these from Raspberry Pi OS: ${missing[*]}"
    sudo apt-get update -q
    sudo apt-get install -y -q "${missing[@]}"
  fi
  prepare
  before=$(basename "$(readlink "$base/current" 2>/dev/null || true)")

  # Everything is worked out before anything is changed
  work=$(mktemp -d)
  for part in piprompter multicam; do
    if [ $part = piprompter ]; then name=autocue; else name=multicam; fi
    if there $name && ! grep -qsF "$mark" "$system/$name.service"; then
      line=$(same_but_ours $name $part) || stop "The service $name on this Pi starts in a way this doesn't know, so nothing was changed."
      beside "$work/$name.beside" "$line"
    elif [ $part = piprompter ]; then
      service "$work/$name.service" "PiPrompter" "$HOME/PiPrompter" "$base/current/Parts/piprompter/venv/bin/autocue --host 0.0.0.0 --port 8000 --model-id vosk-en-gb-small"
    else
      service "$work/$name.service" "Multicam" "$HOME" "$base/current/Parts/multicam/venv/bin/python -m multicam --config $HOME/.config/multicam/config.json --host 0.0.0.0 --port 8080"
    fi
  done
  unit=$(user_service)
  if [ -n "$unit" ]; then beside "$work/hub.beside" "$base/current/gorillagear-studio --service --installed"
  else service "$work/gorillagear-studio.service" "GORILLAGEAR Studio" "$HOME" "$base/current/gorillagear-studio --service --installed"; fi
  sudo -v

  # Never while something is recording, running a script, copying or uploading
  "$base/versions/$this/gorillagear-studio" --close-parts > "$work/said" || code=$?
  [ $code != 3 ] || stop "$(cat "$work/said")"

  mkdir -p "$HOME/PiPrompter" "$HOME/.config/multicam"
  point "$this"
  for name in autocue multicam; do
    if [ -e "$work/$name.beside" ]; then
      sudo mkdir -p "$system/$name.service.d"
      sudo install -m 644 "$work/$name.beside" "$system/$name.service.d/$ours"
    else sudo install -m 644 "$work/$name.service" "$system/$name.service"; fi
    did+=("$name")
  done
  if [ -n "$unit" ]; then
    mkdir -p "$unit.d"
    cp "$work/hub.beside" "$unit.d/$ours"
  else
    sudo install -m 644 "$work/gorillagear-studio.service" "$system/gorillagear-studio.service"
    did+=(gorillagear-studio)
  fi
  old=$shared/apps/anysync.json
  if [ -e "$old" ] && [ ! -e "$base/anysync-before.json" ] && ! grep -qF "$base/current" "$old"; then cp "$old" "$base/anysync-before.json"; fi
  note "$base/current/Parts/anysync/anysync" "$base/current/Parts/anysync.json"
  sudo systemctl daemon-reload
  sudo systemctl enable -q "${did[@]}"
  sudo systemctl restart "${did[@]}"
  restart_hub "$unit"

  say "Starting. The first time, the Prompter gets its speech model, which takes a minute."
  answers "$(port_of piprompter 8000)" "$(version_of piprompter)" || bad="Prompter (journalctl -u autocue)"
  answers "$(port_of multicam 8080)" "$(version_of multicam)" || bad="${bad:+$bad and }Cameras (journalctl -u multicam)"
  answers "$(port_of hub 8070)" "$this" || bad="${bad:+$bad and }Studio itself"
  if [ -n "$bad" ]; then
    say "These didn't start: $bad"
    if [ -z "$before" ]; then
      remove >/dev/null
      stop "Studio was taken off again, and what was there before runs as it did."
    elif [ "$before" != "$this" ] && [ -e "$base/versions/$before/.ready" ]; then
      point "$before"
      sudo systemctl restart "${did[@]}"
      restart_hub "$unit"
      stop "It is back to Studio $before."
    fi
    exit 1
  fi
  if [ -e /opt/gorillagear-studio ]; then sudo rm -rf /opt/gorillagear-studio; fi        # where it was before 0.11.0
  say "GORILLAGEAR Studio $this is on, with PiPrompter $(version_of piprompter), Multicam $(version_of multicam) and AnySync $(version_of anysync)."
  say "Open http://$(hostname).local:8070 on this network."
}

remove() {
  local name unit said back=() code=0
  if [ -e "$base/current/gorillagear-studio" ]; then
    said=$("$base/current/gorillagear-studio" --close-parts) || code=$?
    [ $code != 3 ] || stop "$said"
  fi
  for name in autocue multicam gorillagear-studio; do
    if [ -e "$system/$name.service.d/$ours" ]; then
      sudo rm -f "${system:?}/${name:?}.service.d/${ours:?}"
      sudo rmdir "${system:?}/${name:?}.service.d" 2>/dev/null || true         # only if it is empty
      back+=("$name")
    elif grep -qsF -e "$mark" -e "ExecStart=/opt/gorillagear-studio/" "$system/$name.service"; then
      sudo systemctl disable -q --now "$name" 2>/dev/null || true
      sudo rm -f "${system:?}/${name:?}.service"
    fi
  done
  sudo systemctl daemon-reload
  [ ${#back[@]} = 0 ] || sudo systemctl restart "${back[@]}"
  unit=$(user_service)
  if [ -n "$unit" ] && [ -e "$unit.d/$ours" ]; then
    rm -f "${unit:?}.d/${ours:?}"
    rmdir "${unit:?}.d" 2>/dev/null || true
    restart_hub "$unit"
  fi
  if grep -qsF "$base/current" "$shared/apps/anysync.json"; then
    if [ -e "$base/anysync-before.json" ]; then mv "$base/anysync-before.json" "$shared/apps/anysync.json"; else rm -f "${shared:?}/apps/anysync.json"; fi
  fi
  if [ -e /opt/gorillagear-studio ]; then sudo rm -rf /opt/gorillagear-studio; fi
  rm -f "${base:?}/current"
  rm -rf "${base:?}/versions"
  say "GORILLAGEAR Studio is off this Pi. Your settings, scripts, recordings and shoots are still here."
}

case "${1:-}" in
  "") install_all ;;
  prepare) prepare ;;
  remove) remove ;;
  *) stop "usage: ./install.sh [remove]" ;;
esac
