## What's new in 0.47.0

**The 3D room has been redesigned.** It fills the whole window now. **Kit**, **Room**, **Example studios** and **Menu** open over it when you want them.

- **A new tutorial** builds a whole shoot from an empty floor: a person, a camera, the framing, then a light.
- **Rooms can be any shape.** Pick a common one or type each wall's length, and name the areas on the floor.
- **Fifteen example studios and fifteen ready-made people.** Choose a person and press **Change look** to dress them your way.
- **The Gorilla Box** is there to put in, at its real size and with its lights.
- **Gorilla FM** has 31 free tracks, with favourites, shuffle and repeat.
- **Set your own keys** in Menu, Keys.

**Play Gorilla Box Pinball.** Put the pinball machine in your room, choose it and press **Play**. Prizes you win are kept in your room. It closes by itself when a take starts.

**Rooms you've saved still open**, with everything where it was.

Tried with automatic tests, not yet with a real graphics card, a touch screen or a controller.

It has PiPrompter 0.53.0, Multicam 0.55.0 and AnySync 0.29.0 inside, the same as 0.46.0.

**New in 0.46.0:** **Claude can open any footage AnySync has synced in Premiere**, even if it isn't a Studio project and Premiere is closed. If AnySync's Premiere project is empty, the synced timelines are brought in. Work that's already in it is never changed or saved over. It needs **Editing in Premiere** switched on in Settings, Accounts and AI.

**New since 0.44.0:** **The Room page opens on the 3D room.** A **Map** left open from before no longer comes back by itself. Press **Map** and it's still there, with its turned view now called **At an angle**, so only the 3D room is called 3D.

**Claude can sync any folder of footage**, not only what Studio filmed. Give it the folder's place on the machine, or several for a few days of filming. It can also make the **review video** with a timecode, for directors and producers, say how long is left, and stop if you ask. It won't take a whole drive or your whole home folder.

**Fixed:** a button pressed the moment the Cameras page opened could do nothing.

**Fixed:** a webcam's film and its live view no longer use the same picture at the same moment.

**New since 0.43.0:** **The 3D room builder is new.** The kit you can hire is now drawn as real models, in a crisp 16-bit look.

- **Build a rig:** choose the camera, lens, gimbal or slider, stand and microphone, one row each. Microphones clip to people, cameras and a boom.
- **Fill it** faces a shelf up close, to put things on it and light it row by row.
- **Light check** shows where the light lands, in black and white or false colour, from all the lights or just one.
- **Example studios** to start from, with wall and floor colours, and furniture that turns to any angle.
- **People** can be dressed and given a new look, and they move in their own time.
- **Hire this set-up** opens gorillagear.uk in your browser with your kit in the basket. Nothing is ordered until you do it there. It's hidden when hire links are off.
- A gorilla shows a newcomer round, once.

**Rooms you've saved still open**, with everything where it was. The room's own lights start off, people have the new look, and a camera aimed at a person may point a few degrees differently, because it now lines up on their eyes.

**New since 0.42.0:** **Use the cameras of your other devices.** In Cameras, press **Add a camera** to see those of the machines you're connected to, such as an iPad, a laptop's webcam or a webcam plugged into the Pi. The other device asks first, and shows when its camera is in use. What an iPad or webcam films comes over by itself. Both machines need this version, and an iPad needs the next version of its app.

**Set up a shoot in your 3D room.** The Room page can show your real lights and cameras inside a room from the 3D room builder. Pick the room, and your whole plan is put down at once, matched to your kit by name. Press anything to turn, raise, tilt or move it, look through a camera with its real picture over the 3D view, and lock the shot in. Flash a light to see which one it is, make a look or a scene of the plan, and save the room as it really stood. Moving things here tells Studio where they are. Nothing real moves.

**Your 3D rooms are kept by Studio**, so every device that opens it sees the same ones, and they go along with **Copy my setup**. Rooms already in your browser are copied in once.

**Claude can compare the room with the cameras** and show where it thinks things really stand, for you to accept or not.

**New since 0.41.0:** **What you say in your own words stays in the edit.** If you tell a line in your own words, what you said now stays in the edit and the subtitles, and the line is still listed to read again. It used to be taken for a false start and left out.

**Recordings you already have don't change by themselves.** To put one right, have its takes fitted to what was heard, then make its edit again. Fitting can be undone, and edits already made stay as they are.

