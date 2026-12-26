## What's new in 0.9.0

**Studio is one app now**
- **Prompter, Cameras, Lights and Sync open inside Studio's window**, in a menu down the side, or along the bottom on a phone. No more separate icons and windows.
- **One install.** Run it over what you have: PiPrompter, Multicam and AnySync become part of Studio, and their own icons go. Your scripts, recordings, lights, PIN and settings stay.
- **One Update button**, on Home when there's a new version, and in Settings. It updates every part together. It won't start while something is recording, running a script, copying or uploading.
- **A way back:** from the next version on, Settings can also go back to the version before, if something isn't right. It can't go back to 0.8.0.
- **The script on its own screen:** in Prompter, press **Script full screen**, or pick the other screen if you have two. The remote takes its place in Studio.
- Each part is still a program of its own underneath, so if one stops, the others carry on, and Studio starts it again.

**Good to know**
- The first time, close PiPrompter, Multicam and AnySync before you install. After that Studio does it for you.
- If you pinned one of them to the taskbar or the Dock, unpin it yourself.
- Sync opens on the computer itself for now, not from a phone or tablet.
- A Raspberry Pi keeps its separate parts for now. They still show inside Studio, once each one there is updated.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.9.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.9.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.9.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS): **GORILLAGEAR-Studio-0.9.0-pi.tar.gz** has Studio alone. Each part's own page says how to put it on a Pi. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.9.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.9.0-pi/install.sh`. It starts with the Pi, and it says which address to open. The same updates it, and `install.sh remove` takes it off.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, not on a Pi. It has not been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
