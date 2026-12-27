## What's new in 0.22.0

**Claude puts a recording right**
- A saved take has the whole of its line. Before, some lost words at the start or the end.
- Ask Claude, or another AI you've connected, to **correct a recording**: fit takes to what was said, move a start or an end, join two or split one. What was recorded is never changed, and each correction can be undone.
- Ask it to **play a recording back** through the computer's speakers, and to **clean its sound**. A recording made for its sound alone is cleaned before its edit by itself.
- **Make the edit** works for a recording with sound only.
- Projects that are only on the prompter can be deleted, and Claude says what is kept. It also says when a part's script isn't on this machine.
- If an AI can't connect, it is told whether the connector is off or just couldn't be read.
- Tried with the real apps together on one Linux computer and a made-up voice, not yet on Windows, a Mac or a Pi.

**Claude can run your Raspberry Pi from the PC.** Ask for something "on the Pi", and it is done there over the link, with no second connection. Claude can also send a script or a project to it. Update both machines. Tried between two Studios on one computer, not yet on a real Pi.

**Add a device**
- At the top of Home and in the menu. Pick a phone, tablet, Steam Deck, computer or Raspberry Pi and get the steps for it, with the PIN in large figures.
- No PIN to type: a new device presses **Ask to come in**, and one press of **Allow** lets it in for good.
- Studios on the same Wi-Fi find each other. Press **Connect** on one, then **Allow** on the other. A computer is found once **Use from other devices** is on in its Settings.
- Home shows each of your devices by name, with what it can be used for. On a phone or tablet, the top of Home goes from one Studio to another, such as from your laptop to your Pi. Each lets the device in once.
- Not tried yet on a real Raspberry Pi, phone, iPad, Steam Deck or Windows PC.

**Film on a tablet, finish on your computer.** Projects has **Fetch from another device**: pick the tablet, and its shoot comes over into the same project and parts, recordings that aren't edited yet included. Then put the cameras' cards in this machine and it carries on. On the tablet, open the prompter, press **Add a device**, then **Let them in**, and keep Studio on its screen. Claude can do the same. Tried between two stand-in machines on one computer, not yet with a real tablet.

**Lights in your Home Assistant.** Connect it once under Lights, pick your lamps, and use them in scenes or ask Claude to set them. Only what you pick is used. Not yet tried with lamps in a real home.

It has PiPrompter 0.34.0, Multicam 0.34.0 and AnySync 0.21.0 inside.

**New since 0.20.0:** an interview's call can open on the device in your hand, or on the prompter's own screen. Linked machines open each other's windows without a second PIN. **Close** on the remote puts a script away. Tried with made-up cameras only.

**New since 0.19.0:** **Fetch from the other machine** brings a project's recordings, scripts and edit over from a linked machine, and **Use them here** brings your cameras, lights and scenes. Your script can call a camera with `[camera: Wide]`. Tried with stand-in machines and pretend kit only.

**New since 0.18.0: run a whole voiceover by talking to Claude**, or another AI you've connected. It makes the project, checks the microphone, starts and stops the read, says which lines to read again and makes the edit. Set it to **Do what I ask** in Settings, Accounts and AI, and nothing stops to ask you on the screen. It can also set the lights, use a scene and choose the live camera, and **See through the cameras** once you switch that on. Update linked machines together. This was tested with a made-up voice and pretend kit only.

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

**Windows:** download **GORILLAGEAR-Studio-Setup-0.22.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.22.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.22.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.22.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.22.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.22.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
