#!/bin/bash
# Builds FFmpeg and ffprobe into one library for the iPhone simulator, or with "real" for an iPhone. On a Mac: build.sh <a folder of its own> [real]
# Under the LGPL: no x264 or x265 in it. It uses the iPhone's own video encoder instead. Not built again if nothing changed.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) list=$here/../../android/downloads.json
mkdir -p "$1" && cd "$1"
if [ "${2:-}" = real ]; then sdk=iphoneos triple=arm64-apple-ios17.0; else sdk=iphonesimulator triple=arm64-apple-ios17.0-simulator; fi
SDK=$(xcrun --sdk $sdk --show-sdk-path)
CC=$(xcrun --sdk $sdk -f clang)
TARGET="-target $triple -isysroot $SDK"
now=$(cat "$here/build.sh" "$here"/inside.* "$list" | shasum -a 256) now="$now $SDK"
if [ -f video.dylib ] && [ "$(cat made.txt)" = "$now" ]; then exit; fi

echo "== ffmpeg"
rm -rf src made o && mkdir -p src o
read -r url sum < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1]))["ffmpeg"]; print(d["url"], d["sha256"])' "$list")
curl -fsSL --retry 3 -o ffmpeg.tgz "$url"
echo "$sum  ffmpeg.tgz" | shasum -a 256 -c - > /dev/null
tar xzf ffmpeg.tgz -C src --strip-components 1
quietly() { "$@" >> build.log 2>&1 || { tail -40 build.log; exit 1; }; }
cd src
: > ../build.log
quietly ./configure --prefix="$PWD/../made" --enable-cross-compile --target-os=darwin --arch=arm64 --cc="$CC" --extra-cflags="$TARGET" --extra-ldflags="$TARGET" \
  --disable-programs --disable-doc --disable-debug --enable-pic --enable-small --disable-autodetect --enable-videotoolbox --enable-zlib \
  --disable-indevs --enable-indev=lavfi --disable-outdevs
quietly make -j"$(sysctl -n hw.ncpu)" install
cd ..

# Its command-line files again, with inside.h read first, and ffprobe's names out of ffmpeg's way
# shellcheck disable=SC2086
compile() { "$CC" $TARGET -std=gnu17 -Os -fPIC -fvisibility=hidden -w -Isrc -Isrc/compat/stdbit -Isrc/fftools -I"$here" "$@"; }
for f in cmdutils opt_common ffmpeg_dec ffmpeg_demux ffmpeg_enc ffmpeg_filter ffmpeg_hw ffmpeg_mux ffmpeg_mux_init ffmpeg_opt ffmpeg_sched objpool sync_queue thread_queue; do
  compile -include "$here/inside.h" -c src/fftools/$f.c -o o/$f.o
done
compile -include "$here/inside.h" -Dmain=ffprobe_main -Dprogram_name=ffprobe_name -Dprogram_birth_year=ffprobe_year -Dshow_help_default=ffprobe_help -c src/fftools/ffprobe.c -o o/ffprobe.o
compile -c "$here/inside.c" -o o/inside.o
# shellcheck disable=SC2086
"$CC" $TARGET -dynamiclib -o video.dylib o/*.o -Wl,-dead_strip -Wl,-x -Wl,-exported_symbol,_inside_run -Wl,-exported_symbol,_inside_tell -Wl,-exported_symbol,_inside_used \
  -Lmade/lib -lavdevice -lavfilter -lavformat -lavcodec -lswresample -lswscale -lavutil -lz \
  -framework VideoToolbox -framework CoreMedia -framework CoreVideo -framework CoreFoundation -framework QuartzCore -framework CoreServices
rm -rf src ffmpeg.tgz
echo "$now" > made.txt
ls -l video.dylib
