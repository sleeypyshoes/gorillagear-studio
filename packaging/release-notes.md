## What's new in 0.7.0

- **The machine at a glance:** the top of every page shows the batteries, Wi-Fi, free space and the time. The batteries and Wi-Fi come from PiPrompter on a Raspberry Pi.
- **Prompter or remote:** open PiPrompter as either one. From another device the remote comes first, and opening the prompter there doesn't change what the machine's own screen shows.
- **One place to open apps:** Home. The Apps page is gone, and each app's version is in Settings, Apps.
- **One way in:** phones and tablets can start at Studio and open the rest from there, with the apps at the top on a phone. Apps new enough to have a Home button bring you back.
- **The newest apps are in it:** PiPrompter 0.22.0 can make a new script on its own screen, and is meant to fix playing a read back on Windows and Mac (not yet heard on a real Windows PC). PiPrompter 0.22.0, Multicam 0.22.0 and AnySync 0.16.0 have the Home button.
- **An app that is busy no longer shows as closed.** Multicam could, for a few seconds while its window opened on Windows.
- **Early: editing in Premiere Pro.** An AI you've connected can put an edit together on a copy of your timeline, after your yes. It is off, it needs an extra part that isn't in this download, and you only see its switch in Settings, AI once you have that part. Tried in Premiere Pro 2027 on Windows, not on a Mac.
- **Raspberry Pi:** `install.sh` stops, and says why, if Studio is on the Pi already as your own service.

GORILLAGEAR Studio is one download for the hub, PiPrompter, Multicam and AnySync. Tick the apps you want. Each one opens as a normal app, and the hub finds them, opens them and shows how your latest shoot is getting on.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.7.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.7.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.7.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS): **GORILLAGEAR-Studio-0.7.0-pi.tar.gz** has the hub alone. Each app's own page says how to put it on a Pi. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.7.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.7.0-pi/install.sh`. It starts with the Pi, and it says which address to open. The same updates it, and `install.sh remove` takes it off.

On Windows and Mac, everything opens in a Google Chrome or Microsoft Edge window, except AnySync, so you need one of them. An app you have already is updated, unless yours is newer. Run the installer again to add another app. Removing the hub leaves your apps, and removing an app leaves what you made in it.

It is tested on GitHub's Windows and Mac machines: it installs, and the hub finds and opens every app. The Pi file is tested on a computer with the same kind of processor, not on a Pi. It has not been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
