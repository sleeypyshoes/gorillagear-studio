#!/bin/sh
# Makes the Raspberry Pi download, dist/GORILLAGEAR-Studio-X-pi.tar.gz, from the hub (./build.sh first).
set -e
cd "$(dirname "$0")/.."
version=$(sed -n 's/^\tVersion *= "\(.*\)"/\1/p' internal/hub/hub.go)
name=GORILLAGEAR-Studio-$version-pi
rm -rf "dist/$name"
mkdir -p "dist/$name/fonts"
cp dist/gorillagear-studio-pi "dist/$name/gorillagear-studio"
cp packaging/pi/install.sh LICENSE NOTICE.md "dist/$name/"
cp internal/hub/web/fonts/*.txt "dist/$name/fonts/"
chmod 755 "dist/$name/gorillagear-studio" "dist/$name/install.sh"
tar -C dist --owner=0 --group=0 -czf "dist/$name.tar.gz" "$name"
rm -rf "dist/$name"
(cd dist && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
ls -l "dist/$name.tar.gz"