**Recording goes on while you are still talking.** Reaching the last word of the script no longer stops it. It stops once nobody has said anything for 7 seconds. Choose from 3 to 15 seconds in Settings, **At the end, stop after quiet for**. **Stop** still stops at once.

**The script opens full screen on the other screen**, on Windows with two screens: the one Studio isn't on. The button beside it reads **On this screen** and picks this one instead, and your choice is kept.

**On a Raspberry Pi, choose what each network device does**, on a new Network page: which one is the hotspot, and which has the internet. This has never been run on a real Pi, and it also changes how the Pi joins Wi-Fi by itself. Be beside the Pi, with a screen, the first time. A change goes back after two minutes unless you press **Keep it**.

**New since 0.40.2:** **Copying footage goes on by itself.** If a camera or its card is pulled out in the middle, that recording and the ones after it carry on when it's plugged back in, and copying no longer waits for an edit to finish.

**It says when a camera's clips are missing**, where it used to say "all checked". Keep every card as it is until it says they're in. It goes by camera, so it can't tell if one clip of several is missing.

**See your cameras while you change the lights**, along the top of the Room page. Every battery is in one list, and beside the script each camera's level is always in view.

**Listen** plays the microphone in the headphones of the device in front of you, from the remote or the Cameras page. Only a voice now counts as a working microphone. **Auto on / Auto off** is beside **Live switching** next to the script.

**Give each machine a name** on Home, see which ones run Studio and which only look at it, and choose what each screen shows and where a script appears. Both machines need this version before one can rename the other.

**Claude can find, add, rename and remove your kit.** Adding and removing wait for your yes on screen unless you chose "Do what I ask", and nothing is added or removed while something records.

**Alt+Enter** is full screen, everywhere in Studio.

**Fixed:** **Follow reader** can be pressed with the cameras beside the script. Changing the Wi-Fi a camera joins works again. Finding lights waits its turn when something else is using Bluetooth. The camera view is the right way up on a flipped glass. The prompter no longer reads every past recording again and again, which slowed the Pi.

**New since 0.40.0:** **the controller stays with the presenter** on Windows with a second screen, whatever you click on the laptop, and the laptop stays the right way up when the glass is flipped. **A 3D room builder**, on the menu as **3D room**, for planning a room with its cameras and lights. It doesn't move or switch anything real.

**New since 0.37.0:** **a script that is on your other machine opens here too**, and Studio tells you which machine to turn on if it can't fetch it. An iPad needs the newest Studio app for this as well. **Claude sees every connected iPad, phone and computer.** **A USB adapter with no microphone in it says "Waiting for a mic"**: say something and it clears. **Cameras are found on the Pi's own hotspot**, even while the Pi is on another Wi-Fi. **DJI cameras** have ISO on auto exposure, exposure compensation, and stabilisation and field of view under the picture, and their Wi-Fi password needs typing only once. On a real DJI Action 5 Pro, only reading its settings has been tried.

**New since 0.36.0:** **camera controls beside the script, on the remote**: switch cameras live and change their settings there, drag the line between the script and the cameras, and size the script with **A−** and **A+**. The microphone's level always shows. **Add a device is the one place to add anything** in Room, and it looks for nearby lights by itself. A recording stays the same one when its project is moved into a folder.

**New since 0.35.0:** **the Aputure MT Pro's own effects are on the Room page**, all 16, also in looks and script cues and for Claude. The **Add a device** list scrolls, the page no longer jumps, and a blind that Home Assistant doesn't describe can be added. The effects were tried on a real MT Pro, the rest with a made-up Home Assistant.

**New since 0.34.0:** **on a computer, your projects are all in the side panel**, to search, sort and drag into your own order. **See how every device is doing** on Home, with a warning on every page when one is low, hot or short of power. **Empty the Archive in one step**: a recording can be deleted whatever is being done with it, and a Premiere project you have saved is always kept. After a sync, **Open the edit** opens the new Premiere project straight away. Tried with automatic tests and made-up devices and recordings only.

**New since 0.33.0:** **Aputure lights in Room**, beside your SmallRig ones. A light has to leave Sidus Link first: on an MT Pro, press MENU, BT Setting, BT Reset. Then press **Add a device**, **Nearby**, **Add a light**. Tried on one real MT Pro from a Windows laptop.

