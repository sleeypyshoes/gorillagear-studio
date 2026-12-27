## What's new in 0.23.0

**Podcast**, in place of Interview in the menu. It starts with who's taking part.
- **All in the room:** a microphone and a camera for each person, through one audio interface or wireless receiver. Everyone gets a sound file of their own, the live camera follows whoever is talking, and pressing a question starts a chapter. Afterwards there is a sound-only version with your music, and chapters to copy for YouTube.
- **Someone by link:** what Interview did, and your guest can now be **anywhere**. Studio puts a small meeting point in a free Cloudflare account of your own, once: **Set it up** on the page goes through it. The call and the recordings then go straight between you, and nothing is opened on your router. Keep your call screen open until your guest's recording is in.
- Tried with a made-up microphone box, cameras and home networks only. Not yet with real ones, Cloudflare itself, an iPhone or a Pi, so try it before a recording that matters.

**Your projects on every device.** Turn it on, on the Projects page of each device, and your projects and parts are kept in your own Google Drive and are the same wherever you sign in. It uses the Google Drive sign-in in the prompter's settings, and the prompter must be open. Tried with stand-in machines and a stand-in Drive only, not yet with the real Google Drive.

**A shoot filmed on one device goes to your Google Drive by itself** when your projects are on every device. The Projects page says when it is there and the device can be shut. On another device, **Fetch from another device** lists Your Google Drive, and the shoot is carried on with there. The cameras' clips still come from their cards. Tried with stand-in machines and a stand-in Drive only.

**From the finished edit to your editor.** **Ready to edit** first makes any part's edit that is missing, and says why a part is left out. A project with sound only opens in Adobe Audition or REAPER, with every part in order. Choose yours in **Settings**, **Sync and edit**. Claude can open it for you, in your sound editor or in the project you have open in Premiere, after a backup.
The Audition file was tried in Audition 2027 on Windows. The rest was tried with made-up footage and stand-ins, not yet in the real Premiere or REAPER.

**Also**
- **Fetch from another device** is easier to find on Projects: it has its own bar and button.
- Claude can copy a script from the Pi to the PC, or the other way, as it is, with its name and project. Nothing is typed out again. Both machines need this Studio.
- Claude can set your LED strips' effects, move several lights together, and put the lights back as they were.
- Claude can open any screen for you, such as the prompter, its remote or a place in Settings, also while you record. It stays silent while you do.
- Claude can see still pictures from its own copy of your Premiere timeline, to check what a graphic covers. Not yet tried in a real Premiere.
- When a read starts and the script is on no screen, Studio turns to the prompter by itself.
- After an update, Claude can use Studio's new tools without its app being closed and opened again.
- A part can have a look, for only the lights, in place of a scene. Filming the part sets it.

It has PiPrompter 0.36.0, Multicam 0.36.0 and AnySync 0.21.0 inside.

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

**Windows:** download **GORILLAGEAR-Studio-Setup-0.23.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.23.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.23.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.23.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.23.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.23.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
