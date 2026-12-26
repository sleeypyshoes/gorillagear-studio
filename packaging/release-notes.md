## What's new in 0.8.0

- **Projects:** a page for a video that takes several days. List its parts in order, then film them on any day and in any order.
- **Film this:** press it on a part, and what you record in PiPrompter goes into that part until you finish, or until 4 am. If the part has a script, it goes on the prompter.
- **Sort them:** recordings with no part are listed, with a guess from the name or the day you planned. You can undo each one, your footage is never touched, and no AI is used. Clips you copied in by hand, such as from an action camera, can go in too. Filming with Multicam alone doesn't show yet.
- **Ready to edit:** the parts go on one timeline, in your order, with a marked gap for anything not filmed yet. Not opened in an editing program yet.
- **Two machines, one list:** a linked Pi and laptop now keep the same projects, and either works while the other is off.
- **Subtitles:** an AI you've connected can check the subtitles AnySync makes and put words right. Your first version is kept. Not tried with a real AI chat yet.
- **Wi-Fi:** when it is marked, the top of the page says why, such as "No internet", instead of only the signal.
- **The newest apps are in it:** PiPrompter 0.24.0 and AnySync 0.18.0 let you choose what listens for the subtitles: quick, accurate or online. Only online sends your sound anywhere, and it costs money. Multicam 0.23.0 adds lights and batteries, and no longer stops answering for some seconds while its window opens on Windows.

Projects is new, and has only been tried with made-up recordings on a computer: not on a Raspberry Pi, and not with a real shoot.

GORILLAGEAR Studio is one download for the hub, PiPrompter, Multicam and AnySync. Tick the apps you want. Each one opens as a normal app, and the hub finds them, opens them and shows how your latest shoot is getting on.

You can also connect Claude, ChatGPT, Gemini or an AI on your own computer, if you want to: Settings, AI. It is off until you turn it on, and the suite never needs it.

**Windows:** download **GORILLAGEAR-Studio-Setup-0.8.0.exe** and run it. No admin rights needed. Windows may say *"Windows protected your PC"*, because it isn't code-signed: click **More info**, then **Run anyway**.

**Mac** (macOS 11 or newer): open **GORILLAGEAR-Studio-0.8.0-mac-apple.pkg** (M1 and newer) or **GORILLAGEAR-Studio-0.8.0-mac-intel.pkg**. It isn't signed by Apple: the first time, press **Done**, then **Open Anyway** in System Settings > Privacy & Security. It asks for your Mac's password. AnySync is for Apple chips only, so the Intel one is without it.

**Raspberry Pi** (64-bit Raspberry Pi OS): **GORILLAGEAR-Studio-0.8.0-pi.tar.gz** has the hub alone. Each app's own page says how to put it on a Pi. In a terminal on the Pi, `tar xf GORILLAGEAR-Studio-0.8.0-pi.tar.gz`, then `GORILLAGEAR-Studio-0.8.0-pi/install.sh`. It starts with the Pi, and it says which address to open. The same updates it, and `install.sh remove` takes it off.

On Windows and Mac, everything opens in a Google Chrome or Microsoft Edge window, except AnySync, so you need one of them. An app you have already is updated, unless yours is newer. Run the installer again to add another app. Removing the hub leaves your apps, and removing an app leaves what you made in it.

It is tested on GitHub's Windows and Mac machines: it installs, and the hub finds and opens every app. The Pi file is tested on a computer with the same kind of processor, not on a Pi. It has not been tried there with a real camera, microphone or shoot.

You don't need the two **ffmpeg-source** files: they are the source of the FFmpeg inside PiPrompter and Multicam.
