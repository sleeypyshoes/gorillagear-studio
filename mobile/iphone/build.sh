#!/bin/bash
# Builds Studio for the iPhone simulator, or with "real" for an iPhone.
#   build.sh <runtime.zip from ../android/build_runtime.py> <an empty work folder> [real]     on a Mac with Xcode, Go and Python 3 (an Apple-chip one to run it in the simulator)
# Leaves Studio.app in the work folder, signed with nobody's key. An iPhone only takes it once it is signed with one of Apple's.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) studio=$(cd "$here/../.." && pwd) runtime=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mkdir -p "$2" && cd "$2"
work=$PWD
if [ "${3:-}" = real ]; then sdk=iphoneos triple=arm64-apple-ios17.0 slice=ios-arm64 id=uk.gorillagear.studio
else sdk=iphonesimulator triple=arm64-apple-ios17.0-simulator slice=ios-arm64_x86_64-simulator id=uk.gorillagear.studio.test; fi
SDK=$(xcrun --sdk $sdk --show-sdk-path)
TARGET="-target $triple -isysroot $SDK"

echo "== parts"
curl -fsSL --retry 3 -o python.tgz https://www.python.org/ftp/python/3.15.3/python-3.15.3-iOS-XCframework.tar.gz &
curl -fsSL --retry 3 -o node.tgz https://registry.npmjs.org/nodejs-mobile-react-native/-/nodejs-mobile-react-native-18.20.4.tgz &
curl -fsSL --retry 3 -o vosk.tgz https://registry.npmjs.org/react-native-vosk/-/react-native-vosk-2.1.6.tgz &
for job in $(jobs -p); do wait "$job"; done
for p in python node vosk; do mkdir $p; tar xzf $p.tgz -C $p; done
python3 -m pip download -q --no-deps --only-binary :all: --python-version 3.15 --implementation cp --abi cp315 --platform ios_17_0_arm64_$sdk --platform ios_13_0_arm64_$sdk \
  -d wheels numpy==2.6.0rc1 aiohttp==3.14.5 multidict==7.3.0 pillow==13.0.0

"$here/video/build.sh" "$work/video" "${3:-}"

echo "== studio"
echo "{\"Replace\": {\"$studio/on_iphone.go\": \"$here/_studio.go\"}}" > overlay.json
(cd "$studio" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 CC="$(xcrun --sdk $sdk -f clang)" CGO_CFLAGS="$TARGET" CGO_LDFLAGS="$TARGET" \
  go build -overlay "$work/overlay.json" -buildmode=c-archive -o "$work/libstudio.a" .)

