# Studio on a phone

`android/` is one app that holds the whole suite. Studio, PiPrompter, Multicam and AnySync run on the phone itself, as they do on a Raspberry Pi, and the app shows their pages.

**Being built. Nothing is released yet.**

## How it works

Android lets an app start only programs that came inside it, and only from the folder it keeps libraries in. So `build_runtime.py` packs every program (Studio, Python, Node and FFmpeg) as `lib<name>_run.so`, and Python's compiled parts as `libpy.<module>.so`. The apps' own code is packed unchanged in `runtime.zip`.

- `Runtime.kt` unpacks that once for each version and starts the programs.
- `StudioService.kt` keeps them running with the screen off, behind a notification.
- `SoundDoor.kt` passes the microphone and the speaker to PiPrompter, because Android gives them only to the app itself. `runtime/sounddevice.py` is the other end.

The apps trust whatever runs on their own machine. On a phone that would be every other app, so the app makes a key each time it opens, and gives it only to its own programs and pages. Without it, nothing on the phone gets more than the ping: see `internal/suite/door.go`, `runtime/door.py` and `runtime/door.js`. Other devices come in as they do on a Pi.

The first screen asks whether to run Studio on the phone, join one that is already running, or use the phone as a camera. Joining reuses the TV app's search (`tv/`), and the machines joined before are kept there by name, so one is found again when its address changes. `camera/` and `link/` are the Multicam Phone app's camera, on port 8090. In Multicam it is added as a relay box. On Android the phone's own Multicam has the phone's camera too, through the same code without its screen (`OwnCamera.kt`). On an iPhone or iPad the camera of the device itself is `iphone/app/OwnCamera.swift` and `iphone/engines/own_camera.py`: it answers on port 8090 too. Both answer this device alone, and are open only while Multicam has them turned on (`docs/own-camera.md` in Multicam). What they record is laid out as a camera's card, in `Documents/Camera` or `Videos/Camera`, and PiPrompter files it with its session.

The pages know the app by `GorillaGearSwitch/1 (iPad)` in the user agent (`iPhone`, `phone`, `tablet`). `gorillagear://here` shows the device's own Studio and `gorillagear://studios` the list. An ordinary link to another machine on the home network or Tailscale is asked its `/api/ping`: where a Studio answers the app goes over to it, page and one-use code included, and any other address opens in the browser. Another machine's pages can't open the Studio on this device.

Each side of the device's camera has its lenses (`lens` and `lens_zoom` in Multicam's `docs/own-camera.md`): on an iPhone or iPad from the cameras iOS lists, on Android worked out in `link/Lenses.kt`.

FFmpeg is built under the LGPL, without x264 or x265. It uses the phone's own video encoder.

## Building it

Needs the Android SDK with NDK 28.2, Go, Java 21, CMake, Ninja and NASM, and PiPrompter, Multicam and AnySync cloned beside this repository.

    cd mobile/android
    python3 build_runtime.py
    ./gradlew assembleDebug
    python3 try_it.py app/build/outputs/apk/debug/app-debug.apk

`try_it.py` puts it on a connected phone or an emulator and checks it. The "Phone app" workflow does the same on GitHub.

## iPhone

An iPhone app can't start other programs, so in `iphone/` everything is part of one: Studio (Go) and Node are libraries, and PiPrompter and Multicam are two threads in one Python (`engines/all_in_one.py`). They start once and stop with the app. `app/` is the app itself, in Swift.

- `build.sh` builds it for the iPhone simulator, or with `real` for an iPhone (unsigned). On a Mac. `try_it.sh` also starts it there and checks it.
- FFmpeg can't be a program there either, so `video/` makes ffmpeg and ffprobe a library, and `engines/video.js` and `video.py` stand in for starting them. AnySync and PiPrompter don't notice. Each run gets a freshly loaded copy to itself, up to four at once.
- **Not there yet:** PiPrompter handing a finished shoot to AnySync, and AnySync's practice window, as both start a second AnySync. Carrying on after iOS has paused the app in the background.
- `testflight.py` signs it and sends it to TestFlight, for the account's owner only. Run the "Phone app" workflow on `main` with "testflight" ticked. It needs a team key to App Store Connect with the Admin role, in the secrets `APPLE_KEY` (the text of the .p8 file), `APPLE_KEY_ID` and `APPLE_ISSUER_ID`.
- Shoots, and what PiPrompter records, are in the app's folder in the Files app.
- There is one window, on Android too. What the hub opens in a window on a computer it gives the page as an address instead (`Opened` in `internal/hub/api.go`): the script and the interview's call screen take the page's place and lead back, and a folder is a `shareddocuments:` address, which `App.swift` hands to the Files app. Android can't show another app Studio's folders, so the buttons aren't there.
