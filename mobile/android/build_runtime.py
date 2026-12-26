#!/usr/bin/env python3
"""
Gathers what the phone app runs: Studio itself, and Python, Node and FFmpeg with the other three apps' own code.

    python3 build_runtime.py --abi x86_64 --abi arm64-v8a [--piprompter ../../../piprompter] [--multicam ...] [--anysync ...]

Android lets an app run only programs that came inside it, and only from the folder it keeps libraries in. So every program
and every compiled part is packed as a library, lib<something>.so, in build/runtime/jniLibs/<abi>. All the rest (Python's own
modules, the apps, their pages) goes in build/runtime/assets/runtime.zip, which the app unpacks once for each version.

Everything fetched is written down in downloads.json with its checksum. --pin writes the checksums of what it fetched;
without it, a file that has changed stops the build.
"""

from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tarfile
import time
import urllib.request
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
STUDIO = HERE.parent.parent
OUT = HERE / "build" / "runtime"
CACHE = Path(os.environ.get("GORILLAGEAR_CACHE") or Path.home() / ".cache" / "gorillagear-mobile")
NDK = "28.2.13676358"
API = 29                # the oldest Android it runs on: 10
PAGE = "-Wl,-z,max-page-size=16384"         # newer phones' memory comes in 16 KB pages, and Google Play insists on it
ABIS = {"arm64-v8a": ("aarch64", "arm64", "aarch64"), "x86_64": ("x86_64", "amd64", "x86_64")}     # clang's, Go's and FFmpeg's name
PYTHON = "3.14"
# Tests, and what only a desktop has
NOT_WANTED = re.compile(r"(^|/)(tests?|idlelib|tkinter|turtledemo|ensurepip|lib2to3|pydoc_data|__pycache__|f2py)(/|$)")

log = lambda *a: print(*a, flush=True)      # noqa: E731


# ------------------------------------------------------------------ fetching
# From Android 15 the phone's video encoder calls the program back, and FFmpeg after 7.1 has a thread to answer it
# (compat/android/binder.c). This is the same. The emulator's own encoder did without it.
CALLED_BACK = [
    ("int main(int argc, char **argv)\n", """#include <dlfcn.h>

static void answer_android(void)
{
    void *binder = android_get_device_api_level() < 35 ? NULL : dlopen("libbinder_ndk.so", RTLD_NOW | RTLD_LOCAL);
    int (*most)(uint32_t) = binder ? dlsym(binder, "ABinderProcess_setThreadPoolMaxThreadCount") : NULL;
    void (*start)(void) = binder ? dlsym(binder, "ABinderProcess_startThreadPool") : NULL;

    if (most)
        most(1);
    if (start)
        start();
}

int main(int argc, char **argv)
"""),
    ("    init_dynload();\n", "    init_dynload();\n    answer_android();\n"),
]

# To write an .mp4's header, FFmpeg gives the encoder one empty picture and then flushes it. Android's own H.264 encoder takes
# nothing more after that, and the copy came out empty too. Here it gets a new encoder instead.
NEW_ENCODER = [
    ("static int mediacodec_generate_extradata(AVCodecContext *avctx);\n", "static int mediacodec_generate_extradata(AVCodecContext *avctx, FFAMediaFormat *format);\n"),
    ("static int mediacodec_generate_extradata(AVCodecContext *avctx)\n", "static int mediacodec_generate_extradata(AVCodecContext *avctx, FFAMediaFormat *format)\n"),
    ("    ret = mediacodec_generate_extradata(avctx);\n", "    ret = mediacodec_generate_extradata(avctx, format);\n"),
    ("""        s->eof_sent = 0;
        ff_AMediaCodec_flush(s->codec);
""", """        int again = 0;
        s->eof_sent = 0;
        ff_AMediaCodec_stop(s->codec);
        ff_AMediaCodec_delete(s->codec);
        s->codec = avctx->codec_id == AV_CODEC_ID_HEVC ? ff_AMediaCodec_createEncoderByType("video/hevc", s->use_ndk_codec)
                                                       : ff_AMediaCodec_createEncoderByType("video/avc", s->use_ndk_codec);
        if (!s->codec)
            again = AVERROR_EXTERNAL;
        else
            again = ff_AMediaCodec_configure(s->codec, format, s->window, NULL, ff_AMediaCodec_getConfigureFlagEncode(s->codec));
        if (!again)
            again = ff_AMediaCodec_start(s->codec);
        if (again && ret >= 0)
            ret = again;
"""),
]