**New since 0.32.0:** **Studio's Home on the prompter's own screen**, with your projects and parts, all on the controller, in place of a page you couldn't leave. Hold ☰ to flip the screen. **A new remote for the prompter**, with the script first and your live cameras beside it. **Your lights go back after a read** that has light marks in it. **Choose how Claude behaves** in Settings, Accounts and AI. Clips coming in is now in Projects. A one-camera shoot whose empty Premiere project was saved gets a finished one beside it. Tried with automatic tests, a pretend controller and made-up cameras and lights only.

**New since 0.31.0:** **Projects open in place**, with a page for each part and its scripts, and show what is recorded, synced and backed up. **Lights is now Room**, with a map and one **Add a device**. **Your setup on every device**: connect another device, press Allow once, and your cameras, lights and accounts come along. Take your accounts off in Settings, Copy my setup, before you hire a device out. Sync looks like the rest of Studio. Tried with automatic tests and made-up accounts, cameras and lights only.

**New since 0.30.0:** a simpler **Projects** page: one line per part, **Record** goes straight to the prompter, and a small player with a waveform. The prompter's remote has a right-click menu and **Quick record**. A shoot with one camera opens as a finished project in Premiere 2027. You can sign in to Google Drive from the Projects page, and see everything inside a Sony picture profile. Tried with automatic tests and a stand-in for Premiere only.

**New since 0.29.0:** the call screen no longer gets stuck on a camera that won't start. **Sync opens from any device** you've let in. A new project has a folder for each editor and one for Recordings, and the folders on the Projects page are real folders on your computer. Tried with automatic tests, a made-up camera and a stand-in for Premiere only.

**New since 0.28.0:** **Rescue footage** in Settings, Storage, finds lost clips on a card and repairs videos that were cut off. **Claude can place, trim and remove clips in Premiere**, on its own copy of your timeline, opens the app it needs by itself, and won't start a read until a screen shows your script. A line in your script can set your lights to a colour or an animation. Batteries can be added, renamed and matched. Tried with automatic tests, made-up cards and lights, and a stand-in for Premiere only.

**New since 0.27.0:** **folders** for your projects, scripts and looks, with drag and drop and a right-click menu. **Guests from anywhere, with nothing to set up**: make a link and send it. **Stop or delete one camera clip** in the prompter's Footage list. Studio has an icon of its own, a pixel clapperboard. Tried with automatic tests, made-up cameras and made-up footage only.

**New since 0.26.0:** when Claude shows you a page, the Studio window you have open comes to the front, and links open in the browser your computer is set to use. The call screen has a **Close** button. Ask Claude for a look or a flash at a line of your script. Claude can start Premiere with your project open. The first line of a recording keeps its own take. Tried with automatic tests, made-up cameras and a stand-in for Premiere only.

**New since 0.25.0:** webcams, USB cameras and HDMI capture sticks work in Cameras on Windows and Mac. **Interviews by link** check the link before you send it and show both recordings arriving. Home shows every machine with Studio on it. A freestyle isn't marked wrong for having no script, you can save names so they are spelt your way, and subtitles leave out um and uh. Tried with a virtual webcam and made-up recordings only.

**New since 0.24.0:** new projects get a folder of their own that is easy to find. The prompter offers to turn a quiet microphone up. A script can change the lights at a word. The Editor page has a **Sounds** tab and opens an edit in Premiere with one press, and AnySync exports a whole project on one timeline. Studio looks for a new version each time you open it. Tried with automatic tests and pretend kit only.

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
- Settings can go back to the version before, if something isn't right. On Windows and a Mac that reaches 0.9.0, on a Raspberry Pi 0.11.0.
- **Editing in Premiere Pro** came in 0.10.0. It is a tick in the Windows installer, off unless you tick it.

The separate downloads are still there for anyone who only wants a prompter, or only the cameras. Studio is the easiest way to have them all.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, Accounts and AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.47.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.47.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.47.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS Bookworm or newer): download **GORILLAGEAR-Studio-0.47.0-pi.tar.gz**. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.47.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.47.0-pi/install.sh`. It asks for your password once, takes some minutes, needs the internet and 2.5 GB free, and then says which address to open. It doesn't change what the Pi's own screen shows.

Studio opens in a Google Chrome or Microsoft Edge window, so you need one of them. To add a part later, run the installer again. On Windows, removing Studio removes its parts too. What you made in them always stays.

It is tested on GitHub's Windows and Mac machines: it installs over 0.8.0 with its separate apps, every part opens inside it, and it installs again over itself while they are open. The Pi file is tested on a computer with the same kind of processor, clean and with the separate apps there already, with updates, going back and removing. It has not been tried on a Pi itself. None of it has been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
