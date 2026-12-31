// "Show me how": GORILLAGEAR's gorilla walks you through the room, one thing at a time, in a box of typed words.
// You do each thing yourself, and it moves on when it sees that you have.

const PICS = (path) => `gorilla/${path}.png`;
// How it holds itself: the pictures in turn, and one with its eyes shut.
const POSES = {
  wave: { frames: ["wave-1", "wave-2", "wave-1", "wave-3"], blink: "wave-blink" },
  right: { frames: ["look-right"], blink: "look-blink" }, down: { frames: ["look-down"], blink: "look-blink" }, left: { frames: ["look-left"], blink: "look-blink" },
  thumb: { frames: ["thumb"], blink: "thumb-blink" }, think: { frames: ["think"] }, camera: { frames: ["camera"] }, bag: { frames: ["bag"], blink: "bag-blink" }, cheer: { frames: ["cheer"] },
};

// `room` is what the page lets this see and do: { asset, sound(), cheer(), seen(), looking(), carrying(), pulling(), chosen(), pieces(), cameras(), people(), building(), hire, real, hands(), aim() }.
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
  const STEPS = [
    { pose: "wave", say: () => "Hey, welcome to the studio! I'm the gorilla. Give me two minutes and I'll show you how to plan a shoot in here.", next: "Let's go", wide: true },
    { pose: "right", say: () => (room.building() ? "This is where a rig goes together. Use the arrows to pick a lens, a camera and what it stands on. Then press Place it in the room." : "First, you need a camera. Press Build a rig."),
      light: () => (room.building() ? ["#rigbox footer .main"] : [".shelf .build"]), start: () => ({ n: room.cameras().length }), done: (w) => room.carrying() === "camera" || (!room.building() && room.cameras().length > w.n) },
    { pose: "right", say: () => (room.hands() === "touch" ? "Lovely. Tap the floor where you want it to stand." : "Lovely. Move over the room and click where you want it to stand."), light: () => ["#view"], skip: () => !room.carrying(), done: () => !room.carrying() && !!cam() },
    { pose: "right", say: () => (room.chosen() ? "Press Settings on its little bar. Then pull the height up or down, or spin it round with the ring on the floor." : "Click your camera, and a little bar comes up above it."),
      light: () => ["#t-set", "#pulls", "#spin"], start: () => ({ s: room.pieces().map(stands).join("|") }), skip: () => !cam(), done: (w) => !room.pulling() && !room.carrying() && room.pieces().map(stands).join("|") !== w.s },
    { pose: "think", say: () => (room.carrying() === "person" ? "Now put them down in front of the camera." : "Now you need someone to film. Open People on the shelf and pick one."),
      light: () => (room.carrying() ? ["#view"] : ['.shelf .heads [data-lot="People"]']), skip: () => room.people().length > 0, done: () => !room.carrying() && room.people().length > 0 },
    { pose: "camera", say: () => `${was.aimed ? "I've pointed the camera at them for you. " : ""}Now press Look through, to see what the camera sees.`, light: () => ["#cams .go"], start: () => ({ aimed: room.aim() }), skip: () => !cam() || room.looking(), done: () => room.looking() },
    { pose: "right", say: () => `This is your shot. Move the camera with ${{ pad: "the D-pad", touch: "the buttons on the picture" }[room.hands()] || "the arrow keys, or the buttons on the picture"}. What isn't in focus goes soft, like a real lens.`,
      light: () => ["#drive"], start: () => ({ s: room.cameras().map(place).join("|") }), skip: () => !room.looking(), done: (w) => room.cameras().map(place).join("|") !== w.s && ++moves > 5 },
    { pose: "right", say: () => "Nice framing! Press Back to the room when you've seen enough.", light: () => ["#cams .go"], skip: () => !room.looking(), done: () => !room.looking() },
    { pose: "bag", say: () => "Lights, stands and furniture work the same way. When it looks right, Hire this set-up lists the kit you can hire from GORILLAGEAR. Pick your dates there.", light: () => ["#hire-open"], skip: () => !room.hire, next: "Got it", wide: true },
    { pose: "think", say: () => room.real, skip: () => !room.real, next: "Good to know", wide: true },
    { pose: "cheer", say: () => "That's it, you're a natural! Press Show me how at the top if you want me back.", next: "Start building", wide: true },
  ];

  const paint = (which) => { const src = room.asset(PICS(which)); if (shown !== src) { shown = src; pic.src = src; } };
  function type() {
    if (typed >= words.length) return;
    typed = still.matches ? words.length : typed + 1; line.textContent = words.slice(0, typed);
    if (typed % 3 === 1 && /\w/.test(words[typed - 1])) room.sound();
  }
  function says(text) { if (text === words) return; words = text; whole.textContent = text; typed = 0; line.textContent = ""; if (still.matches) type(); }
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
    // A panel that was put away comes back when a step points into it.
    if (fresh?.closest?.("aside") && document.body.classList.contains("no-side")) window.roomPanels?.set(true, window.roomPanels.shown()[1]);
    if (fresh?.closest?.("#shelf") && document.body.classList.contains("no-shelf")) window.roomPanels?.set(window.roomPanels.shown()[0], true);
    if (fresh && !room.building()) { const r = fresh.getBoundingClientRect(); const floor = innerWidth <= 820 ? box.getBoundingClientRect().top : innerHeight; if (r.top < 0 || r.bottom > floor) fresh.scrollIntoView({ block: innerWidth <= 820 ? "start" : "center", behavior: still.matches ? "auto" : "smooth" }); }
  }
  function go(n) {
    while (STEPS[n]?.skip?.()) n++;
    if (!STEPS[n]) { end(); return; }
    at = n; moves = 0; const s = STEPS[n]; was = s.start?.() || {};
    pose = POSES[s.pose]; frame = 0; paint(pose.frames[0]);
    next.hidden = !s.next; next.textContent = s.next || ""; past.hidden = !!s.next; stop.hidden = n === STEPS.length - 1; stop.textContent = n ? "Stop" : "No thanks";
    count.textContent = n && n < STEPS.length - 1 ? `${n} of ${STEPS.length - 2}` : "";
    box.classList.toggle("wide", !!s.wide);
    words = ""; look();
    if (s.next) next.focus({ preventScroll: true });
  }
  function end() { clearInterval(clock); clock = 0; at = -1; lights([]); box.hidden = true; if (box.parentNode !== document.body) document.body.append(box); room.seen(); }
  function beat() {
    tick++; type(); type();
    if (tick % 6 === 0) look();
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
    box.hidden = false; tick = 0; go(0); clock = setInterval(beat, 40);
  }
  next.addEventListener("click", () => go(at + 1)); past.addEventListener("click", () => go(at + 1)); stop.addEventListener("click", end);
  talk.addEventListener("click", (e) => { if (e.target.closest("button")) return; typed = words.length; line.textContent = words; });
  box.addEventListener("keydown", (e) => { if (e.key === "Escape") { end(); e.stopPropagation(); e.preventDefault(); } else if (e.key === "Enter" || e.key === " ") e.stopPropagation(); });
  return { open, end, get at() { return at; } };
}