def patch(file: Path, changes: list[tuple[str, str]]) -> None:
    text = file.read_text()
    for old, new in changes:
        if text.count(old) != 1:
            raise SystemExit(f"{file.name} has changed: look at its patch again")
        text = text.replace(old, new)
    file.write_text(text)


class Downloads:
    def __init__(self, pin: bool) -> None:
        self.file = HERE / "downloads.json"
        self.all = json.loads(self.file.read_text(encoding="utf-8"))
        self.pin = pin

    def get(self, name: str) -> Path:
        d = self.all[name]
        path = CACHE / d["url"].rsplit("/", 1)[1]
        if d.get("as"):
            path = CACHE / d["as"]
        if not path.exists():
            CACHE.mkdir(parents=True, exist_ok=True)
            log("fetching", d["url"])
            part = path.with_name(path.name + ".part")
            for wait in (10, 30, 60, 0):
                try:
                    with urllib.request.urlopen(d["url"], timeout=120) as r, open(part, "wb") as f:
                        shutil.copyfileobj(r, f)
                    break
                except OSError as e:        # a busy site says "too many requests" now and then
                    if not wait or getattr(e, "code", 500) not in (408, 429, *range(500, 600)):
                        raise
                    log(f"  {name}: {e}, trying again in {wait} s")
                    time.sleep(wait)
            part.replace(path)
        found = hashlib.sha256(path.read_bytes()).hexdigest()
        if self.pin:
            d["sha256"] = found
        elif d.get("sha256") != found:
            path.unlink()
            sys.exit(f"{name} is not the file it was: expected {d.get('sha256')}, got {found}")
        return path

    def get_all(self) -> None:
        with concurrent.futures.ThreadPoolExecutor(4) as pool:
            list(pool.map(self.get, self.all))
        if self.pin:
            self.file.write_text(json.dumps(self.all, indent=2) + "\n", encoding="utf-8")


def unpack(path: Path, to: Path, strip: int = 0) -> Path:
    """Unpacked once, beside the download. `strip`: folders to leave off the front."""
    done = to / ".unpacked"
    if done.exists() and done.read_text() == path.name:
        return to
    shutil.rmtree(to, ignore_errors=True)
    to.mkdir(parents=True)
    if path.suffix in (".zip", ".whl", ".aar"):
        with zipfile.ZipFile(path) as z:
            z.extractall(to)
    else:
        with tarfile.open(path) as t:
            for m in t.getmembers():
                parts = Path(m.name).parts[strip:]
                if parts:
                    m.name = str(Path(*parts))
                    t.extract(m, to, filter="data")
    done.write_text(path.name)
    return to


def run(*command, cwd: Path | None = None, env: dict[str, str] | None = None, quiet: Path | None = None) -> None:
    out = open(quiet, "ab") if quiet else None
    done = subprocess.run([str(c) for c in command], cwd=cwd, env={**os.environ, **(env or {})}, stdout=out, stderr=subprocess.STDOUT if out else None, check=False)
    if done.returncode:
        if quiet:
            log(quiet.read_text(errors="replace")[-3000:])
        sys.exit(f"{Path(str(command[0])).name} failed ({done.returncode})")


