## What's new in 0.19.0

**Run a whole voiceover by talking to Claude**, or another AI you've connected
- It makes the project, adds a part with its script, checks the microphone, starts and stops the read, says which lines to read again and why, has you read them, picks which read to use and makes the edit.
- It only says it's recording once the sound is being kept, and knows what is really on the prompter's screen.
- A part can be a **voiceover**: sound alone, with no cameras asked for, all the way to **Ready to edit**.

**Asking is the yes**
- Set your AI to **Do what I ask** in Settings, Accounts and AI, and nothing stops to ask you on the screen. It records, uploads, moves kit and deletes when you tell it to. Before it clears footage it checks with you in the chat.
- An AI you've already connected stays as it was until you change it. **Ask me on screen first** is still there, and those questions now show on the prompter and its remote too.

**More it can do**
- Set the lights, use a scene, play a camera move, choose the live camera and change a camera's settings.
- Change, rename or delete projects, parts and scripts. What it deletes can be put back.
- Change After filming, clear footage that is all on Google Drive, and sync a shoot again.
- **See through the cameras**: a still picture from each, when it looks. It is off until you switch it on, as the pictures go to that AI's own company.

**Update linked machines together.** An older Studio stops sharing projects once one of them has a voiceover part, until it is updated too. If your AI doesn't show the new tools, close its app and open it again.

**Not tried yet:** this was tested on Linux with a made-up voice, pretend cameras, pretend lights and a pretend slider. It hasn't been tried with a real voice or real kit, or on a real Windows computer, Mac or Raspberry Pi.

It has PiPrompter 0.30.0, Multicam 0.31.0 and AnySync 0.20.0 inside. Multicam 0.31.0 lets you set how Auto chooses the camera: the main one, how often each of the others is used, and how quickly it cuts.

**New since 0.17.0: one Settings for everything**, opened at the part you came from, with a search. There is also a plug-in for the iFootage Shark Slider Nano II, and moves that start and stop softly. Stay beside anything that moves, and keep the first moves small.

**New since 0.16.0: a folder for each project.** What you film for a part is saved in the project's own folder, with its scripts and its **Ready to edit** file, here and on Google Drive. The prompter asks what clips from a card are for, finished projects can go in an **Archive**, a project can be carried to another computer, and an AI you've connected can run a project. This has been tested with made-up recordings only.

**New since 0.15.0: your projects are on the prompter.** Make a project in Studio, with its parts, and it's in Prompter too, where you can add a project or a part with the controller. **Film this** opens the prompter at that part and always starts a new recording, which says which project and part it's for.

**New since 0.14.0: scenes.** A scene is your lights, where the gimbals and sliders are, and which camera is live, saved under one name in Cameras. Pick one for each part of a running order, and **Film this** sets the studio up too. **Get ready to film** lists what's connected and shows if a tripod has moved. Scenes have been tested with pretend kit only, so try yours before a shoot that matters, and stay beside anything that moves.

**New since 0.13.0: a plug-in for the DJI RS 4 gimbal**, over Bluetooth, with a joystick over the camera's picture, four saved places, and a choice of what happens when a camera that is live is moved. Panning, tilting, the joystick and the saved places were tried on one real DJI RS 4. Keyframe moves and other DJI RS models were not.

**New since 0.12.0:**
- **Plug-ins can add your own cameras, lights, sliders and other devices**, and you can make one with your own AI. A plug-in reaches only the one device you pick, on your home network or by Bluetooth, never the internet.
- **Interview**, in the menu: a link for one guest on your own Wi-Fi, recorded on both sides, with your questions on screen. Tested with made-up cameras only, so try it before an interview that matters.

**New since 0.11.0:** links to hire kit from GORILLAGEAR, the people who make Studio, which you can switch off in Settings, This machine.

**New since 0.10.0: one Studio on the Raspberry Pi too.** One install puts Studio, PiPrompter, Multicam and AnySync on a Pi, and one Update button updates them together. If the Pi has them already, they keep their settings, scripts and recordings.

**New since 0.8.0: Studio is one app.** Prompter, Cameras, Lights and Sync open inside Studio's window, with one install and one Update button. If you come from 0.8.0 or older, close PiPrompter, Multicam and AnySync before you install. Your scripts, recordings, lights, PIN and settings stay. If you pinned one of them to the taskbar or the Dock, unpin it yourself.

**Good to know**
- Sync opens on the computer itself for now, not from a phone or tablet.
- Settings can go back to the version before, if something isn't right. On Windows and a Mac that reaches 0.9.0, on a Raspberry Pi 0.11.0.
- **Editing in Premiere Pro** came in 0.10.0. It is a tick in the Windows installer, off unless you tick it.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, Accounts and AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.18.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.18.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.18.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.18.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.18.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.18.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
