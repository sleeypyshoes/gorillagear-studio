// "Show me how": GORILLAGEAR's gorilla walks you through the room, one thing at a time, in a box of typed words.
// You do each thing yourself, and it moves on when it sees that you have.

const PICS = (path) => `gorilla/${path}.png`;
// How it holds itself: the pictures in turn, and one with its eyes shut.
const POSES = {
  wave: { frames: ["wave-1", "wave-2", "wave-1", "wave-3"], blink: "wave-blink" },
  right: { frames: ["look-right"], blink: "look-blink" }, down: { frames: ["look-down"], blink: "look-blink" }, left: { frames: ["look-left"], blink: "look-blink" },
  thumb: { frames: ["thumb"], blink: "thumb-blink" }, think: { frames: ["think"] }, camera: { frames: ["camera"] }, bag: { frames: ["bag"], blink: "bag-blink" }, cheer: { frames: ["cheer"] },
};

// `room` is what the page lets this see and do: { fresh(), saved(), piece(), asset, sound(), cheer(), seen(), looking(), carrying(), pulling(), chosen(), pieces(), cameras(), people(), building(), hire, real, hands(), aim() }.
export function tour(room) {
  const el = (tag, cls = "", text = "") => { const e = document.createElement(tag); e.className = cls; e.textContent = text; return e; };
  const still = matchMedia("(prefers-reduced-motion:reduce)");
  const box = el("section", "guide"), pic = el("img", "gorilla"), talk = el("div", "talk"), name = el("b", "who", "Gorilla"), line = el("p", "line"), whole = el("p", "whole"), row = el("div", "row"), count = el("span", "count");
  box.id = "guide"; box.hidden = true; box.setAttribute("aria-label", "Show me how"); pic.alt = ""; line.setAttribute("aria-hidden", "true"); whole.setAttribute("aria-live", "polite");
  const next = el("button", "main"), past = el("button", "", "Skip this bit"), stop = el("button", "", "Stop");
  for (const b of [next, past, stop]) b.type = "button";
  row.append(count, stop, past, next); talk.append(name, line, whole, row); box.append(pic, talk); document.body.append(box);
  let at = -1, was = {}, typed = 0, words = "", clock = 0, tick = 0, moves = 0, lit = [], pose = POSES.wave, shown = "", frame = 0, shut = 0;

  const cam = () => room.cameras()[0], stands = (p) => p && [p.h, p.turn, p.along, p.tilt].map((v) => Math.round((v || 0) * 100)).join();
  const place = (p) => p && [p.x, p.y, p.h].map((v) => Math.round((v || 0) * 100)).join();
  // Each: what it says, how it stands, what it lights up, and when it is done. One with no `done` waits for its button.
  const light = () => room.pieces().find((p) => p.kind === "light" && !(room.carrying() && p === room.piece())), who = () => room.people()[0];
  const rack = () => room.racks().find((q) => !(room.carrying() && q === room.piece())), strip = () => room.strips()[0];
  let turnedFrom = null;
  const sofa = () => room.pieces().find((p) => (p.kind === "sofa" || p.kind === "corner sofa") && !(room.carrying() && p === room.piece()));
  const kit = () => window.roomPanels?.shown()[1], side = () => window.roomPanels?.shown()[0];
  const far = () => { const c = cam(), q = who(); return c && q ? Math.hypot(c.x - q.x, c.y - q.y) : 0; }, high = () => { const c = cam(); return c ? (c.z || 0) + (c.h || 0) : 0; };
  const keys = () => ({ pad: "The D-pad moves it, the triggers go closer and back.", touch: "Hold the buttons on the picture to move it." }[room.hands()] || `The arrow keys move it, ${room.keyOf("closer")} and ${room.keyOf("back")} go closer and back.`);
  // A whole shoot from an empty floor (Suhail, 1 Jan: "start in an empty room and start building from scratch ... the whole
  // workflow from beginning to end", with things to do, "like get this shot").
  const TOUR = [
    { pose: "wave", say: () => "Hey, welcome to the studio! I'm the gorilla. I'm the janitor here, so I've seen every shoot go right and wrong. Let's set up a whole shoot from an empty floor: someone to film, a camera, the shot, and then the light. Three minutes.", next: "Let's go", wide: true },
    { pose: "think", say: () => "There's a room in here already. I'll keep it for you as a set-up called Before the tour, and we'll start on an empty floor.", skip: () => !room.pieces().length, next: "Empty the room", act: () => room.fresh(), wide: true },
    { pose: "right", say: () => "The room has the whole screen, and the menus stay out of the way until you want one. Everything you can put in the room is in the Kit. Press Kit at the top.", light: () => ["#show-shelf"], skip: () => kit(), done: () => kit() },
    { pose: "think", say: () => (room.carrying() === "person" ? "Put them down in the middle of the floor." : "First, someone to film. Open People in the Kit and pick your mannequin."),
      light: () => (room.carrying() === "person" ? ["#view"] : ['.shelf .heads [data-lot="People"]']), open: "shelf", skip: () => !!who(), done: () => !!who() && !room.carrying() },
    { pose: "right", say: () => "They're yours to push around. Drag your mannequin to a new spot, then let go.", light: () => ["#view"], start: () => ({ at: place(who()) }), skip: () => !who(), done: (w) => place(who()) !== w.at && !room.pulling() && !room.carrying() },
    { pose: "right", say: () => (room.building() ? "This is where a rig goes together. Use the arrows to pick a lens, a camera and what it stands on. Then press Place it in the room." : "Now a camera to film them with. Press Build a rig."),
      light: () => (room.building() ? [] : [".shelf .build"]), open: "shelf", skip: () => !!cam() || room.carrying() === "camera", done: () => room.carrying() === "camera" && !room.building() },
    { pose: "right", say: () => (room.hands() === "touch" ? "Lovely. Tap the floor a few steps in front of your mannequin." : "Lovely. Move over the room and click a few steps in front of your mannequin."), light: () => ["#view"], skip: () => !room.carrying(), done: () => !room.carrying() && !!cam() },
    { pose: "camera", say: () => (room.chosen() ? "Press the target on its bar at the bottom, then click your mannequin. The camera keeps pointing at them from then on." : "A new camera points at the nearest person by itself. I've turned this one away so you can aim it yourself. Click your camera in the room."),
      light: () => (room.chosen() ? ["#t-at"] : []), start: () => { room.unaim(cam()); return {}; }, skip: () => !cam() || !who() || room.carrying(), done: () => cam()?.at === who()?.id },
    { pose: "right", say: () => `Now clear the menus away to see the whole room. Press ${room.keyOf("hide")}. It hides every menu at once, and ${room.keyOf("hide")} again brings them back. ${room.keyOf("kit")} does just the Kit.`, skip: () => !kit(), done: () => !kit() },
    { pose: "camera", say: () => "Your camera keeps pointing at your mannequin, and follows them if they move. Now frame the shot: see what the camera sees. Press Look through, down in the corner.", light: () => ["#cams .go"], skip: () => !cam() || room.looking(), done: () => room.looking() },
    { pose: "camera", say: () => `Here's your job: get me a mid shot. Eye level, about two metres back. ${keys()} Right now you're ${far().toFixed(1)} m away and ${high().toFixed(1)} m up.`,
      skip: () => !room.looking() || !who(), done: () => far() > 1.5 && far() < 2.6 && high() > 1.3 && high() < 1.8 && !room.pulling() },
    { pose: "cheer", say: () => "That's the shot! Press Back to the room when you've had a look.", light: () => ["#cams .go"], skip: () => !room.looking(), done: () => !room.looking() },
    { pose: "thumb", say: () => "Shot framed, so now the lighting. It always comes last. Open Lights in the Kit, pick one, and put it down beside the camera.", light: () => (room.carrying() ? ["#view"] : ['.shelf .heads [data-lot="Lights"]']), open: "shelf", skip: () => !!light(), done: () => !!light() && !room.carrying() },
    { pose: "right", say: () => (room.piece()?.kind === "light" ? "Same again: press the target on its bar, then click your mannequin." : "The light wants aiming too. Click your light in the room."),
      light: () => (room.piece()?.kind === "light" ? ["#t-at"] : []), skip: () => !light() || !who() || light().at === who().id, done: () => light()?.at === who()?.id },
    { pose: "think", say: () => (room.carrying() ? "Put it against the back wall." : "Lit. Now let's dress the room. Open Furniture in the Kit and pick Shelves."),
      light: () => (room.carrying() ? ["#view"] : ['.shelf .heads [data-lot="Furniture"]']), open: "shelf", skip: () => !!rack(), done: () => !!rack() && !room.carrying() },
    { pose: "right", say: () => (room.carrying() === "led strip" ? "Now click your shelves. The strip clips on to a row by itself." : "Let's light them up. Open Lights in the Kit and pick LED strip."),
      light: () => (room.carrying() === "led strip" ? ["#view"] : ['.shelf .heads [data-lot="Lights"]']), open: "shelf", skip: () => !rack() || !!strip(), done: () => !!strip() && !room.carrying() },
    { pose: "right", say: () => (room.piece() !== strip() ? "That strip can be any colour. Click the LED strip on your shelves." : !side() ? "Now press Room at the top. What you've chosen has its settings in there." : "Pick a colour for it under Colour. Brightness and on or off are in Settings on its bar."),
      light: () => (room.piece() !== strip() ? ["#view"] : !side() ? ["#show-side"] : ["#boxes"]), start: () => ({ c: strip()?.colour }), skip: () => !strip(), done: (w) => !!strip() && strip().colour !== w.c },
    { pose: "thumb", say: () => (room.filling() ? "This is the shelves close up. Drag small things from the tray on to any row, and change the rows and size here too. Press Done when you've had a play." : room.piece() && room.racks().includes(room.piece()) ? "Press Fill it on the bar at the bottom." : "One more trick. Click your shelves in the room."),
      light: () => (room.filling() ? [] : room.piece() && room.racks().includes(room.piece()) ? ["#t-dress"] : []), start: () => ({ seen: false }), skip: () => !rack(), done: (w) => { if (room.filling()) w.seen = true; return w.seen && !room.filling(); } },
    { pose: "think", say: () => (room.carrying() ? "Put it down where there's space." : "Now somewhere to sit. Open Furniture in the Kit and pick Sofa."),
      light: () => (room.carrying() ? ["#view"] : ['.shelf .heads [data-lot="Furniture"]']), open: "shelf", skip: () => !who() || !!sofa(), done: () => !!sofa() && !room.carrying() },
    { pose: "right", say: () => (room.piece() === sofa() ? "Now turn it. Press R for a quarter turn, or drag the round arrow on the floor beside it for any angle. Settings has a dial for it too." : "Click the sofa to choose it, then we'll turn it."),
      light: () => ["#view"], skip: () => !sofa(), done: () => { const s = sofa(); if (!s) return false; if (turnedFrom === null) turnedFrom = s.turn; return Math.abs((((s.turn - turnedFrom) % 360) + 540) % 360 - 180) > 1 && !room.pulling(); } },
    { pose: "right", say: () => "Now drag your mannequin on to the sofa and let go. They sit down by themselves, and S stands them up again.", light: () => ["#view"], skip: () => !who() || !sofa() || !!who().sat, done: () => !!who()?.sat && !room.pulling() },
    { pose: "think", say: () => "Everything else works the same way. Pick it from the Kit, click to put it down, drag to move it, and click it for its own bar of controls. Small things sit on tables and shelves if you drop them there.", next: "Got it", wide: true },
    { pose: "right", say: () => (side() ? "Under Set-ups, type a name for this shoot and press Save. You can come back to it any time." : "Last job: keep it. Press Room at the top."),
      light: () => (side() ? ["#set-name", "#set-save"] : ["#show-side"]), start: () => ({ n: room.saved() }), skip: () => !room.pieces().length, done: (w) => room.saved() > w.n },
    { pose: "right", say: () => (document.getElementById("gallery")?.hidden === false ? "These are whole studios you can open and change. The first, GORILLAGEAR Studio 001, is GORILLAGEAR's own studio. Opening one swaps your room, and your saved set-up brings this one back." : "You don't have to start from nothing. Example studios, at the top, is always there."), light: () => (document.getElementById("gallery")?.hidden === false ? ["#example-studio"] : ["#show-examples"]), open: "examples", skip: () => !document.getElementById("examples")?.children.length, next: "Got it", act: () => window.roomGallery?.(false) },
    { pose: "right", say: () => "Room the wrong size? Its width and depth are written on the floor's edges. Double-click one and type a new size.", light: () => ["#dim-w", "#dim-d"], next: "Got it" },
    { pose: "thumb", say: () => `Don't get on with my keys? Set your own. Press Menu, open Keys, and it's the first button there${room.pad ? ", for the keyboard and for a controller" : ""}.`, light: () => ["#show-more"], next: "Got it" },
    { pose: "think", say: () => room.real, skip: () => !room.real, next: "Good to know", wide: true },
    { pose: "cheer", say: () => "You're a natural! Example studios, at the top, has whole studios to open, and Menu has me under Show me how if you want me back.", next: "Start building", wide: true },
  ];

  let STEPS = TOUR;
  const paint = (which) => { const src = room.asset(PICS(which)); if (shown !== src) { shown = src; pic.src = src; } };
  function type() {
    if (typed >= words.length) return;
    typed = still.matches ? words.length : typed + 1; line.textContent = words.slice(0, typed);
  }
  function says(text) {
    if (text === words) return;
    // A line whose numbers change as you work (how far, how high) carries on from where it differs, and isn't typed out again.
    let same = 0; while (same < text.length && same < words.length && text[same] === words[same]) same++;
    const on = same > 40 && typed >= same;
    if (!on) room.speak();
    words = text; whole.textContent = text; typed = on ? text.length : 0; line.textContent = on ? text : ""; if (still.matches) type();
  }
  // A bright frame with the rest of the page dimmed, and a bouncing arrow, on the one thing to press. Not for the whole room.
  const spot = el("div", "guidespot"), arrow = el("div", "guidearrow"); spot.hidden = arrow.hidden = true; document.body.append(spot, arrow);
  function point() {
    const e = at < 0 ? null : lit.find((x) => x.id !== "view" && x.isConnected && (x.offsetParent !== null));
    spot.hidden = arrow.hidden = !e; if (!e) return;
    const r = e.getBoundingClientRect(), up = r.top > 90, inside = room.building() ? document.getElementById("rigbox") : document.body;
    if (spot.parentNode !== inside) inside.append(spot, arrow);
    Object.assign(spot.style, { left: `${r.left - 5}px`, top: `${r.top - 5}px`, width: `${r.width + 10}px`, height: `${r.height + 10}px` });
    arrow.classList.toggle("under", !up);
    Object.assign(arrow.style, { left: `${Math.max(6, Math.min(innerWidth - 38, r.left + r.width / 2 - 16))}px`, top: `${up ? r.top - 44 : r.bottom + 12}px` });
  }
  function lights(all) {
    const now = all.flatMap((q) => [...document.querySelectorAll(q)]).filter((e) => e.offsetParent !== null || e.id === "view");
    for (const e of lit) if (!now.includes(e)) e.classList.remove("lookhere");
    for (const e of now) if (!e.classList.contains("lookhere")) e.classList.add("lookhere");
    const fresh = now.find((e) => !lit.includes(e)); lit = now;
    return fresh;
  }
  // The rig builder covers the page and takes every click, so the gorilla goes inside it while it is open.
  function sit() {
    const inside = room.building() ? document.getElementById("rigbox") : document.body;
    if (box.parentNode !== inside) { if (inside === document.body) inside.append(box); else inside.prepend(box); }
    box.classList.toggle("inside", inside !== document.body);
  }
  function look() {
    const s = STEPS[at]; if (!s) return;
    sit();
    if (s.done?.(was)) { room.cheer(); go(at + 1); return; }
    says(s.say());
    // What it is about comes into view once, not each time it looks.
    const fresh = lights(s.light?.() || []);
    // The side panel's sections start closed: the one a step is about opens for it.
    const shut = fresh?.closest?.("details.grp:not([open])"); if (shut) shut.open = true;
    if (fresh && !room.building()) { const r = fresh.getBoundingClientRect(); const floor = innerWidth <= 820 ? box.getBoundingClientRect().top : innerHeight; if (r.top < 0 || r.bottom > floor) fresh.scrollIntoView({ block: innerWidth <= 820 ? "start" : "center", behavior: still.matches ? "auto" : "smooth" }); }
  }
  function go(n) {
    while (STEPS[n]?.skip?.()) n++;
    if (!STEPS[n]) { end(true); return; }
    at = n; moves = 0; const s = STEPS[n]; was = s.start?.() || {};
    // A menu that is put away comes out when a step needs what is in it.
    if (s.open === "shelf" && !kit() && !s.skip?.()) window.roomPanels?.set(side(), true);
    if (s.open === "examples" && !s.skip?.()) window.roomGallery?.(true);
    pose = POSES[s.pose]; frame = 0; paint(pose.frames[0]);
    next.hidden = !s.next; next.textContent = s.next || ""; past.hidden = !!s.next; stop.hidden = n === STEPS.length - 1; stop.textContent = n ? "Stop" : "No thanks";
    count.textContent = n && n < STEPS.length - 1 ? `${n} of ${STEPS.length - 2}` : "";
    box.classList.toggle("wide", !!s.wide);
    words = ""; look();
    if (s.next) next.focus({ preventScroll: true });
  }
  function end(done) { clearInterval(clock); clock = 0; at = -1; lights([]); point(); box.hidden = true; document.body.classList.remove("touring"); if (box.parentNode !== document.body) document.body.append(box); if (STEPS === TOUR) room.seen(done === true); STEPS = TOUR; }
  function beat() {
    tick++; type(); type();
    if (tick % 6 === 0) look();
    if (tick % 3 === 0) point();
    if (at < 0) return;
    if (still.matches) return;
    if (tick % 9 === 0 && pose.frames.length > 1) frame = (frame + 1) % pose.frames.length;
    if (!shut && pose.blink && tick % 97 === 0) shut = 4;
    if (shut) shut--;
    paint(shut && frame === 0 ? pose.blink : pose.frames[frame]);
  }
  function open() {
    if (at >= 0) return;
    for (const p of Object.values(POSES)) for (const f of [...p.frames, p.blink]) if (f) new Image().src = room.asset(PICS(f));
    STEPS = TOUR; box.hidden = false; document.body.classList.add("touring"); tick = 0; go(0); clock = setInterval(beat, 40);
  }
  // One line from the gorilla outside the tour: a joke for the curious. Never over the tour itself.
  function quip(text, how = "cheer") {
    if (at >= 0 || room.building()) return false;
    STEPS = [{ pose: POSES[how] ? how : "wave", say: () => text, next: "Ha!" }];
    box.hidden = false; document.body.classList.add("touring"); tick = 0; go(0); clock = setInterval(beat, 40);
    return true;
  }
  next.addEventListener("click", async () => { const n = at; await STEPS[n]?.act?.(); go(n + 1); }); past.addEventListener("click", () => go(at + 1)); stop.addEventListener("click", end);
  talk.addEventListener("click", (e) => { if (e.target.closest("button")) return; typed = words.length; line.textContent = words; });
  box.addEventListener("keydown", (e) => { if (e.key === "Escape") { end(); e.stopPropagation(); e.preventDefault(); } else if (e.key === "Enter" || e.key === " ") e.stopPropagation(); });
  return { open, end, quip, get at() { return at; } };
}
