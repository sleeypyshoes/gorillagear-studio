## What's new in 0.14.0

**Move a DJI RS 4 gimbal from Studio**
- **Plug-ins** now has one for the DJI RS 4, over Bluetooth. Press Try the DJI RS gimbal, switch it on, then add your gimbal in Cameras, under Kit. On a tripod it works like a PTZ camera head, and it can be in the same move as a slider.
- **A joystick over the picture:** say which camera is on the gimbal or slider, and that camera gets a joystick button. Push it and watch what the camera sees. Let go and it stops.
- **Saved places:** four for each device, to go back to with one press. Keyframes can be saved and played from there too.
- **When the camera is live, you choose:** ask first, go to another camera first, don't allow it, or just move it. Stop always works. This is for when live switching is on.

**What was tried on real kit:** panning, tilting, the joystick and the saved places, on one DJI RS 4 from a Windows laptop. Keyframe moves, the choice for live cameras, a game controller and sliders have been tried with pretend devices only, and other DJI RS models not at all. Stay beside anything that moves.

It has Multicam 0.27.0 inside.

**New since 0.12.0:**
- **Plug-ins can add your own cameras, lights, sliders and other devices**, and you can make one with your own AI. A plug-in reaches only the one device you pick, on your home network or by Bluetooth, never the internet.
- **Interview**, in the menu: a link for one guest on your own Wi-Fi, recorded on both sides, with your questions on screen. Tested with made-up cameras only, so try it before an interview that matters.

**New since 0.11.0:** links to hire kit from GORILLAGEAR, the people who make Studio, which you can switch off in Settings, About.

**New since 0.10.0: one Studio on the Raspberry Pi too.** One install puts Studio, PiPrompter, Multicam and AnySync on a Pi, and one Update button updates them together. If the Pi has them already, they keep their settings, scripts and recordings.

**New since 0.8.0: Studio is one app.** Prompter, Cameras, Lights and Sync open inside Studio's window, with one install and one Update button. If you come from 0.8.0 or older, close PiPrompter, Multicam and AnySync before you install. Your scripts, recordings, lights, PIN and settings stay. If you pinned one of them to the taskbar or the Dock, unpin it yourself.

**Good to know**
- Sync opens on the computer itself for now, not from a phone or tablet.
- Settings can go back to the version before, if something isn't right. On Windows and a Mac that reaches 0.9.0, on a Raspberry Pi 0.11.0.
- **Editing in Premiere Pro** came in 0.10.0. It is a tick in the Windows installer, off unless you tick it.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.14.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.14.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.14.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.14.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.14.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.14.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
