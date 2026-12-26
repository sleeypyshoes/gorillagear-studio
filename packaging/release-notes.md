## What's new in 0.10.0

**Edit in Premiere Pro with your own AI (Windows, early)**
- The installer has a new tick, **Editing in Premiere Pro**. It is off unless you tick it, and Studio works the same without it.
- With an AI connected to Studio on the computer you edit on, it can look at the open project, then ask to work on a copy of a timeline. After your yes, it backs up the project file and works on the copy. Your own timeline is never edited.
- On the copy it can cut the footage down, add titles and subtitles, set sound levels, and fill in Premiere's graphics templates, including any you've installed.
- To use it: close Premiere, run the installer and tick it, open Premiere, then switch on **Editing in Premiere** in Studio's Settings, AI.
- It was tried in Premiere Pro 2027 on a copy of one real project. The new way it is installed, and the graphics templates, have only been tested with a stand-in for Premiere so far.

**Also**
- Studio's Update button waits while an AI is changing a timeline.

**New since 0.8.0: Studio is one app.** Prompter, Cameras, Lights and Sync open inside Studio's window, with one install and one Update button. If you come from 0.8.0 or older, close PiPrompter, Multicam and AnySync before you install. Your scripts, recordings, lights, PIN and settings stay. If you pinned one of them to the taskbar or the Dock, unpin it yourself.

**Good to know**
- Sync opens on the computer itself for now, not from a phone or tablet.
- A Raspberry Pi keeps its separate parts for now. They still show inside Studio, once each one there is updated.
- Settings can go back to 0.9.0, if something isn't right.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.10.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.10.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.10.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS): **GORILLAGEAR-Studio-0.10.0-pi.tar.gz** has Studio alone. Each part's own page says how to put it on a Pi. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.10.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.10.0-pi/install.sh`. It starts with the Pi, and it says which address to open. The same updates it, and `install.sh remove` takes it off.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, not on a Pi. It has not been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
