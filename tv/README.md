# Studio on a TV

Shows the script, the cameras or both on a TV over Wi-Fi, with nothing plugged in. The Pi or computer still does the
work: the TV is only a screen.

It is for Android TVs, Google TV and Fire TVs with Fire OS 7 or 8. Newer Fire TV sticks run Vega OS, which can't run it.

**Status: 0.1.0, an early version.** Tried on a virtual Android 9 TV only, not yet on a real one. The virtual one's
browser engine is too old for the cameras' page, and the automatic search couldn't be tried there.

## Use it

1. Put the APK on the TV (Android 9 or newer) and open **Studio**.
2. If it finds one PiPrompter it opens it. If it finds more, pick yours. If it finds none, type the address.
3. Press **Ask to come in**, then **Allow** on your phone or on the prompter. That is needed once.
4. Pick Script, Cameras, or Script and cameras.

- **Back** or **OK** on the script opens a bar: what to show, the text's size, and mirror. **Back** again leaves the app.
- The menu button, where the remote has one, looks for another PiPrompter.
- It needs a PiPrompter with the `/tv` page. An older one is told apart, and the app says so.

## Build it

Needs JDK 17 or newer and the Android SDK (set `sdk.dir` in `local.properties`).

```bash
./gradlew :app:assembleRelease      # app/build/outputs/apk/release/app-release.apk
./gradlew :app:testDebugUnitTest    # no TV needed
```

It is signed with `keys/tv.keystore` if that is there (never in git), else with your own debug key. Android only updates
an installed app from a build with the same key.

## How it fits together

- The page is PiPrompter's `/tv` (`src/autocue/static/tv.html` and `tv.js` in that repo), so what is new there needs no new app.
- `Address.kt`: what counts as an address. Plain http is only for home and Tailscale ones. `Finder.kt`: looks for a
  PiPrompter on the network. `MainActivity.kt`: the start screen, the page and the TV's remote.
- The user agent ends in `GorillagearTV/<version>`. The page answers Back with `window.tvBack()`: true when it used it.
- `res/values/gg_theme.xml` is copied whole from gorilla-gear-theme: change it there. Screens use its colour names. The
  font is Inter (SIL Open Font License 1.1, see `../NOTICE.md`).