# ------------------------------------------------------------------ one kind of phone
class Phone:
    def __init__(self, abi: str, downloads: Downloads) -> None:
        self.abi, self.d = abi, downloads
        self.clang_name, self.go, self.ff = ABIS[abi]
        sdk = Path(os.environ.get("ANDROID_HOME") or os.environ.get("ANDROID_SDK_ROOT") or "/opt/android")
        self.ndk = sdk / "ndk" / NDK
        self.bin = next((self.ndk / "toolchains/llvm/prebuilt").iterdir()) / "bin"
        self.cc = self.bin / f"{self.clang_name}-linux-android{API}-clang"
        self.libs = OUT / "jniLibs" / abi
        self.work = CACHE / "work" / abi
        self.work.mkdir(parents=True, exist_ok=True)
        shutil.rmtree(self.libs, ignore_errors=True)
        self.libs.mkdir(parents=True)

    def build(self) -> None:
        self.python()
        self.node()
        self.vosk()
        self.pillow()
        self.ffmpeg()
        self.studio()
        run(self.bin / "llvm-strip", "--strip-unneeded", *(p for p in self.libs.iterdir()))
        self.check_pages()

    def python(self) -> None:
        got = unpack(self.d.get(f"python-{self.abi}"), self.work / "python")
        for lib in (got / "jniLibs" / self.abi).iterdir():
            if "chaquopy" not in lib.name:
                shutil.copy(lib, self.libs)
        for part in (got / "lib-dynload" / self.abi).iterdir():
            if not re.match(r"(_test|xx|_xx)", part.name):
                shutil.copy(part, self.libs / f"libpy.{part.name.split('.')[0]}.so")
        self.include = got / "include" / f"python{PYTHON}"
        run(self.cc, "-O2", "-fPIE", "-pie", f"-I{self.include}", HERE / "native/python.c", f"-L{self.libs}", f"-lpython{PYTHON}", PAGE, "-o", self.libs / "libpython_run.so")
        for name in ("numpy", "aiohttp", "multidict"):
            if f"{name}-{self.abi}" in self.d.all:
                self.compiled_parts(unpack(self.d.get(f"{name}-{self.abi}"), self.work / name))

    def compiled_parts(self, wheel: Path) -> None:
        """A module's compiled parts, under names find_parts.py knows them by, and the libraries they came with."""
        for so in wheel.rglob("*.so"):
            where = so.relative_to(wheel)
            if where.parts[0].endswith(".libs"):
                shutil.copy(so, self.libs)
            elif not re.search(r"_tests?\.|_simd\.", so.name):
                shutil.copy(so, self.libs / f"libpy.{'.'.join([*where.parts[:-1], so.name.split('.')[0]])}.so")

    def node(self) -> None:
        got = unpack(self.d.get("node"), self.work.parent / "node", 1)
        shutil.copy(got / "android/libnode/bin" / self.abi / "libnode.so", self.libs)
        shutil.copy(self.bin.parent / f"sysroot/usr/lib/{self.clang_name}-linux-android/libc++_shared.so", self.libs)
        run(f"{self.cc}++", "-O2", "-fPIE", "-pie", "-nostdlib++", HERE / "native/node.cpp", f"-L{self.libs}", "-lnode", "-Wl,--allow-shlib-undefined", PAGE,
            "-o", self.libs / "libnode_run.so")

    def vosk(self) -> None:
        shutil.copy(unpack(self.d.get("vosk"), self.work.parent / "vosk") / "jni" / self.abi / "libvosk.so", self.libs)

    def pillow(self) -> None:
        """Pillow has nothing ready-made for Android: the part the suite uses, with JPEG and PNG."""
        out = self.work / "libpy.PIL._imaging.so"
        src = unpack(self.d.get("pillow"), self.work.parent / "pillow", 1)
        if not out.exists() or out.stat().st_mtime < Path(__file__).stat().st_mtime:
            jpeg = unpack(self.d.get("jpeg"), self.work.parent / "jpeg", 1)
            made = self.work / "jpeg"
            run("cmake", "-G", "Ninja", "-S", jpeg, "-B", made, f"-DCMAKE_TOOLCHAIN_FILE={self.ndk}/build/cmake/android.toolchain.cmake", f"-DANDROID_ABI={self.abi}",
                f"-DANDROID_PLATFORM=android-{API}", "-DCMAKE_BUILD_TYPE=Release", "-DENABLE_SHARED=OFF", "-DWITH_TURBOJPEG=OFF", "-DCMAKE_POSITION_INDEPENDENT_CODE=ON", quiet=self.work / "jpeg.log")
            run("ninja", "-C", made, "jpeg-static", quiet=self.work / "jpeg.log")
            files = [src / "src/_imaging.c", *(src / f"src/{n}.c" for n in ("decode", "encode", "map", "display", "outline", "path")), *sorted((src / "src/libImaging").glob("*.c"))]
            version = re.search(r'__version__ = "([^"]+)"', (src / "src/PIL/_version.py").read_text())[1]
            run(self.cc, "-O2", "-fPIC", "-shared", "-w", "-DHAVE_LIBJPEG", "-DHAVE_LIBZ", f'-DPILLOW_VERSION="{version}"', f"-I{self.include}", f"-I{made}", f"-I{jpeg}/src", f"-I{jpeg}",
                *files, made / "libjpeg.a", "-lz", "-lm", f"-L{self.libs}", f"-lpython{PYTHON}", PAGE, "-Wl,--no-undefined", "-o", out)
        shutil.copy(out, self.libs)

    def ffmpeg(self) -> None:
        """FFmpeg under the LGPL: no x264 or x265 in it. It uses the phone's own video encoder instead."""
        made = self.work / "ffmpeg"
        src = self.work / "ffmpeg-src"
        tools = {f"--{k}": self.bin / f"llvm-{k}" for k in ("ar", "nm", "ranlib", "strip")}
        # lavfi is FFmpeg's own test pictures: AnySync tries an encoder with them
        choices = [f"--prefix={made}", "--target-os=android", f"--arch={self.ff}", "--enable-cross-compile", f"--cc={self.cc}", f"--cxx={self.cc}++",
                   *(f"{k}={v}" for k, v in tools.items()), "--enable-shared", "--disable-static", "--disable-doc", "--disable-ffplay", "--disable-debug", "--enable-jni",
                   "--enable-mediacodec", "--disable-vulkan", "--disable-indevs", "--enable-indev=lavfi", "--disable-outdevs", f"--extra-ldflags={PAGE}"]
        done, asked = made / ".done", " ".join([self.d.all["ffmpeg"]["sha256"], *choices, hashlib.sha256(repr([CALLED_BACK, NEW_ENCODER]).encode()).hexdigest()])
        if not done.exists() or done.read_text() != asked:
            shutil.rmtree(made, ignore_errors=True)
            shutil.rmtree(src, ignore_errors=True)
            unpack(self.d.get("ffmpeg"), src, 1)
            patch(src / "fftools/ffmpeg.c", CALLED_BACK)
            patch(src / "libavcodec/mediacodecenc.c", NEW_ENCODER)
            run(src / "configure", *choices, cwd=src, quiet=self.work / "ffmpeg.log")
            run("make", f"-j{os.cpu_count()}", "install", cwd=src, quiet=self.work / "ffmpeg.log")
            done.write_text(asked)
        for lib in (made / "lib").glob("*.so"):
            shutil.copy(lib, self.libs)
        for tool in ("ffmpeg", "ffprobe"):
            shutil.copy(made / "bin" / tool, self.libs / f"lib{tool}_run.so")

    def studio(self) -> None:
        run("go", "build", "-trimpath", "-ldflags", f"-s -w -extldflags {PAGE}", "-o", self.libs / "libstudio_run.so", ".", cwd=STUDIO,
            env={"CGO_ENABLED": "1", "GOOS": "android", "GOARCH": self.go, "CC": str(self.cc)})

    def check_pages(self) -> None:
        """Google Play takes no 64-bit library made for 4 KB pages alone. Said, not refused: phones with 4 KB pages run them."""
        for lib in sorted(self.libs.iterdir()):
            said = subprocess.run([self.bin / "llvm-readelf", "-lW", lib], capture_output=True, text=True, check=True).stdout
            if any(int(line.split()[-1], 16) < 0x4000 for line in said.splitlines() if line.split()[:1] == ["LOAD"]):
                log(f"  {self.abi}: {lib.name} is for 4 KB pages only")


