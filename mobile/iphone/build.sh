#!/bin/bash
# Builds Studio for the iPhone simulator. For a real iPhone the same parts need its own kinds of each library, and Apple's signing.
#   build.sh <runtime.zip from ../android/build_runtime.py> <an empty work folder>     on an Apple-chip Mac with Xcode, Go and Python 3
# Leaves Studio.app in the work folder, signed with nobody's key.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) studio=$(cd "$here/../.." && pwd) runtime=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mkdir -p "$2" && cd "$2"
work=$PWD
SDK=$(xcrun --sdk iphonesimulator --show-sdk-path)
TARGET="-target arm64-apple-ios17.0-simulator -isysroot $SDK"

echo "== parts"
curl -fsSL --retry 3 -o python.tgz https://www.python.org/ftp/python/3.15.3/python-3.15.3-iOS-XCframework.tar.gz &
curl -fsSL --retry 3 -o node.tgz https://registry.npmjs.org/nodejs-mobile-react-native/-/nodejs-mobile-react-native-18.20.4.tgz &
curl -fsSL --retry 3 -o vosk.tgz https://registry.npmjs.org/react-native-vosk/-/react-native-vosk-2.1.6.tgz &
for job in $(jobs -p); do wait "$job"; done
for p in python node vosk; do mkdir $p; tar xzf $p.tgz -C $p; done
python3 -m pip download -q --no-deps --only-binary :all: --python-version 3.15 --implementation cp --abi cp315 --platform ios_17_0_arm64_iphonesimulator --platform ios_13_0_arm64_iphonesimulator \
  -d wheels numpy==2.6.0rc1 aiohttp==3.14.5 multidict==7.3.0 pillow==13.0.0

"$here/video/build.sh" "$work/video"

echo "== studio"
echo "{\"Replace\": {\"$studio/on_iphone.go\": \"$here/_studio.go\"}}" > overlay.json
(cd "$studio" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 CC="$(xcrun --sdk iphonesimulator -f clang)" CGO_CFLAGS="$TARGET" CGO_LDFLAGS="$TARGET" \
  go build -overlay "$work/overlay.json" -buildmode=c-archive -o "$work/libstudio.a" .)

echo "== app"
PY=$(dirname "$(find "$work/python" -type d -path '*simulator*' -name Python.framework | head -1)")
ND=$work/node/package/ios/NodeMobile.xcframework/ios-arm64_x86_64-simulator
VO=$work/vosk/package/ios/libvosk.xcframework/ios-arm64_x86_64-simulator
app=$work/Studio.app
mkdir -p "$app/Frameworks" "$app/code" "$app/python/lib" runtime
# shellcheck disable=SC2086
xcrun clang $TARGET -fobjc-arc -F "$PY" -F "$ND" -c "$here/app/Engines.m" -o Engines.o
xcrun --sdk iphonesimulator swiftc -swift-version 5 -O -target arm64-apple-ios17.0-simulator -sdk "$SDK" -import-objc-header "$here/app/Engines.h" "$here"/app/*.swift \
  Engines.o libstudio.a "$VO/libvosk.a" -F "$PY" -F "$ND" -framework Python -framework NodeMobile -framework UIKit -framework WebKit -framework AVFoundation -framework Accelerate \
  -framework Security -lresolv -lc++ -Xlinker -export_dynamic -Xlinker -rpath -Xlinker @executable_path/Frameworks -o "$app/Studio"
cp "$here/Info.plist" "$app/"
cp -R "$PY/Python.framework" "$ND/NodeMobile.framework" "$app/Frameworks/"
framework() {      # framework <name> <library>: how an iPhone app carries a library
  mkdir -p "$app/Frameworks/$1.framework"
  cp "$2" "$app/Frameworks/$1.framework/$1"
  install_name_tool -id "@rpath/$1.framework/$1" "$app/Frameworks/$1.framework/$1"
  sed -E -e "s/>Studio</>$1</g" -e "s/studio\.test/studio.test.$(echo "$1" | tr '[:upper:]' '[:lower:]')/" -e 's/APPL/FMWK/' -e '/UI|NS|LS/d' "$here/Info.plist" > "$app/Frameworks/$1.framework/Info.plist"
}
# shellcheck disable=SC2086
xcrun clang $TARGET -O2 -dynamiclib -fvisibility=hidden -Wall -I "$work/node/package/ios/libnode/include/node" -F "$ND" -framework NodeMobile "$here/video/runner.c" -o runner.dylib
framework StudioVideo runner.dylib
for copy in 0 1 2 3; do framework Video$copy "$work/video/video.dylib"; done       # as many as COPIES in video/runner.c
unzip -q "$runtime" -d runtime
for part in piprompter multicam anysync models door.js; do cp -R "runtime/$part" "$app/code/"; done
cp "$here"/engines/* "$app/code/"
# Python's own modules: those every kind shares, then this kind's compiled ones
for lib in "$(dirname "$PY")/lib" "$PY/lib" "$PY/lib-arm64"; do [ ! -d "$lib" ] || cp -R "$lib/" "$app/python/lib/"; done
site=$app/python/lib/python3.15/site-packages
mkdir -p "$site"
for part in runtime/python/lib/python3.14/site-packages/*; do
  case $(basename "$part") in numpy|aiohttp|multidict|PIL|sitecustomize.py|find_parts.py|phone.py) ;; *) cp -R "$part" "$site/" ;; esac
done
for w in wheels/*.whl; do unzip -qo "$w" -d "$site"; done
codesign --force -s - "$app"/Frameworks/*.framework "$app"      # "-" is nobody: the simulator only wants it sealed
du -sh "$app"
