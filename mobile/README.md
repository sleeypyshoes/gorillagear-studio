# Studio on a phone

`android/` is one app that holds the whole suite. Studio, PiPrompter, Multicam and AnySync run on the phone itself, as they do on a Raspberry Pi, and the app shows their pages.

**Being built. Nothing is released yet.**

## How it works

Android lets an app start only programs that came inside it, and only from the folder it keeps libraries in. So `build_runtime.py` packs every program (Studio, Python, Node and FFmpeg) as `lib<name>_run.so`, and Python's compiled parts as `libpy.<module>.so`. The apps' own code is packed unchanged in `runtime.zip`.

- `Runtime.kt` unpacks that once for each version and starts the programs.
- `StudioService.kt` keeps them running with the screen off, behind a notification.
- `SoundDoor.kt` passes the microphone and the speaker to PiPrompter, because Android gives them only to the app itself. `runtime/sounddevice.py` is the other end.

The apps trust whatever runs on their own machine. On a phone that would be every other app, so the app makes a key each time it opens, and gives it only to its own programs and pages. Without it, nothing on the phone gets more than the ping: see `internal/suite/door.go`, `runtime/door.py` and `runtime/door.js`. Other devices come in as they do on a Pi.

The first screen asks whether to run Studio on the phone, join one that is already running, or use the phone as a camera. Joining reuses the TV app's search (`tv/`). `camera/` and `link/` are the Multicam Phone app's camera, on port 8090. In Multicam it is added as a relay box.

FFmpeg is built under the LGPL, without x264 or x265. It uses the phone's own video encoder.

## Building it

Needs the Android SDK with NDK 28.2, Go, Java 21, CMake, Ninja and NASM, and PiPrompter, Multicam and AnySync cloned beside this repository.

    cd mobile/android
    python3 build_runtime.py
    ./gradlew assembleDebug
    python3 try_it.py app/build/outputs/apk/debug/app-debug.apk

`try_it.py` puts it on a connected phone or an emulator and checks it. The "Phone app" workflow does the same on GitHub.

## iPhone

`iphone/` is only a test so far, not an app. An iPhone app can't start other programs, so everything has to run inside one. `try_it.sh` builds a bare test app for the iPhone simulator with Studio, Python, Node and the speech engine in it, and checks that each starts.
