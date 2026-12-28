## What's new in 0.24.1

**Studio tells you about new versions much sooner.** It used to look every 12 hours, and closing its window and opening it again didn't make it look. Now it looks each time you open it, and every half hour while it is open.
- When one is ready, there is a dot by **Settings** in the menu on every page, as well as the message on Home. **Later** puts the message off for a day.
- **Check now** is in Settings, This machine. If Studio can't reach the internet to check, it says so.

Coming from 0.24.0 or older, your Studio still looks the old way this once, so download this one here.

## What came in 0.24.0

**Claude can put more right in a recording**
- It can cut a stumble, or words said twice, out of a take. The recording is never changed, and each cut can be undone.
- For a recording with no part, it can say what it is about and play it before asking where it goes. Studio's own guess goes by what was said too, not only by the name and the day.
- A **Good take** button keeps a line that was marked to be read again.
- It can see nearly every setting of Studio and the prompter, and change it when you ask. The PIN, devices, passwords and accounts stay yours.

**A prompter that listens better**
- **Voice control is off after this update**, even if you had it on, as "Hey Studio" could take words in a script for a command. Turn it on in Settings, Prompter. It now listens twice, shows the words it heard, and has an Undo.
- A read ends when you do, also when its last word is missed. For words in another language, write `[language: Spanish]` before them.
- One sound plays at a time, starting a read stops it, and there is a **Stop sound** button on every screen.

**As many cameras as you like.** The limit of four in Cameras is gone. How many you can use depends on your computer and your Wi-Fi. Tried with 12 pretend cameras, not yet with more than four real ones.

**Editor**, a new page after Sync. Follow an edit in Premiere as Claude makes it, take over and carry on whenever you like, keep the long video and its shorts as timelines you can still change, get an XML of each, check and approve the posts, and have Premiere make the files. You can send them to your Postiz as drafts. Resolve and Final Cut work by hand for now. The shorts, the XMLs, making the files and Postiz haven't been tried on the real programs yet.

**One Archive and one Recycle bin.** Archive, Delete and Delete permanently now work the same for projects, parts, recordings, scripts, looks and scenes. What you delete waits in one Recycle bin on the Projects page, with everything that went with it, until you restore it or delete it permanently. A project you deleted isn't offered again as found in a folder, and you can dismiss the others. A look or a scene you don't use can go in the Archive too.

**Your projects in AnySync.** Sync's Shoots shows the same projects as Studio. Open one recording to check its sync, or press **Open in AnySync** on a finished edit to see every part in order on one timeline. Your own footage can still be brought in as before. AnySync also switches the cameras for you. Tried with made-up footage.

**Also**
- The iFootage slider now plays a move from its own positions, there and back, and a gimbal follows it. One real slider ran for 80 minutes. Drift wasn't measured, and the gimbal's corrected way back was only tried on pretend kit.
- On a phone, the question mark at the top of Home no longer sits under **Add a device**.
- **Your devices** on Home shows each device once, and a connected Studio by its machine's name. **See more** has the rest, where you can rename a device, sign it out, or sign out all the old ones in one press.

The recording and prompter changes were tried on one Linux computer with a computer voice, and against real recordings. Not yet with a live microphone, on Windows, a Mac or a Pi.

It has PiPrompter 0.37.0, Multicam 0.38.0 and AnySync 0.23.1 inside.

**New since 0.22.0:** **Podcast**, in place of Interview: everyone in the room with a sound file each, or a guest by link from anywhere. Your projects can be the same **on every device**, through your own Google Drive, and a shoot can go there by itself. A project with sound only opens in Adobe Audition or REAPER. Claude can open any screen, set your LED strips, and stays silent while you record. Tried with stand-ins only, not with real guests, microphone boxes or the real Google Drive.

**New since 0.21.0:** Claude can put a recording right, and run your Raspberry Pi from the PC. **Add a device** brings in phones, tablets and other computers with no PIN to type. **Fetch from another device** brings a tablet's shoot over to finish on your computer. The lamps in your Home Assistant can be in your scenes. Tried between stand-ins on one computer only.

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

**Windows:** download **GORILLAGEAR-Studio-Setup-0.24.1.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.24.1-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.24.1-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.24.1-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.24.1-pi.tar.gz`, then `GORILLAGEAR-Studio-0.24.1-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
