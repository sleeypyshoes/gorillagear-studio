## What's new in 0.6.2

- **Say "Hey Studio":** PiPrompter 0.20.0 listens for "Hey Studio" and then start, stop, fresh take, take that again and more. Turn it on in PiPrompter's Settings, Voice. It needs no internet and no AI. It has been tried with made-up voices only, not with a real microphone.
- **Or talk to your AI:** an AI you've connected can now run the prompter, take a take again and start a project. It asks you before it records, unless you choose "Record without asking" for it. Uploads always wait for your yes, and nothing deletes. The voice modes of Claude and ChatGPT haven't been tried with it yet.
- **AnySync 0.15.0** is in it: it searches much harder before it leaves a clip unsynced, and puts SYNCS and the Premiere folder in the shoot's main folder.
- **Raspberry Pi:** the hub has a download of its own for the Pi.

GORILLAGEAR Studio is one download for the hub, PiPrompter, Multicam and AnySync. Tick the apps you want. Each one opens as a normal app, and the hub finds them, opens them and shows how your latest shoot is getting on.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.6.2.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.6.2-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.6.2-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS): **GORILLAGEAR-Studio-0.6.2-pi.tar.gz** has the hub alone. Each app's own page says how to put it on a Pi. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.6.2-pi.tar.gz`, then `GORILLAGEAR-Studio-0.6.2-pi/install.sh`. It starts with the Pi, and it says which address to open. The same updates it, and `install.sh remove` takes it off.

On Windows and Mac, everything opens in a Google Chrome or Microsoft Edge window, except AnySync, so you need one of them. An app you have already is updated, unless yours is newer. Run the installer again to add another app. Removing the hub leaves your apps, and removing an app leaves what you made in it.

It is tested on GitHub's Windows and Mac machines: it installs, and the hub finds and opens every app. The Pi file is tested on a computer with the same kind of processor, not on a Pi. It has not been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
