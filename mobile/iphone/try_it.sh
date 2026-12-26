#!/bin/bash
# Can all of Studio's engines run inside one iPhone program? Builds a bare test app for the iPhone simulator and asks it.
#   try_it.sh <runtime.zip from ../android/build_runtime.py> <an empty work folder>     on an Apple-chip Mac with Xcode, Go and Python 3
# Nothing is signed with anyone's key, and nothing here goes on a real iPhone.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) studio=$(cd "$here/../.." && pwd) runtime=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mkdir -p "$2" && cd "$2"
work=$PWD
TARGET="-target arm64-apple-ios17.0-simulator -isysroot $(xcrun --sdk iphonesimulator --show-sdk-path)"

echo "== parts"
curl -fsSL --retry 3 -o python.tgz https://www.python.org/ftp/python/3.15.3/python-3.15.3-iOS-XCframework.tar.gz
curl -fsSL --retry 3 -o node.tgz https://registry.npmjs.org/nodejs-mobile-react-native/-/nodejs-mobile-react-native-18.20.4.tgz
curl -fsSL --retry 3 -o vosk.tgz https://registry.npmjs.org/react-native-vosk/-/react-native-vosk-2.1.6.tgz
for p in python node vosk; do mkdir $p; tar xzf $p.tgz -C $p; done
python3 -m pip download -q --no-deps --only-binary :all: --python-version 3.15 --implementation cp --abi cp315 --platform ios_17_0_arm64_iphonesimulator --platform ios_13_0_arm64_iphonesimulator \
  -d wheels numpy==2.6.0rc1 aiohttp==3.14.5 multidict==7.3.0 pillow==13.0.0

echo "== studio"
echo "{\"Replace\": {\"$studio/on_iphone.go\": \"$here/_studio.go\"}}" > overlay.json
(cd "$studio" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 CC="$(xcrun --sdk iphonesimulator -f clang)" CGO_CFLAGS="$TARGET" CGO_LDFLAGS="$TARGET" \
  go build -overlay "$work/overlay.json" -buildmode=c-archive -o "$work/libstudio.a" .)

echo "== app"
PY=$(dirname "$(find "$work/python" -type d -path '*simulator*' -name Python.framework | head -1)")
ND=$work/node/package/ios/NodeMobile.xcframework/ios-arm64_x86_64-simulator
VO=$work/vosk/package/ios/libvosk.xcframework/ios-arm64_x86_64-simulator
mkdir -p Probe.app/Frameworks Probe.app/code Probe.app/python/lib runtime
xcrun clang $TARGET -fobjc-arc -F "$PY" -F "$ND" "$here/main.m" libstudio.a "$VO/libvosk.a" -framework Python -framework NodeMobile -framework UIKit -framework Foundation \
  -framework Accelerate -framework Security -framework CoreFoundation -lresolv -lc++ -Wl,-export_dynamic -Wl,-rpath,@executable_path/Frameworks -o Probe.app/Probe
cp -R "$PY/Python.framework" "$ND/NodeMobile.framework" Probe.app/Frameworks/
unzip -q "$runtime" -d runtime
for part in piprompter multicam anysync models; do cp -R "runtime/$part" Probe.app/code/; done
# Python's own modules: those every kind shares, then this kind's compiled ones
for lib in "$(dirname "$PY")/lib" "$PY/lib" "$PY/lib-arm64"; do [ ! -d "$lib" ] || cp -R "$lib/" Probe.app/python/lib/; done
site=Probe.app/python/lib/python3.15/site-packages
mkdir -p "$site"
for part in runtime/python/lib/python3.14/site-packages/*; do
  case $(basename "$part") in numpy|aiohttp|multidict|PIL|sitecustomize.py) ;; *) cp -R "$part" "$site/" ;; esac
done
for w in wheels/*.whl; do unzip -qo "$w" -d "$site"; done
cp "$here/all_in_one.py" "$here/node.js" Probe.app/code/
cat > Probe.app/Info.plist <<P
<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>Probe</string><key>CFBundleIdentifier</key><string>studio.probe</string><key>CFBundleName</key><string>Probe</string>
<key>CFBundlePackageType</key><string>APPL</string><key>CFBundleVersion</key><string>1</string><key>CFBundleShortVersionString</key><string>1</string>
<key>MinimumOSVersion</key><string>17.0</string><key>UILaunchScreen</key><dict/><key>UIDeviceFamily</key><array><integer>1</integer></array></dict></plist>
P
codesign --force -s - Probe.app/Frameworks/*.framework Probe.app      # "-" is nobody: the simulator only wants it sealed
du -sh Probe.app

echo "== run"
phone=$(xcrun simctl list devices available -j | python3 -c 'import json,sys; print([d["udid"] for v in json.load(sys.stdin)["devices"].values() for d in v if "iPhone" in d["name"]][-1])')
xcrun simctl boot "$phone" || true
xcrun simctl bootstatus "$phone" > /dev/null
xcrun simctl install "$phone" Probe.app
xcrun simctl launch --console-pty "$phone" studio.probe > said.txt 2>&1 &
answers() { curl -fsS -m 5 "http://127.0.0.1:$1/api/ping" 2>/dev/null; }
until=$((SECONDS + 75))
for port in 8070 8000 8080; do
  while [ $SECONDS -lt $until ]; do if answers $port; then echo "  <- $port"; break; fi; sleep 2; done
done
ps -axo rss,command | grep '[P]robe.app/Probe' || echo "the app is gone"
grep -v VoskAPI said.txt | tail -150
missing=0
for port in 8070 8000 8080; do if answers $port > /dev/null; then echo "ok   $port"; else echo "FAIL nothing on $port"; missing=1; fi; done
for want in "speech model loaded" "node v18" "anysync engine loaded"; do if grep -q "PROBE $want" said.txt; then echo "ok   $want"; else echo "FAIL $want"; missing=1; fi; done
exit $missing
