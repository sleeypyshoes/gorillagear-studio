#!/bin/sh
# Puts GORILLAGEAR Studio on a Raspberry Pi and starts it with the Pi, or updates it. Run it as the person the Pi's apps run as,
# not as root: it asks for sudo itself. "./install.sh remove" takes it off again. Settings and shoots are left alone.
set -e
cd "$(dirname "$0")"
to=/opt/gorillagear-studio
unit=/etc/systemd/system/gorillagear-studio.service
if [ "$(id -u)" = 0 ]; then echo "Run this without sudo, as the person the apps run as."; exit 1; fi

if [ "$1" = remove ]; then
  sudo systemctl disable --now gorillagear-studio 2>/dev/null || true
  sudo rm -rf "$unit" "$to"
  sudo systemctl daemon-reload
  echo "GORILLAGEAR Studio is off this Pi. Your apps, settings and shoots are still here."
  exit 0
fi

if [ "$(uname -m)" != aarch64 ]; then echo "This needs 64-bit Raspberry Pi OS."; exit 1; fi
sudo systemctl stop gorillagear-studio 2>/dev/null || true
sudo mkdir -p "$to"
sudo cp gorillagear-studio LICENSE NOTICE.md "$to/"
sudo cp -r fonts "$to/"
sudo chmod 755 "$to/gorillagear-studio"
sudo tee "$unit" >/dev/null <<END
[Unit]
Description=GORILLAGEAR Studio
After=network-online.target
Wants=network-online.target

[Service]
User=$(id -un)
ExecStart=$to/gorillagear-studio --service --installed
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
END
sudo systemctl daemon-reload
sudo systemctl enable --now gorillagear-studio
echo "GORILLAGEAR Studio $("$to/gorillagear-studio" --version) is on. Open http://$(hostname).local:8070 on this network."