# ------------------------------------------------------------------ what is the same on every phone
def copy(src: Path, to: Path) -> None:
    for f in sorted(src.rglob("*")):
        where = f.relative_to(src).as_posix()
        if f.is_file() and not NOT_WANTED.search(where) and f.suffix not in (".so", ".pyi", ".c", ".h", ".pyx", ".pxd", ".a", ".pyc"):
            (to / where).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(f, to / where)


def shared(d: Downloads, apps: dict[str, Path], abi: str) -> None:
    stage = OUT / "stage"
    shutil.rmtree(stage, ignore_errors=True)
    lib = stage / f"python/lib/python{PYTHON}"
    site = lib / "site-packages"
    copy(unpack(d.get("python-stdlib"), CACHE / "work/stdlib"), lib)
    for name, entry in d.all.items():
        if entry.get("pure") is None:
            continue
        got = unpack(d.get(name), CACHE / "work/pure" / name, 0 if entry["url"].endswith(".whl") else 1) / entry["pure"]
        if entry.get("only"):
            for only in entry["only"]:
                copy(got / only, site / only) if (got / only).is_dir() else shutil.copy(got / only, site)
        else:
            copy(got, site)
    for name in ("numpy", "aiohttp"):         # their Python is the same on every phone
        copy(unpack(d.get(f"{name}-{abi}"), CACHE / "work" / abi / name), site)
    config = next((CACHE / "work/stdlib").glob("_sysconfigdata_*"), None)
    log("  sysconfig:", config.name if config else "none")
    for f in ("sounddevice.py", "vosk.py", "find_parts.py", "sitecustomize.py", "phone.py", "door.py"):
        shutil.copy(HERE / "runtime" / f, site)

    shutil.copy(HERE / "runtime/door.js", stage / "door.js")
    copy(apps["piprompter"] / "src/autocue", stage / "piprompter/autocue")
    shutil.copy(apps["piprompter"] / "packaging/start.py", stage / "piprompter/start.py")
    copy(apps["multicam"] / "multicam", stage / "multicam/multicam")
    for part in ("src", "package.json", "suite-app.json", "LICENSE"):
        src = apps["anysync"] / part
        copy(src, stage / "anysync" / part) if src.is_dir() else (stage / "anysync" / part).parent.mkdir(parents=True, exist_ok=True) or shutil.copy(src, stage / "anysync" / part)
    model = unpack(d.get("speech-model"), CACHE / "work/speech-model")
    for folder in model.iterdir():
        if folder.is_dir():
            shutil.copytree(folder, stage / "models" / folder.name)

    assets = OUT / "assets"
    shutil.rmtree(assets, ignore_errors=True)
    assets.mkdir(parents=True)
    whole = hashlib.sha256()
    with zipfile.ZipFile(assets / "runtime.zip", "w", zipfile.ZIP_DEFLATED, compresslevel=6) as z:
        for f in sorted(stage.rglob("*")):
            if f.is_file():
                data, name = f.read_bytes(), f.relative_to(stage).as_posix()
                whole.update(name.encode() + b"\0" + hashlib.sha256(data).digest())
                z.writestr(zipfile.ZipInfo(name), data, zipfile.ZIP_DEFLATED)
    (assets / "runtime.version").write_text(whole.hexdigest()[:16])
    log(f"  runtime.zip: {(assets / 'runtime.zip').stat().st_size / 1e6:.0f} MB")


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--abi", action="append", choices=list(ABIS))
    p.add_argument("--pin", action="store_true")
    p.add_argument("--only-shared", action="store_true", help="the apps' own code changed, and nothing compiled")
    for app in ("piprompter", "multicam", "anysync"):
        p.add_argument(f"--{app}", type=Path, default=STUDIO.parent / app)
    a = p.parse_args()
    abis = a.abi or list(ABIS)
    d = Downloads(a.pin)
    d.get_all()
    for abi in abis:
        if not a.only_shared:
            log(abi)
            Phone(abi, d).build()
        elif not (CACHE / "work" / abi / "numpy").is_dir():
            sys.exit("--only-shared comes after a whole build")
    shared(d, {k: getattr(a, k).resolve() for k in ("piprompter", "multicam", "anysync")}, abis[0])


if __name__ == "__main__":
    main()
