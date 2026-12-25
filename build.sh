#!/bin/sh
# Builds the hub for every machine it runs on.
set -e
cd "$(dirname "$0")"
mkdir -p dist
build() { CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w $4" -o "dist/$3" .; }
build linux arm64 gorillagear-studio-pi
build windows amd64 gorillagear-studio.exe "-H windowsgui"
build darwin arm64 gorillagear-studio-mac-apple
build darwin amd64 gorillagear-studio-mac-intel
ls -l dist