echo "== app"
PY=$(dirname "$(find "$work/python" -type d -path "*/$slice/*" -name Python.framework | head -1)")
ND=$work/node/package/ios/NodeMobile.xcframework/$slice
VO=$work/vosk/package/ios/libvosk.xcframework/$slice
[ -d "$VO" ] || VO=${VO}_armv7_armv7s       # Vosk's for a real iPhone also has the old ones in it
app=$work/Studio.app
mkdir -p "$app/Frameworks" "$app/code" "$app/python/lib" runtime
# shellcheck disable=SC2086
xcrun clang $TARGET -fobjc-arc -F "$PY" -F "$ND" -c "$here/app/Engines.m" -o Engines.o
xcrun --sdk $sdk swiftc -swift-version 5 -O -target $triple -sdk "$SDK" -import-objc-header "$here/app/Engines.h" "$here"/app/*.swift \
  Engines.o libstudio.a "$VO/libvosk.a" -F "$PY" -F "$ND" -framework Python -framework NodeMobile -framework UIKit -framework WebKit -framework AVFoundation -framework Accelerate \
  -framework Security -lresolv -lc++ -Xlinker -export_dynamic -Xlinker -rpath -Xlinker @executable_path/Frameworks -o "$app/Studio"
xcrun actool "$here/icon/Assets.xcassets" --compile "$app" --platform $sdk --minimum-deployment-target 17.0 --app-icon AppIcon \
  --target-device iphone --target-device ipad --output-partial-info-plist icon.plist > actool.log || { cat actool.log; exit 1; }
python3 "$here/pack.py" plist "$app" $sdk $id icon.plist
cp "$here/PrivacyInfo.xcprivacy" "$app/"
cp -R "$PY/Python.framework" "$ND/NodeMobile.framework" "$app/Frameworks/"
# shellcheck disable=SC2086
xcrun clang $TARGET -O2 -dynamiclib -fvisibility=hidden -Wall -I "$work/node/package/ios/libnode/include/node" -F "$ND" -framework NodeMobile "$here/video/runner.c" -o runner.dylib
python3 "$here/pack.py" framework "$app" StudioVideo runner.dylib
for copy in 0 1 2 3; do cp "$work/video/video.dylib" copy.dylib; python3 "$here/pack.py" framework "$app" Video$copy copy.dylib; done       # as many as COPIES in video/runner.c
unzip -q "$runtime" -d runtime
node=$app/Frameworks/NodeMobile.framework/NodeMobile
if [ "$(lipo -archs "$node")" != arm64 ]; then lipo "$node" -thin arm64 -output node.thin && mv node.thin "$node"; fi       # the other half is for Intel Macs
for part in piprompter multicam anysync models door.js; do cp -R "runtime/$part" "$app/code/"; done
cp "$here"/engines/* "$app/code/" && rm "$app"/code/test_*
# Python's own modules: those every kind shares, then this kind's compiled ones
for lib in "$(dirname "$PY")/lib" "$PY/lib" "$PY/lib-arm64"; do [ ! -d "$lib" ] || cp -R "$lib/" "$app/python/lib/"; done
site=$app/python/lib/python3.15/site-packages
mkdir -p "$site"
for part in runtime/python/lib/python3.14/site-packages/*; do
  case $(basename "$part") in numpy|aiohttp|multidict|PIL|sitecustomize.py|find_parts.py|phone.py) ;; *) cp -R "$part" "$site/" ;; esac
done
for w in wheels/*.whl; do unzip -qo "$w" -d "$site"; done
(cd "$app/python/lib/python3.15" && rm -rf test idlelib ensurepip turtledemo tkinter pydoc_data config-*)
find "$app/python" -depth -type d \( -name __pycache__ -o -path '*/site-packages/*/tests' \) -exec rm -rf {} +
find "$app/python" -name '*.a' -delete       # for building on numpy, not for running it
find "$app/python" -path '*/lib-dynload/*' \( -name '_test*.so' -o -name 'xx*.so' -o -name '_xxtest*.so' \) -delete       # Python's tests of itself
python3 "$here/pack.py" python "$app"
rm -f "$app"/python/lib/libpython*      # a link to Python.framework, from where that no longer is
links=$(find "$app" -type l)
[ -z "$links" ] || { echo "links, which Apple may turn down: $links"; exit 1; }
# Apple takes programs and libraries nowhere else in an app
stray=$(find "$app" -type f ! -path "$app/Studio" ! -path "$app/Frameworks/*" -exec sh -c 'for f; do case $(file -b "$f") in *Mach-O*|*"ar archive"*) echo "$f" ;; esac; done' _ {} +)
[ -z "$stray" ] || { echo "in the wrong place: $stray"; exit 1; }
codesign --force -s - "$app"/Frameworks/*.framework "$app"      # "-" is nobody: the simulator only wants it sealed
wrong=$(find "$app" -type f \( -path "$app/Studio" -o -path "$app/Frameworks/*" \) -exec sh -c 'file "$1" | grep -q Mach-O && ! lipo -archs "$1" | grep -qw arm64 && echo "$1"' _ {} \;)
[ -z "$wrong" ] || { echo "not for an iPhone: $wrong"; exit 1; }
du -sh "$app"/* "$app"/Frameworks/* | sort -h | tail -12
du -sh "$app"
