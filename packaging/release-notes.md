## What's new in 0.13.0

**Plug-ins can add your own kit**
- **Cameras, lights, sliders, gimbals and other devices** can now come from a plug-in. Cameras show with your cameras, lights with your lights, and everything else on a new Kit page in Cameras. A slider's main controls and a Stop button sit under the camera pictures.
- **Moves:** set the speed of each slider, save keyframes with their own time and pause, and play them once or there and back. One move can take several sliders and gimbals along together.
- **The picture leaves before the turn:** say which camera is on a slider. If it is live, Multicam makes another one live just before the slider changes direction. Live switching has to be on.
- **Make one with your own AI**, on the Plug-ins page: say what you have, paste back what it makes, and try it before anything is connected. A pretend slider and a pretend gimbal come with Studio, to see how it works.
- **You stay in charge:** a plug-in reaches only the one device you pick, on your home network or by Bluetooth, never the internet. You see that and agree to it when you switch the plug-in on.
- It is new, and tested with pretend devices only. No real slider, gimbal, light or camera has been run through a plug-in yet. Stay beside anything that moves.

**Interviews with a guest who isn't in the room**
- **Interview**, in the menu, makes a link for one guest. They open it in their browser, agree to be recorded, and you let them in. Their picture fills the call screen with your questions under it, and only you see the questions.
- Each side is recorded by its own browser and sent to Studio while you talk, so the recording isn't the picture from the call.
- **A producer can write to you** while you talk, such as "Five minutes left". It shows above your question, and the guest never sees it.
- For now it works **on your own Wi-Fi only**, with one guest. The guest's browser warns them once before the page opens.
- It has been tested with made-up cameras only, not yet with real cameras, a Raspberry Pi or an iPhone. Try it before an interview that matters.

It has Multicam 0.26.0 inside.

**New since 0.11.0:** links to hire kit from GORILLAGEAR, the people who make Studio, which you can switch off in Settings, About.

**New since 0.10.0: one Studio on the Raspberry Pi too.** One install puts Studio, PiPrompter, Multicam and AnySync on a Pi, and one Update button updates them together. If the Pi has them already, they keep their settings, scripts and recordings.

**New since 0.8.0: Studio is one app.** Prompter, Cameras, Lights and Sync open inside Studio's window, with one install and one Update button. If you come from 0.8.0 or older, close PiPrompter, Multicam and AnySync before you install. Your scripts, recordings, lights, PIN and settings stay. If you pinned one of them to the taskbar or the Dock, unpin it yourself.

**Good to know**
- Sync opens on the computer itself for now, not from a phone or tablet.
- Settings can go back to the version before, if something isn't right. On Windows and a Mac that reaches 0.9.0, on a Raspberry Pi 0.11.0.
- **Editing in Premiere Pro** came in 0.10.0. It is a tick in the Windows installer, off unless you tick it.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.13.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.13.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.13.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.13.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.13.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.13.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
