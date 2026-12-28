## What's new in 0.25.0

**Before you record**
- If your microphone was quiet in the last recording, the prompter and the remote offer to turn it up before the next one. The advice is right more often too: it no longer asks for so much that your loudest words would distort.
- Reading lines again no longer ends with "Something went wrong", and a very short line that you read again now counts.
- A camera clip stays with its recording even when no words were made out in it.
- A recording made as sound only stays that way when you change Record afterwards, and is never given another recording's camera clips. Each part of an interview gets its own clip.
- A sound-only freestyle leaves the cameras out and shows the time, the microphone's level and your words. You can choose sound only for one freestyle, without changing Record, and so can Claude.

**Claude knows more about what is going on**
- It can say which screens and remotes are open, by name, and whether each is awake.
- It can tell when a camera films in log, sees its stills with a viewing LUT on, and can see and set the white balance temperature, picture profile and Creative Look. It says what a camera doesn't offer over the connection.
- When you ask it to show you a page, it uses the Studio window you have open, also one in a browser, and opens a new one only if there is none.
- After an update, Studio tells Claude which tools are new. Claude's app can keep its old list of tools until you close it completely and open it again. If Claude says it can't do something new, ask it to check Studio's status first.
- A part keeps its look when a linked machine has an older Studio, and Claude is told which look or scene was set when a part is filmed, or why not.

**A folder for each new project, easy to find.** Each new project gets a folder of its own in Videos, GORILLAGEAR Studio (Movies on a Mac), with an **Open folder** button on the project's page. Choose another place under Settings, Storage. The projects you have stay where they are.

**Lights in a script.** Change the lights at a word: `[lights: Thunderstorm, 4 seconds]` brings on a look you saved in Cameras, and `[flash]` is one burst of light. Tap a mark on the remote to try it. Tried with pretend lights only.

**Editor.** Open a project's edit in Premiere with one press, in a Premiere project of its own. Filmed parts show as video, not graphics, and every button says what it's waiting for. Claude can put sounds, music, fades and transitions on an edit, and reads and subtitles a whole project's timeline with your script's spelling. Subtitles come in with an edit when it opens in Premiere, on every part, and show in the whole video. Subtitles, fades, transitions and the new project files haven't been tried in the real Premiere yet.

**Sounds.** The Editor page has a **Sounds** tab, with 139 free sound effects to listen to and find, each showing its licence. Add your own as files or as a folder Studio keeps up with, and Claude can search them all.

**A whole project on one timeline.** Export in AnySync now works for a whole project: one timeline with every part in order, for Premiere Pro, DaVinci Resolve or Final Cut Pro. A button that is off says why.

**Podcast.** You can always add another person, and two people can share a microphone. An interview's edit now has the guest in it, and Studio no longer opens an empty Premiere project when there is one with something in it. Tried with copies of one real interview's timelines, not in Premiere.

**Also**
- The timeline on Home shows every camera. If AnySync's Premiere project is still empty, Home says which file to import into it.
- **Try again** on Home does the step that stopped once more.
- On an iPad held sideways the remote shows one thing at a time, and its own microphone is called the iPad's.

Tried with automatic tests, and in parts on Linux with a computer voice and pretend cameras. Not yet with a live microphone, on a real iPad, on Windows, a Mac or a Pi.

It has PiPrompter 0.38.0, Multicam 0.39.0 and AnySync 0.23.2 inside.

**New since 0.24.0:** Studio looks for a new version each time you open it, and every half hour while it is open. **Check now** is in Settings, This machine.

**New since 0.23.0:** Claude can cut a stumble out of a take, say what a recording is about, and see and change nearly every setting. **Voice control is off** until you turn it on in Settings, Prompter. There is no limit of four cameras. **Editor** is a new page after Sync, there is one **Archive** and one **Recycle bin**, and Sync's Shoots shows your Studio projects. Tried on one Linux computer with a computer voice, pretend cameras and made-up footage.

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

**Windows:** download **GORILLAGEAR-Studio-Setup-0.25.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.25.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.25.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.25.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.25.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.25.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
