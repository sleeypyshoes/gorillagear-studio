# GORILLAGEAR Studio

GORILLAGEAR Studio: free teleprompter, multicam and footage sync for Raspberry Pi, Windows and Mac.

One app for filming: a prompter that follows your voice, your cameras and lights, and syncing it all up afterwards. This is its middle: one small program with a web page, called the hub, which shows PiPrompter, Multicam and AnySync as sections of that page, and how your latest shoot is getting on. Along the top it shows the machine's batteries and Wi-Fi (when PiPrompter is open, as it watches them), the free space and the time. Each part also works without it.

This is an early version. Multicam can use plug-ins that add cameras, lights, sliders and other kit. The parts can't show plug-in pages yet.

## Install it

[Download the newest one](https://github.com/sleeypyshoes/gorillagear-studio/releases/latest): one app for Windows or Mac, with a prompter, cameras, lights and syncing in it, and a file with the hub alone for a Raspberry Pi. The page there says how to open it the first time.

## Try it with made-up apps

You need [Go](https://go.dev/dl/) 1.24 or newer.

    go run ./cmd/standins -dir try -scene moving
    go run . -dir try/studio

The first line pretends to be the three apps and a shoot being synced. Other scenes: `working`, `recording`, `queued`, `ready`, `check`, `stopped`, `cutoff`, `filmed`, `days` (several shoots over a week), `empty`.

## Build it

    go test ./...
    ./build.sh

`build.sh` makes one file for each of Raspberry Pi (64-bit), Windows and Mac.

`packaging/build.py` puts the Windows hub and its parts' own Setup files into one Setup, where a person ticks the parts they want. `packaging/build_mac.py` makes the same for a Mac, as a .pkg.

The person sees one app. Each part is still a program of its own, started without a window and shown in a frame of Studio's page (`internal/hub/web/sections.js`). It gets no icon, and no line in the list of apps. What each says about itself is copied to a `Parts` folder: beside the hub on Windows, and in `/Library/Application Support/GORILLAGEAR Studio` on a Mac, where the parts are too. A part named there leaves updating to Studio.

AnySync's page answers its own machine only. For other devices Studio opens a port in front of it, from 8071 (`internal/hub/through.go`), with the same PIN and rules as Studio's own page, and marks what it passes on, so that AnySync keeps to the folders footage is kept in and opens nothing on that machine's screen. It needs AnySync 0.25.0. The real AnySync used from a phone and a laptop: `node internal/hub/sync-away.test.mjs /tmp/hub <AnySync's src/main/main.js>`.

The Update button (`internal/hub/update.go`) gets the newest release's installer, checks it, asks every part to close, and runs it. A part refuses while it is in the middle of something, and then nothing is changed. The installers ask the same way, with `gorillagear-studio --close-parts`. Going back runs the installer of the release before. It looks for a new version every half hour while a page is open, and when Studio is opened again: on Windows it runs on after its window is closed.

`packaging/build_pi.py` packs the hub and every part for a Pi, with an `install.sh` that starts them with the Pi. Each version has
a folder of its own and `current` says which one runs, so Studio's Update button needs no password there, and goes back by itself if
a part doesn't start (`internal/hub/update_pi.go`). Apps that were on the Pi already are taken over with their settings, and
`install.sh remove` gives them back. The Python packages the parts use are listed in `packaging/pi` with their checksums, and the Pi gets
them itself: after `fetch.py --newest`, run `build_pi.py --lock`. `packaging/try_pi.sh` tries all of it on GitHub's ARM machine.

`packaging/apps.json` says which versions go in, with their checksums. `python packaging/fetch.py --newest` updates it. GitHub builds and tries all three installers on every pull request (`.github/workflows/installers.yml`), and releases them when that is run by hand on `main` with "publish" ticked.

| Option | What it does |
|---|---|
| `--window`, `--fullscreen` | How to open. A window is the default. If the hub is already open, its window comes back this way |
| `--service` | Run without opening anything, for a Pi |
| `--installed` | Leave the notes that let the apps find the hub. Only for an installed copy |
| `--port 8070` | First port to try |
| `--dir` | A different shared folder, for trying things out |

The hub, and each app it opens, has one window of its own, in Chrome, Edge or Chromium. F11 or the button switches between a window and full screen. On a Mac, F11 belongs to the Mac: use the button, or Ctrl+Cmd+F. On Windows the taskbar is told that these windows are Studio's (`internal/desktop/look_windows.go`), or it shows the browser's icon.

To change Studio's icon: change the drawings in `packaging/icons`, then `python packaging/icon.py packaging/icons/{32,24,16}.png --tile packaging/icons/tile.png`. The phone and TV apps have drawings of their own.

## Podcasts

**Podcast** starts with who's taking part: everyone in the room, or one guest by a link (Interviews, below).

In the room, each person has a microphone and a camera. PiPrompter (0.35.0 or newer) records the sound, a file for each person, and works out who is talking. Multicam films, and its Auto stays on whoever that is, or on the camera of the whole room while two talk at once. Press a picture to choose yourself. Without cameras it records sound only.

All the microphones go into one box: an audio interface, or a wireless receiver that shows up with an input for each. Separate USB microphones each keep their own time and drift apart, so they can't be used together.

People can share a microphone, which is the way to have two people on an iPad or a laptop with its own one input. They are then one file, under both their names, and Studio can't tell which of them is talking: it shows the camera of the whole room, or the first camera one of them has. **Add a person** says what each way gives when every input has somebody.

Pressing a question starts a chapter, and **Mark a chapter** adds one anywhere. Afterwards the chapters can be renamed and copied for a YouTube description. The sound-only version is one `.m4a` with everyone at the same loudness, the chapters inside, and your own music at each end if you like. The cameras' clips are still copied in by hand, a folder for each camera, before AnySync lines them up.

`node internal/hub/podcast.test.mjs <the built hub>` goes through one with stand-ins for PiPrompter and Multicam. Not tried yet: a real interface, real microphones and cameras, a real Raspberry Pi, and long recordings. A room and a guest by link at once isn't built.

## Interviews

**Podcast**, then **Someone by link**, makes a link for one guest. They open it in their browser, agree to be recorded, and wait to be let in. Their picture then fills the call screen, with your questions under it, so on a prompter you look into the lens while you talk. The questions are never sent to the guest. A clicker, a pedal or the arrow keys go through them, and so does the Podcast page on a phone.

A producer can write to you while you talk: **Message on the call screen**, on the Podcast page of any device you have let into Studio, puts a line above your question, such as "Five minutes left". The guest is never sent it. It stays until someone takes it off, or until you go to the next question.

The call screen opens on Studio's own machine, or on the device you are using: **Open it on this device** uses the camera and microphone there, so a Raspberry Pi needs no screen. A browser only allows that over https, so it comes by the guest's door, with a key of its own that changes with every interview, and warns you once as it does your guest. What it records is sent to Studio like the guest's.

On a Raspberry Pi with only the prompter's screen, **On the prompter's screen** puts the call over the script. Nobody has to touch it: it starts by itself, borrows the prompter's microphone (PiPrompter 0.32.0 or newer), and goes away when the interview is over. It never opens over a read.

Each side is recorded by its own browser, on its own device, and sent in pieces while you talk. If the connection drops, both carry on recording and the rest is sent afterwards; if the guest's browser closes, the same link carries on. Studio also keeps the sound of the call: AnySync needs it to line the two sides up, as neither has the other in it. Everything goes in one folder beside your shoots, with the words the guest agreed to in `Consent.txt`.

**The link** opens on any network, with no warning and nothing to set up. It is a page on gorillagear.uk that knows nothing of your Studio: `python packaging/guest_page.py <version> <folder>` makes it. [VDO.Ninja](https://vdo.ninja), a free service we have no part in, introduces that page to your call screen, by its own toolkit. After that the picture, the sound and the guest's recording go straight between the two devices, so each can see the other's internet address. Where the networks don't allow that they go through VDO.Ninja's relay, which can't see what it carries. The interview's key is behind the link's `#`, which a browser never sends to a website, and VDO.Ninja is only given a word made from it. All the page can ask of Studio is the guest's side of this one interview. Nothing is opened on your router.

Your guest can't come in until your call screen is open, and their recording comes in through it, so keep it open until it says it's all here. If it closes, open it again.

**Your cameras.** With cameras in Multicam, the guest sees whichever is live. Press a picture on the call screen or the Podcast page to change it, or choose **Auto**. Each camera records its own full-quality file.

**Other ways to connect** has two more, which you don't need:

- **My Wi-Fi only** opens nothing to the internet. The guest's page is a small server of its own (port 8443, only open while there is an interview) with nothing else of Studio behind it, and it refuses anyone from outside the network. A browser only allows a camera over https, and a home address can't have a public certificate, so the guest's browser warns them once before the page opens.
- **A meeting point of my own** is a small program (`internal/meet/worker.js`) that Studio puts in your Cloudflare account, which is free for this, in place of VDO.Ninja. The key you paste is used once and not kept. Cloudflare's relay is optional: the first 1,000 GB a month are free, and after that Cloudflare charges.

`node internal/hub/interview-far.test.mjs <the built hub>` runs one by the ordinary link on one computer, with VDO.Ninja played by the test. With `REAL=1` it uses the real service. `interview-away.test.mjs` runs one through the real meeting point (needs `miniflare` 4, its folder in `MINIFLARE`). Not tried yet: VDO.Ninja's relay, Cloudflare itself and two real networks.

Needs Chrome, Edge or Chromium for your side, and Chrome, Edge or Safari for the guest. `node internal/hub/interview.test.mjs <the built hub>` runs whole interviews with made-up cameras. `interview-device.test.mjs` does the same from another device's address, with Studio on a machine with no screen, and `interview-prompter.test.mjs` on a stand-in for a prompter's screen (Linux, needs `cage` and `grim`). Not tried yet: real cameras, a real Raspberry Pi, an iPhone or Safari, and long recordings.

## Projects

A project is one video: its parts in order, recorded on any day and in any order. The page is one list: a project opens where it is, one at a time, and its line says the one thing to know about it, such as "2 parts left", "Clips coming in" or "Backed up". Each part is one line: a green tick means it is recorded, its arrow shows its recordings, and its name opens a page of its own with its script. The round button plays its newest recording in a slim player: its video if the clips are here (the camera's small copy where there is one, `internal/shoots/got.go`), or else its sound from the prompter with a waveform (`web/player.js`). Clips the browser can't play, such as most 10-bit ones, fall back to the sound. Press **Record** on a part and the prompter opens with its script up. Nothing records until you press **Start** there. Every recording goes into that part until you press **Finish**, or until four the next morning if you forget. Or record first and sort afterwards: **Sort them** lists the recordings with no part, with a guess where the name or the planned day settles it. Nothing moves until you say so, no footage is ever touched, and there is no AI in it.

Projects go in **folders**, up to six inside each other. Drag a project, a part or a recording to where it belongs, or between two others to put it in order. Right-click anything, press its three dots, or hold a finger on it, for what can be done with it. Shift with a right-click gives the browser's own menu. Shift or Ctrl with a click selects several, and there is a **Select** button on a touchscreen. Rename (F2), Duplicate (Ctrl D), Cut, Copy, Paste, Move to (Ctrl M) and Delete work from the keyboard too, a double click renames, and Ctrl Z undoes the last thing, one step at a time. A recording copied to a second project is still kept once. For now a folder is only in Studio: the files stay where they are.

All of that is one set of parts for any page with a list: `web/organise.js`, whose first lines say what a page gives it, and `organise.go` behind it.

**Scripts** are in Projects too. An open project lists the ones that aren't on a part yet, **Scripts with no project** has the rest, and one search finds projects, parts, recordings, and scripts by the words in them. A script written from a part goes on that part. A script can be moved, copied, renamed, archived, found by a line in it, written, read on the prompter and sent to the linked machine. The prompter keeps the scripts and says which project each is in; the files stay where they are. Studio adds the folders and the order (`internal/projects/listed.go`, `internal/hub/scripts.go`). Moving a script to another project needs PiPrompter 0.41.0. A folder made in Scripts with no project shows only there until a project goes in it. `web/lists.js` is what a page for things of one kind is made from, and `web/scripts.js` is the example.

**Looks** is the same again, on a switch beside Room (`web/looks.js`, `internal/hub/looks.go`). Pressing one sets the lights to it, and its menu can save the lights over it or choose it for a part. Multicam keeps the looks, with a project's name at most; Studio remembers the project or folder and the order. Duplicating one needs Multicam 0.41.0.

**The 3D room on the Room page.** Studio tells Multicam where the room builder's page is (`room` in what `sections.js` tells it; none on a Pi's own screen), and Multicam shows it in its Room page as `/room/?for=shoot`: only the room, from a saved set-up or the one open in the builder, with the real lights, cameras and people in it (`web/room/shoot.js`). Multicam says what stands where and how it shines; a press or a drag is told to Multicam, which keeps it as it does for its map. Nothing in the builder's room is changed there. `node internal/hub/shoot.test.mjs <the built hub> <a Python with Multicam>` tries it with pretend kit.

**3D room** in the menu opens the room builder (`web/room`), a page of its own: build a room from furniture, put cameras, lights and people in it, look through each camera and see where the light lands. Kit is put together in Build a rig (lens, camera, gimbal or slider, stand), each lens keeps to its own lengths, and what GORILLAGEAR hires out can be sent to gorillagear.uk as a basket with dates (`hire.js`; nothing is asked of that site from here, it is only a link). There are example studios to open, a look at where the light lands (Light check), people to dress, and a gorilla who shows a newcomer round once (`guide.js`; `?guide=0` keeps him away). "Load GORILLAGEAR Studio 001" fills it with GORILLAGEAR's own studio, from its 3D model. It is a preview and a plan only. It touches no real light or camera. The room and the saved set-ups are kept by the hub, in `rooms` in its folder (`rooms.go`), so every device that opens this Studio has the same ones; what a browser kept before that is brought over once, beside what is there, and stays in the browser too. If two devices change the room at once, the later one's is kept as a set-up. A deleted set-up's file goes to `rooms/deleted`. `node internal/hub/room-store.test.mjs <the built hub>` tries all that. The way to it goes while anything records or a script runs, and a Pi's own screen never shows it. With the hire links switched off it says nothing of hire. Everything in the folder but the studio's model is free for all to use; the licences are beside the files, and `NOTICE.md` has the model's. `node internal/hub/room.test.mjs <the built hub> <the built stand-ins>` opens it in a browser under the hub's own rules for a page. Not tried yet: a real iPad, a touch screen, Windows.

**Ready to edit** puts the timelines of every part into one new file, in `Projects` beside the shoots, with a timeline of the whole video. It works with parts missing: each gets a marked gap of ten seconds. A part recorded later comes as its own timeline, in a file of its own, and no file is ever written over. It uses the timeline PiPrompter or AnySync made for each recording. A recording that has none yet gets one first, by itself, and if a part is still left out it says why. It finds footage that has moved with its shoot folder. The file is Final Cut Pro 7 XML, which Premiere and DaVinci Resolve bring in. It hasn't been tried in either yet.

With AnySync 0.30.0 or newer on the machine, an edit with pictures is a finished Premiere project instead (`internal/hub/whole_project.go`): each part has a timeline of its own, with the takes that were kept cut from its own multicam, and one more has the parts in order. The same edit is beside it as a plain `.xml`, for when Premiere won't open the project and for DaVinci Resolve. Without that AnySync, the parts' own timelines are joined in one file as before, which Premiere 2027 has refused to load for a long project.

**Where the edit goes.** With cameras in it, **Open in AnySync** shows the whole project on one timeline there before it goes to Premiere (AnySync 0.23.0 or newer, on the same machine). An edit with sound only skips AnySync: it is also written as a session for the sound editor chosen in Settings, Sync and edit (`.sesx` for Adobe Audition, `.rpp` for REAPER), every part in order with a marker, and a button opens it. If nothing is chosen, it is made for the one found on this machine (`internal/hub/editors.go`, `internal/timeline/sound.go`). AnySync asks for the projects at `GET /api/sync/projects` and for one laid out at `GET /api/sync/projects/{id}`, on the machine itself only.

Clips copied by hand into a folder of their own, beside the shoots, can be put in a part too. **Make its timeline** has AnySync make one for them. Such a folder is known by where it is, so moving or renaming it takes it out of its part.

A recording here is a shoot folder with a `shoot.json`, which PiPrompter makes for each session. The running orders are in `running-orders.json` in the shared folder. A part can have one of PiPrompter's scripts, which goes on the prompter when you record it, and can be read on the part's own page while its recording plays. Only the script's name and place are kept, never its words.

A part can also have a **scene**: lights, gimbals, sliders and the live camera, saved together in Multicam. It is under **More** on the part. **Record** then goes to it, and a note offers to show the cameras. **Get ready to record** opens Multicam's check of what is connected and what has moved. A part can have a **look** in place of a scene: then only the lights are set. A part with neither changes nothing. Voiceover parts can have them too. Multicam keeps the scenes and does the moving, and Studio keeps only a scene's id and name (`internal/hub/scenes.go`). It needs Multicam 0.28.0. To try both together with pretend kit: `tests/e2e_scenes.py` in Multicam's repository.

A linked machine keeps the same running orders, so either works alone. They are brought together while the Projects page is open on the machine that has the link. The later change to each thing wins, and an edit stays on the machine that made it (`internal/projects/share.go`).

## The Editor page

**Editor** follows an edit that is made in the person's own app, from the first cut to what goes out. Studio doesn't edit or upload there itself.

- **Who and where:** Premiere Pro, with an AI or without. Resolve and Final Cut are by hand: Studio can't see into them, so the videos are added by name.
- **Open in Premiere:** one press opens the project's edit, with Premiere closed or open. Each project has a Premiere project of its own, named after it, at the top of its folder. Studio makes it the first time, with the edit in it. If a newer edit has been made since, the page offers to bring that in too, as new timelines, after a backup. Nothing that is in the project is changed. Not tried in a real Premiere yet.
- **Edit:** the timeline, the steps and what has been done. **Stop, I'll take over** keeps the AI's hands off until **Carry on**, and then it has to read a timeline again before it may change it. Changes made by hand show once Studio has looked again.
- **Videos:** the long video and the shorts, each a timeline of its own that can still be edited, and each saved as an XML when asked.
- **Posts:** the title, description, hashtags and places of each. An AI can write them, but only a person approves, from any screen that is let in. Changing the words, or the AI changing the timeline, takes the approval back. An AI can't write over the person's own words unless they ask it to.
- **Making them:** Premiere makes an MP4 of each approved video, in a `Finished` folder beside the project. Nothing is written over. Then the person uploads them, with the words ready to copy.
- **Postiz**, optional: for people who use [Postiz](https://postiz.com), or run it themselves, the made videos can go there as drafts. Studio never schedules or publishes one, no AI can send one, and YouTube and TikTok start as private. The key is typed on the machine itself, kept in `ai-keys.json` and sent only to the address it was given for. Postiz takes MP4s up to 1 GB, and no subtitles or thumbnail are sent.

- **Sounds:** sound effects and music to listen to and find by what they are like, each with what it may be used for. 139 effects come with Studio (`internal/library/stock`, all CC0, with the maker and source of each in its `list.json`). The person adds their own as files, which are copied into Studio's `Sounds` folder, or as a folder, which stays where it is and is looked through again about every minute while somebody asks. Nothing in it is changed. A file that is only in OneDrive isn't downloaded just to see how long it is. A pack of sounds with a `list.json` like the stock's shows its own licences. An AI has `find_sounds` and `add_sounds`. When an edit uses one, `soundInto` copies it into the project with a line in `Sounds used.txt`, so that it can't go missing. No music comes with Studio yet.

It is kept in `edits.json` in the shared folder. A Pi without Premiere shows the linked machine's edit.

`node internal/hub/editor.test.mjs /tmp/hub` goes through it by hand at four sizes, and `premiere.test.mjs` (Premiere Pro, below) with an AI and a stand-in for Premiere. Not tried in a real Premiere yet: the shorts, their reframing, the XMLs and making the files, and whether a subtitle track ends up in the picture of the MP4. There is no graphics tab yet. `sounds.test.mjs` goes through the Sounds tab. Postiz has only been tried with a stand-in, written from its own code and documents.

Each video has the same menu as everything else, by a right-click or its three dots. One you put on the list yourself can be renamed and duplicated there. A timeline has its name from Premiere. Taking a video off the list leaves its timeline and files alone, and can be undone.

## Rescue footage

Gets clips back from a card that was formatted, had clips deleted or won't open, and repairs videos that won't play because the recording or the copy stopped. It is in Settings, Storage, on Clips coming in ("Something missing?") and in a recording's own menu ("Repair a video in it").

- **A card** is only ever read. Studio looks for videos that the card's own list doesn't have, works out the order of their pieces, and shows them by day before anything is saved: a card that was hired out can hold more than one person's. They go in a `Rescued` folder on another drive, never on the card, named by the day and time they were filmed. A clip whose start was written over is saved from there on, in `Partly saved`. A second copy on another drive is read back and compared.
- **A video** is repaired into a new file beside the broken one, which stays as it is. Studio learns how it is written from a good video of the same camera at the same settings, one the person chooses or one it finds.

What an A7 IV writes was measured on a real card: 64 MB of the clip in turns with 16 MB of its small copy, and the index and the start of each after them (`internal/rescue/card.go`). It is all Studio's own code, with nothing from PhotoRec or untrunc, whose licences are not this one's.

What it can't do: footage that was written over, or that a camera wiped in full. A repaired video with AAC sound, as DJI writes, comes back without its sound. Uncompressed sound, as Sony writes, comes back. Reading a card needs Windows or Linux. On a Mac or a phone only repairing works. On Linux, and so on a Pi, the user that Studio runs as has to be allowed to read the drive itself, which usually means the `disk` group. That group can read and write every drive on the machine, so the installer doesn't do it.

Not tried yet: a real card with this code (the same method, as scripts, brought back a real A7 IV card), a card that won't open, an A7 III, an Osmo Nano, a video that a camera really left broken, and a Pi. `node internal/hub/rescue.test.mjs /tmp/hub /tmp/rescue /tmp/standins` goes through it at four sizes with a made-up card.

## Copy my setup

Connecting another Studio, with **Add a device**, copies the set-up as well: cameras and lights, After filming, plug-ins, the set-ups of the 3D room builder, and accounts with their keys. All but the cameras and lights then stay the same on both. One **Allow** does it all.

- **Which one to go by:** the one that is set up. If both are, Studio asks. Cameras and lights of both are kept.
- **A device that isn't only yours**, such as one for hire: **Connect without my accounts**. Before hiring out one that has them, **Take my accounts off** in Settings, Copy my setup.
- **The same number on both screens.** It is made from the keys of both machines, and neither can choose it, so a third machine in between shows a different one. Accounts and keys only leave after a yes. A machine that sets another one up needs a yes on both.
- **Only on your own network**, locked with X25519 and AES-GCM. Keys are never shown on a page, given to an AI or written in a log.
- **What stays on each machine:** text size and margins, microphones, folders, the PIN, an AI that runs on it. Taking something off one never takes it off the others. Plug-ins arrive switched off. The cameras move with **Use them here**, below.
- **Put it back** restores what was there before the copy.

`internal/hub/copysetup.go` has how it works, `copyitems.go` what is copied and `copysame.go` how it stays the same. It has been tried with pretend cameras and accounts only, on one computer. In a browser: `node internal/hub/copy-setup.test.mjs <the built hub>`.

## One set-up on two machines

Cameras, lights, sliders, gimbals and scenes that were set up on one linked machine come along to the other. **Use them here**, in Settings, Cameras and lights, or on Multicam's own page, brings the newest set-up over and has the other machine let go. One machine uses them at a time, because most cameras, lights and gimbals only listen to one. It is never done in the middle of a recording.

- **The PIN is needed once.** A set-up has the passwords of cameras and the keys of the lights in it, so a machine only gives it to one that was signed in with its PIN, also while that PIN is off. On its way it is locked (X25519 and AES-GCM), so nobody who listens on the Wi-Fi can read it. That does not prove which machine is at the other end: somebody on your network who can pose as your other machine could still get it.
- **What stays on each machine:** cameras on its own USB cable or built into it, its preview quality, screen, sound device and folders. A Mac, iPhone or iPad gives Bluetooth devices addresses of its own, so there each is found once, and Studio says which.
- **A plug-in that controls kit comes along switched off**, because what it may do is agreed to on each machine.
- **With the other machine off** Studio asks, then goes on without it. When it is back it lets go, and what was new on it comes along.
- **The settings of the prompter, of Sync and Studio's colours come along by themselves**, with nothing to press: a change on one machine is on the other a few seconds later, or as soon as that part is open there and not in the middle of a read. For each setting the latest change counts. What belongs to one machine stays there: text size, mirroring and margins, because they fit one screen and its glass, microphones and speakers, folders, PINs and keys. If both machines had their own choice before they first met, each keeps it until one is changed.

`internal/hub/setup.go` has how it works, and `internal/hub/carried.go` for the settings. `cameras-used.json` in the shared folder says whose turn it is, and Multicam goes by that. How two set-ups become one is in Multicam's `docs/carry.md`, and `tests/e2e_carry.py` there runs two of each. It has been tried with pretend cameras and kit only, both machines on one computer.

A camera of one machine in the Cameras of another (`internal/hub/lend.go`), with two Studios and the real Multicam and PiPrompter in a browser: `node internal/hub/lend.test.mjs <the built hub> <the multicam command> <Multicam's folder> <its python> <the autocue command>`. The iPad and its camera in it are made up. How it works is in Multicam's `docs/lending.md`.

The windows of a linked machine, with two Studios and the real PiPrompter and Multicam in a browser: `node internal/hub/enter.test.mjs <the built hub> <the autocue command> <the multicam command>`.

The window that an AI turns to a page (Linux, with Xvfb): `node internal/hub/windows.test.mjs <the built hub> <a part's in-studio.js>`. It also checks that web links open in the person's own browser (`web/links.js`), from the parts too. Bringing a real window forward on Windows: `STUDIO_WINDOWS=1 go test ./internal/desktop`.

The settings, with two Studios and the real PiPrompter and AnySync in a browser: `node internal/hub/carried.test.mjs <the built hub> <the autocue command> <AnySync's src/main/main.js>`.

## One Settings

There is one Settings, with ten entries. Six are for everything: This machine, Wi-Fi and devices, Storage, After filming, Accounts and AI, Plug-ins. Four are for a part: Prompter, Sound, Cameras and lights, Sync and edit. It opens at the part you came from, with a way back, and the search finds every setting in it. What is changed in the middle of a shoot stays beside the script or the camera.

Each part still draws and keeps its own settings, so it works without Studio too. Studio's are in `web/settings.js`, where `ENTRIES` says which part has some in which entry. `web/part-settings.js` shows a part's in a frame as tall as they are. A part's side of it is `in-studio.js`, the same file in PiPrompter, Multicam and AnySync: change it in all three.

The frame is named `studio`, and its address is the part's own page with `settings=<entry>` added. The two then send each other messages:

| From | Message | What it says |
|---|---|---|
| Studio, to the settings | `{type: 'studio', shown: true, settings, find}` | Show this entry's settings, and `find` the one with that name, if there is one |
| Studio, to the settings | `{type: 'studio', shown: false}` | None of them are looked at now |
| Studio, to the settings | `{type: 'studio-view', top, height}` | Which of the tall page can be seen, so that a question or a message goes there |
| Studio, to a part's ordinary page | `{type: 'studio', shown, go, settings: true}` | This Studio has the one Settings, so the page can leave its own out |
| Studio, to any page of a part | `{type: 'studio', links: true}`, with the rest | This is Studio's own window, so the page hands its web links over |
| Any page of a part | `{type: 'studio-full'}` | Alt+Enter was pressed: turn full screen on or off for the whole of Studio |
| Any page of a part | `{type: 'studio-link', url}` | Open this in the person's own browser |
| The settings | `{type: 'studio-settings', height}` | How tall they are. 0 is none in this entry |
| The settings | `{type: 'studio-settings', has: [{entry, name, words}]}` | Every setting there is, for the search |
| The settings | `{type: 'studio-settings', at}` | How far down the one looked for is, or something that was just opened there: Studio goes to it |
| Any page of a part | `{type: 'studio-open', settings, find}` | Open Settings at this entry |

The entries are called `machine`, `devices`, `storage`, `after`, `accounts`, `plugins`, `prompter`, `sound`, `cameras` and `sync`. `clips` isn't in the list: it is the clips coming in, a page of Projects. It opens from the top of Projects while some are coming in, from **Bring in clips** there at any other time, from a part or project that says "On a card" or "Coming in", from Home, and from a link in Storage. A part from before this never says how tall it is. After twelve seconds Studio says that it needs an update, with the way to its own settings. A newer part in an older Studio is never told `settings: true`, and keeps its own.

To check it, with small stand-ins for the parts: `node internal/hub/settings.test.mjs /tmp/hub`.

## Show me how

**Show me how** goes through the hub on a made-up shoot. It is offered the first time, while there are no shoots. In the practice the page never calls the hub: `web/practice.js` answers everything from memory and refuses the rest. The steps and their words are in `web/show-me.js`. To check it in a browser (needs Node and Playwright):

    go build -o /tmp/hub . && node internal/hub/show-me.test.mjs /tmp/hub

The same goes for connecting an AI: `node internal/hub/connect.test.mjs /tmp/hub`. For projects, with the stand-ins as well:

    go build -o /tmp/standins ./cmd/standins && node internal/hub/projects.test.mjs /tmp/hub /tmp/standins

Folders, dragging, the menu and the keyboard, with a mouse and a finger, and the scripts: `node internal/hub/organise.test.mjs /tmp/hub /tmp/standins`.

The parts as sections of the page, and the Update button: `node internal/hub/sections.test.mjs /tmp/hub`. How a new version shows: `node internal/hub/update.test.mjs /tmp/hub`. Alt+Enter on every page: `node internal/hub/alt-enter.test.mjs /tmp/hub`.

Studio as the app on an iPhone or iPad shows it, all in one window: `node internal/hub/phone.test.mjs /tmp/hub`.

Trying a plug-in that controls kit: `node internal/hub/kit.test.mjs /tmp/hub`.

Add a device, with the PIN in large figures: `node internal/hub/add-device.test.mjs /tmp/hub`. Its PIN is only for this machine's own screen and for devices that signed in with it, on its own network (`adddevice.go`).

Coming in without the PIN (`letin.go`): a device presses Ask to come in, and one press of Allow lets it in for good, from this machine, the prompter's own screen or a device that is already in. Both show the same number. Asking works on the home network only. For an app: `POST /api/ask {name, kind}` gives `{state, number, machine}` and sets the cookie, and `GET /api/ask` then says `waiting`, `in` or `no`, or nothing once it is no longer asking. Kinds are phone, tablet, handheld, computer and pi.

Remotes and prompter screens, at the foot of Home, shows each device once (`joined.go`): `node internal/hub/devices.test.mjs /tmp/hub`. Every browser has a sign-in of its own. Those of one kind at one address, or with the same name of their own, are one device; where that isn't known they stay apart. It is only for showing, and nobody is let in by it. Home shows those here in the last day, and the rest behind See more. Nobody is signed out until a person presses it, on the machine or on a device that's in: `POST /api/devices/remove {ids}`, and `POST /api/devices/name {ids, name}` for a name.

Studios find each other (`finder.go`): `GET /api/found` tries port 8070 on the neighbouring addresses of the home network, and `POST /api/join {address}` asks one to connect. On a phone or tablet the same list is at the top of Home, to go from one Studio to another; each lets it in once. Inside the phone app (`GorillaGearSwitch/1 (iPad)` in the user agent) it adds `gorillagear://here`, the device's own Studio, and `gorillagear://studios`, the app's list. A Studio is found only while it lets other devices in, which a Pi does from the start and a computer does once that is turned on.

More than two machines (`beside.go`): one machine is linked, a Pi or a computer, and shares the projects, the settings and the cameras. Any number of others can be beside it. A phone or tablet with the Studio app always is, iPhone, iPad or Android, and so is another computer once one is linked. Where Studio runs, on Home, shows them all: pick one and its prompter, script and cameras open from there. Their projects and settings stay their own. `POST /api/join {address, pin}` answers `beside: true` for one of these, `GET /api/state?machine=<id>` is how it is doing, and `POST /api/machines/<id>/remove` takes it off. A phone says in `GORILLAGEAR_DEVICE` whether it is a tablet. "Use from other devices" there opens its prompter and cameras too, as each has a switch of its own that is off from the start. When a router gives one another address it is looked for by its name, and has to prove that it knows this machine before it is sent the sign-in. The linked one is looked for in the same way, and one that comes back keeps the entry it has: if it was also added beside, that one goes once it is shown to be the same machine. **Take it off**, on Home or in Settings, clears one by hand (`other` is the linked one's id). An AI sees them too (`everyone.go`): `machines_beside` in `studio_status`, `other_machines` in `recording_status`, which is what each one's own prompter shows, and every tool takes one's name as its machine.

A machine that doesn't answer says why (`using.go`): `away` in the error is `off`, `closed` (it is on, and Studio isn't running there) or `busy` (Studio answers a ping and nothing more). `using`, there and in `GET /api/state`, is which AI does things on it and since when. Someone who works on it outside Studio, over SSH say, can't be seen. The batteries at the top of the page are this machine's own; another's shows there only when low, with whose it is.

How each is doing (`condition.go`, `web/condition.js`): the line under a machine on Home has its battery, heat and free space, and opens to the rest: Wi-Fi, what it is doing, which apps are open and who uses it. `studio_status` tells an AI the same. When one runs low on battery, is too hot or gets too little power, a strip on every page says so until somebody presses OK, but never in the middle of a take on that screen. One that is silent shows how it was when it was last heard, which this machine's Studio keeps until it stops. A Pi gives degrees, a phone only whether it is too hot, and Windows and Macs neither.

A phone's web pages can't ask it for its battery, so the Studio app does (`Condition.kt`, `Condition.swift`). For the Studio that runs on the phone it writes `condition.json` in Studio's folder twice a minute. For a Studio it has joined, it sends `POST /api/condition {id, battery, charging, hot}`, known by the device's cookie, or by the `id` its page gave itself where there is no PIN. That shows at Remotes and prompter screens for three minutes. In an ordinary browser only Chrome on a safe address can say, and Safari never.

The page, with four Studios in a browser: `node internal/hub/beside.test.mjs /tmp/hub`.

### Names, and what each screen shows

A machine has the name its system gives it, and may have one a person chose (`names.go`, `called` in the settings, `POST /api/machines/{id}/name`). Everything a person or an AI reads says the chosen one, and tools take either. The system's own name still finds the machine on the network. So does the id in `/api/ping` (`machine_id`), which never changes, so nothing is lost by a rename. Two machines can't have the same name.

Home lists what runs Studio under **Servers**, and what only looks at one under **Looking at** and its name. A device that has the page open says what it shows each time it asks for `/api/state` (`shown.go`). That is how Studio can turn it to the prompter, the remote, the cameras or Home (`POST /api/devices/show`, or `open_page` with `screen`), and how opening a script can ask which screens it should show on. A device is turned only once it says it is there, and never while the script is being read on it. A device that has gone quiet is asleep. A page can't wake it, so Studio says so.

In a browser: `node internal/hub/names.test.mjs /tmp/hub`.

The batteries, Wi-Fi and time along the top, at every width: `node internal/hub/status.test.mjs /tmp/hub /tmp/standins`.

A shoot's timeline on Home, with every camera on it: `node internal/hub/timeline.test.mjs /tmp/hub /tmp/standins`.

The links to GORILLAGEAR's hire, where they show and that they can be turned off: `node internal/hub/hire.test.mjs /tmp/hub /tmp/standins`. The address and its QR code are in `web/hire.js`.

## Where things are

| Folder | What's in it |
|---|---|
| `internal/suite` | The suite contract: manifests, the shared folder, the ping, the PIN switch |
| `internal/shoots` | Reads `shoot.json`, `jobs.json` and take logs. Never writes to a shoot |
| `internal/projects` | The running orders and their folders, which recording goes where, and the guesses |
| `internal/rescue` | Finds lost clips on a card and repairs videos that stopped. Only ever reads what it is given |
| `internal/edits` | The edits on the Editor page: steps, videos, words and approvals |
| `internal/library` | The sounds and music: the stock, the person's own, finding one and copying it into a project |
| `internal/postiz` | Puts finished videos in a person's Postiz as drafts |
| `internal/timeline` | Joins the timelines of a project's recordings into one file |
| `internal/ai` | The person's AIs, their keys, and asking one of them |
| `internal/connect` | Which AIs may use the connector. Keeps `connector.json`, with sums of the keys and never a key |
| `internal/mcp` | The protocol the connector speaks (MCP), old and new versions |
| `internal/premiere` | Runs the program that talks to Premiere Pro, and asks it for the few things Studio uses |
| `internal/plugins` | Plug-ins, the on and off switches, and the brief for making one with AI |
| `internal/desktop` | Opens windows, pages and files on each system |
| `internal/hub` | The service, its API and who may use it |
| `internal/hub/web` | The page. No build step. Drawings are in `art.js`, with the pixel art on one sheet, `pixels.png`; opening apps in `open-apps.js` |
| `tv` | The Android app that shows the script and cameras on a TV. Built by itself: see its README |
| `cmd/standins` | The made-up apps, and a made-up AI |
| `internal/kit` | The closed-off runner for plug-ins that control kit, started as `gorillagear-studio --kit-run` |
| `cmd/frametest` | Checks that a window keeps plug-in pages closed off. Run it in each app's own window |

## Who can use it

A Pi is open to its own network. A computer isn't until you turn on "Use from other devices". You can add a PIN in Settings: each device enters it once, and you can sign any of them out. A linked machine enters it once as well: the windows its Studio opens from there are signed in by a code that works once, for two minutes, and are signed out with it. With no PIN, only devices on the machine's own network get in, and plug-ins are added and removed on the machine itself. Commands from other websites are refused.

A plug-in page can't open files, footage or the hub, and can't load or send anything the normal way. A dishonest one could still leak small amounts of what the app tells it, by hiding it in the address of a connection it asks for. We haven't found a way to stop that in a browser.

A plug-in that controls kit is one JavaScript file, and runs in a program of its own (`internal/kit`) that has no files, no network, no Bluetooth and no other programs. It can only ask Multicam, which passes on what the person agreed to: messages to the one device they picked, on their own network or over Bluetooth. The internet is out of its reach, and so are this machine and every other device. What it can do to that one device is up to the plug-in. In the try-out nothing is connected at all. `internal/plugins/kit.md` tells an AI how to write one, and `internal/plugins/examples` has four that work: a pretend slider, a pretend gimbal, one for DJI RS gimbals, tried on an RS 4, and one for the iFootage Shark Slider Nano II, tried on a 460.

AI is optional, and everything works by hand without it. Most people only need the connector, below. For jobs that run with no chat open, Settings, Accounts and AI is also where a person adds a key of their own: Claude, Gemini, OpenAI, a local model or any service with an OpenAI-style address. Keys are typed on the machine itself, kept in a private file (`ai-keys.json`) and sent only to the service they belong to. To build a plug-in, only the description and the brief are sent. Try it without a key by adding `-ai 127.0.0.1:11499` to the stand-ins and choosing Local model.

## Connect Claude, or another AI

The connector lets an AI the person already uses see and run the suite, from its own app, with no API key. It is an MCP server at `/mcp`, and it is off until someone connects an AI in Settings, Accounts and AI. That gives the AI a key of its own, shown once. The key opens the connector and nothing else in the hub.

| It can | Tools |
|---|---|
| Look | `studio_status` for each machine's battery, power, temperature, free space, Wi-Fi, apps, what it is doing and who is using it, `interview_status` for an online interview: the guest's link, who is waiting, how each end's camera, microphone and connection are, and whose recording has arrived, `recording_status` for what is really on the prompter and being recorded, `audio_status` for the microphone, `check_recording` for what to read again and why, `look_at_cameras` for a still picture from each camera (with a viewing LUT on one that films in log, from Multicam 0.39.0), once **See through the cameras** is switched on in Settings (off at first), `studio_kit` for the lights, looks and scenes, `studio_room` for the map of the room, with the furniture and the plan of its 3D room if it has one, `planned_shot` for what a planned camera would see, once **Line it up** was pressed on it, `check_room` for what each real camera would see if the map were right, and `suggest_moves` to show the person faint in the 3D room where things seem to stand instead, for them to take or leave, `room_photos` for the photos of it that the person added, `light_effects` for what an LED strip can do, `get_shoot`, `list_sessions`, `list_scripts`, `read_script`, `camera_status`, which says when a camera is in log and has its white balance temperature, picture profile and gamma, `list_takes`, `sync_progress` for the folders and review videos AnySync is working on, `list_subtitles`, `read_subtitles`, `list_projects` for projects, their parts, recordings with no part yet with the first words said in each, and clips on a card waiting for a place, `list_bin` for the recycle bin and the Archive, `list_settings` for every setting of Studio and the prompter |
| Do, straight away | `invite_guest`, `open_call_screen`, `interview_prompt` and `remove_guest` for an online interview, `open_edit` for a finished edit in AnySync or an editing program, `open_project_folder` to say where a project's own folder is and show it, `set_lights`, `light_cues` for what the lights do at given words of a script (PiPrompter 0.38.0 and Multicam 0.39.0), `animate_lights` for lights that move together, `save_animation`, `arrange_lights` for where each light is, `arrange_room` for the map of the room: where lights, cameras and people are and point, the rooms and the areas in them, `go_to_area` for "we're at the table now", `set_blinds_and_air` for a blind, a fan or the air conditioning that was added there (all three Multicam 0.43.0), `find_kit` to look for lights nearby, Home Assistant devices, LED strips and cameras that could be added, and `change_kit` to rename one, switch a camera on or off or try it again (what is found is kept in the hub under a short id, so no address or key goes to the AI), `lights_back` to undo the last change to them (these need Multicam 0.36.0), `go_to_scene` when nothing in it moves, `save_setup`, `change_setup` to rename a look or a scene or save it again, `scene_to_look`, `stop_moving`, `switch_camera`, `set_camera`, `mark_moment`, `choose_read` for which read of a line the edit uses, `correct_recording` for a take that was cut in the wrong place, `play_recording` to hear it on this machine's speakers, `clean_sound` on this computer (these three need PiPrompter 0.33.0, and 0.37.0 to cut a stumble or words said twice out of a take), `open_app`, `add_script`, `show_script`, `add_project`, `rename_project`, `add_folder`, `rename_folder`, `archive_folder`, `move` and `copy` for projects, parts, recordings and folders, `add_part`, `update_part`, `set_part_script`, `film_part`, `update_script`, `undo_delete`, `clear_prompter`, `set_microphone`, `prompter_settings`, `change_setting` for any other, `open_page` for a screen of Studio, which says whether it is really showing, `place_recording`, `make_edit` for Ready to edit, `archive_project`, `archive` for a part, a recording, a script, a look or a scene, `restore` for what is in the recycle bin or the Archive, `add_found_project`, `dismiss_found_project`, `place_footage` for clips on a card that are in no recording, `fetch_project` to bring a project's recordings, scripts and edit from the linked machine, `fetch_from_device` to see what another device on the network has, such as a tablet that was out on a shoot, and bring it here, recordings not yet edited included, `send_script` and `send_project` to put a script, or a project's parts and scripts, on it, `copy_script` to copy a script from either machine to the other as it is, with its date, `control_prompter` to pause, carry on or go back a line, `sync_shoot` for one of Studio's shoots or any folder of footage, `make_review_video` for the small video with a timecode that producers and directors give notes by, `stop_sync` (any folder and the video need AnySync 0.29.0), `adjust_sync` to move a camera or a clip in a sync by a set amount (AnySync 0.21.0 or newer), `work_on_session` for the edit and the sync, `correct_subtitles` |
| Do, when the person asks for it | `change_setting` for one that can have something sent out of the machine, `play_move`, `go_to_scene` when kit moves, `after_filming` to Automatic, `clear_footage` for footage that is all on Google Drive, `delete_recording`, `empty_bin` to delete permanently, `remove_part`, `delete_project`, `delete_folder` with every project in it, `delete_script` and `delete_setup` for a look or a scene (Multicam 0.36.0), each of which `undo_delete` brings back, `add_kit` to add a light, a Home Assistant device, an LED strip or a camera that `find_kit` found, and `remove_kit` to take one out (the person sees what it is first; passwords never go through the AI, so a camera that needs one is added by hand), `clean_sound` when it is made better online with the person's credit, `redo_line`, `let_guest_in`, which has to name who is waiting, `record_interview`, `end_interview`, `record_cameras`, `control_prompter` to start, stop, take a fresh take or freestyle, `work_on_session` when it ends in an upload, and `place_footage` when After filming would upload the clips by itself |

**How Claude behaves**, in Settings, Accounts and AI, is what every chat is told first (`internal/behave`, `internal/hub/behave.go`): how much it says, Brief or Chatty, whether it stays silent or answers while something records, and the person's own instructions. A project can differ, from its three dots, and its own instructions add to the overall ones. `how_to_behave` lets an AI change it when the person says "from now on", and a chat that is already open gets a change with its next answer. Whatever is written there, what an AI may do and the check before footage is cleared stay as they are. In a browser: `node internal/hub/behave.test.mjs /tmp/hub`. Not tried yet: how closely each AI keeps to it in a real chat.

An AI app may keep the list of tools it had when it was opened, so after an update it can miss new ones. `studio_status` names every tool there is, and `use_tool` explains and runs any of them. `studio_status` also gives the ones that came in the last week as `new_tools`, and the go-between tells the app when Studio was updated (`node internal/hub/extension.test.mjs`): an app that listens to that asks for the list again.

`correct_subtitles` changes only the words of subtitle files AnySync made, never their times, and keeps the first version beside the file. AnySync leaves a note of each file in `subtitles` in the shared folder, with the words its engine wasn't sure of.

**Any folder of footage** can be synced, not only Studio's shoots (`internal/hub/footage_tools.go`). AnySync never changes the footage, and puts its timelines in a `SYNCS` folder inside. Folders and review videos are done one after the other, and a list of them is kept until Studio is closed. Whole drives, the person's whole home, the system's folders and other programs' own are refused, and so is a folder that has Studio's shoots in it. Studio isn't updated while one is being worked on.

**The recycle bin** is one list for the whole suite, on the Projects page. Studio keeps the marks for projects, parts and recordings in `running-orders.json`, so a linked machine has them too, PiPrompter keeps scripts (0.37.0 or newer) and single camera clips deleted from its Footage list (0.41.0 or newer), and Multicam looks and scenes (0.36.0 or newer). Deleting only marks and hides: a project's recordings go with it, and its scripts unless something else uses them, and Restore brings it all back. Only **Delete permanently** and `empty_bin` remove files, on this machine alone. PiPrompter does that, for the files the apps made or copied in, and what a person put in a folder stays. For recordings, for a project or a part with anything in it, and for anything permanent, the first call only gives a code, so that the AI says in the chat what would go and gets a yes there. `clear_footage` puts a recording in the recycle bin once PiPrompter has found every file of it on Google Drive. An AI set to "Only look" gets the first row. One set to "Do what I ask", which is what the form offers first, does all of them: the person asking is the yes. One set to "Ask me on screen first" waits for a yes before the third row. That is asked for by the hub, in the hub's own words, on every page of Studio, and on the prompter and its remote (`PUT /assist/asks` there). It stands for ten minutes and works once, and the AI can't answer it with its key. "Always do what I ask" on the question ends the asking. An AI that was set to "Record without asking" before 0.19.0 keeps that and nothing more until the person changes it. `control_prompter` and `add_project` need a PiPrompter with `POST /control` (0.20.0 or newer). Scripts need a PiPrompter that has `scripts` in its `suite-app.json`.

- **On the same network, with a key:** Claude's desktop app (Studio makes an extension to install) and Claude Code, ChatGPT's desktop app and Codex, Google's Antigravity and Gemini CLI, and local AIs such as LM Studio. Settings, Accounts and AI has the steps for each.
- **From the internet, with a sign-in:** Claude, ChatGPT and Gemini on the web. They come in by a door of their own, port 8090 on the machine itself, off until it is switched on, for a tunnel such as Tailscale Funnel to point at. Only `/studio` and the two pages that describe the sign-in are behind it.
- For now, Google allows its web app to do this only in the US, and OpenAI decides which ChatGPT plans can.
- **On the linked machine too.** An AI connected to one machine can run the other over the link, so a Pi needs no connection of its own. Every tool takes a `machine`, this one when it is left out, and every answer names the one it is about. Studio there runs its own tool (`POST /api/assist/run`, `internal/hub/machine.go`), so a tool only ever works on the machine it is on. If that machine can't be reached, the AI is told so, and nothing is done here in its place. `send_script` and `send_project` put scripts, and a project's running order, on the linked machine, and never replace a script there that says something else unless asked to. Both machines need a Studio that has this, and the link has to have been signed in with the other machine's PIN once, even if the PIN is off now. An AI set to "Ask me on screen first" is asked for on the machine it wants to do something on. **See through the cameras** is each machine's own switch.

The sign-in is OAuth 2.1 with PKCE (`internal/hub/signin.go`). The person pastes the connection's key on a page of the hub's own, once. The AI gets a pass that lasts an hour and a renewal, which go when the connection is removed. A sign-in can only end at the addresses ChatGPT, Claude, Gemini and Antigravity publish: add one to `goesBack` to let another AI in.

What to know: anyone who may use the hub may answer yes, so without a PIN that is anyone on the same Wi-Fi. A coding agent that can run commands on the machine itself could go round Studio altogether, as any program there could. On your own network the key travels unencrypted, like the PIN.

### Premiere Pro

This part is early: it works in Premiere Pro 2027 on Windows, tried on a copy of one real project. The panel and the installer haven't been tried with a real Premiere yet.

The Windows installer has a tick for it, off to begin with. It puts [premiere-pro-mcp](https://github.com/leancoderkavy/premiere-pro-mcp) (MIT) in a folder called `premiere` in the shared Studio folder, and Studio's panel (`premiere-panel`) with Premiere's other extensions. Adobe's settings aren't touched. Then Settings, Accounts and AI has a switch, "Editing in Premiere". It is off until someone turns it on. Then a connected AI can look at the open project (`premiere_project`, `premiere_timeline`) and ask to work on a copy of a timeline (`premiere_copy_timeline`). After a yes, the project's file is backed up as last saved, and the timeline is copied. The original isn't edited. On its copy, the AI can then put the edit together without asking each time:

- `premiere_words` reads what is said, on the timeline's own time, from the notes PiPrompter leaves in the shoot folder. The words are spelt as in the script wherever what was heard is the same (`internal/shoots/spelling.go`), and a timeline with others inside it, such as a whole project's, is read all the way down (`internal/hub/premiere_nested.go`). Nothing is sent away to be transcribed.
- `premiere_listen` is for footage with no such notes: PiPrompter's speech recogniser listens to one sound track's files on this computer, and what it hears is kept in `heard` in the shared folder. It needs a PiPrompter that can (`hear.file` in its manifest). It hears English only. It uses PiPrompter's accurate engine if that has been downloaded on this computer, and otherwise the quick one, which has no punctuation and gets some words wrong. It never uses the online one.
- `premiere_open_edit` does what the **Open in Premiere** button does (`internal/hub/premiere_open.go`). It can bring the edit into the project that is open instead, and if that one isn't part of the same Studio project, it has to ask the person first. `premiere_project` lists the edits Studio has made. The empty project files come from AnySync (`internal/premiere/projectfile.go`). The subtitles come in with it (`internal/hub/premiere_captions.go`): each timeline with words gets a subtitle track in its own time, except where those of a timeline inside it show already, as in a whole project's. Their .srt files go in a `Subtitles` folder beside the Premiere project. **Open the edit** on Home does the same for one shoot's own project, as long as nobody has saved it since AnySync made it, and leaves the saving to the person. This hasn't been tried in a real Premiere yet.
- `premiere_open_sync` opens what AnySync made of a shoot, or of any folder of footage, that is in no Studio project (`internal/hub/premiere_synced.go`). AnySync leaves an empty Premiere project in the footage's folder and its timelines in an XML file, so the timelines are brought in when the project is empty, and the project is saved only if nobody had anything in it. If it has timelines from before the newest sync, it is opened as it is, and the newest ones come in beside them only when asked for. With several days' files in one folder it asks which one. This hasn't been tried in a real Premiere yet.
- `premiere_clips` reads every clip on a timeline at once, by Premiere's own track names (V1, A1): times, links, levels, how the picture is scaled and placed, and the stretches with no picture. `premiere_files` lists what is in the project. `premiere_change` places, moves, trims and removes single clips, sets their level, switches them off and on, names tracks and takes the empty ones away, up to 60 changes in a call (`internal/hub/premiere_clips.go`). The whole list is tried on paper first, so one with a mistake in it changes nothing, and nothing is written over. Clips with fades or transitions can be removed but not moved or trimmed. Trimming needs PiPrompter on the same computer, for its ffprobe. `premiere_add_files` brings files on this computer into a folder in the project, and `premiere_save` backs the project up and saves it, after a yes. None of these has been tried in a real Premiere yet.
- `premiere_show_timeline` puts a timeline on screen.
- `premiere_cut` keeps or removes pieces on every track at once and closes the gaps.
- `premiere_templates` lists the graphics templates with words in them on this computer: the ones that come with Premiere and the ones installed in it (`Adobe/Common/Motion Graphics Templates`). `premiere_template` puts one above the pictures with the AI's words in it.
- `premiere_look` shows the AI still pictures from its copy, so it can check what a graphic covers. They are made by Premiere, shrunk, sent to the connected AI and deleted. It hasn't been tried in a real Premiere yet.
- `premiere_title` adds a title above the pictures, `premiere_sound` sets a sound track's level or switches it off, or sets one clip's level and fades, and `premiere_subtitles` adds a subtitle track from what is said, or puts each subtitle on as a graphic in the design of a template. Premiere has no way for a program to set the look of its own subtitle track: the person does that, under Properties.
- `premiere_add_sounds` puts sounds and music from `find_sounds` on the timeline, each with its own level, length and fades, on sound tracks of their own (`internal/hub/premiere_sounds.go`). `premiere_transition` puts a dissolve, or a dip to black or white, at a cut. Both go through a part of Premiere that Adobe doesn't document for the fades and transitions, and neither has been tried in a real Premiere yet.
- `premiere_short` makes a short: a copy of the AI's copy, cut to the pieces it chose and reframed to 1080x1920 by Premiere. `premiere_xml` saves a timeline as an XML. `editor_status`, `editor_start`, `editor_progress`, `editor_add_video`, `editor_change_video` and `editor_post` are for the Editor page. None of these can approve a post, make a file or upload one.
- After a change that fails, nothing more is changed until the person has looked at the timeline and pressed Yes in Studio (`premiere_carry_on`).

Studio tells that program to load the few dozen tools it uses and no more, and takes away anything that would let it report on itself or send media away.

The AI has to be connected to Studio on the computer Premiere is on. `python packaging/premiere.py` makes both parts for Windows, with Node.js and the panel signed, which `packaging/try_premiere.mjs` tries. The program and the panel pass requests through `.gorillagear-premiere` in the person's home folder. To check it all (needs Node and Playwright): `node internal/hub/premiere.test.mjs /tmp/hub <premiere-pro-mcp, built>`.

Another part of the suite can add tools: see `tools` in `internal/hub/tools.go`. Anything that can't be undone returns `wait` instead of doing it.

Made by GORILLAGEAR, built with Claude. MIT licence, see [LICENSE](LICENSE) and [NOTICE.md](NOTICE.md).
