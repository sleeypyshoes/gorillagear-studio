// The room on Studio's Room page: the furniture is from the room builder, and the lights, cameras and people in it are the real ones, where
// Multicam has them (its web/room3d.js, which shows this page in a frame). Pressing one or moving it is told to Multicam, which does the rest.
import { THREE, hook, state, three, piece, adopt, free, roomOf, need, lights, setView, settle, draw, top, asset, look as through, solidly } from "./sandbox.js";

const $ = (id) => document.getElementById(id);
function el(tag, more = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(more)) if (k.startsWith("on")) e.addEventListener(k.slice(2), v); else if (v != null && v !== false) e.setAttribute(k, v === true ? "" : v);
  e.append(...kids.flat().filter((x) => x != null && x !== false));
  return e;
}
const STUDIO = document.documentElement.dataset.studio;
const parts = new Map(), ids = new Map();   // a real thing's id -> its piece's id in the room, and back
const guesses = new Map();   // a real thing's id -> a faint piece where an AI thinks it stands, from what the cameras show
const plans = new Map();   // the set-up's own lights, cameras and people: what the plan calls each -> its piece, with what stands there really left out
let hinted = "", hints = [];
let boss = "", told = null, model = null, rooms = null, choosing = false, again = 0, whole = null, shotOf = "", down = false, waits = false, note = "";

// Multicam is this machine too, on a port of its own. The first message that fits says which, and only it is answered.
const say = (m) => window.parent.postMessage({ ...m }, boss || "*");
addEventListener("message", (e) => {
  if (e.source !== window.parent || !e.data || new URL(e.origin).hostname !== location.hostname) return;
  if (e.data.type === "room3d-save" && boss === e.origin) { asShot(); return; }
  if (e.data.type !== "room3d") return;
  boss = e.origin;
  told = e.data;
  show().then(() => { if (told.shots) shots(told.shots); else shotOf = ""; });
});

// ---------- which room ----------
async function look() {
  const got = await (await fetch("/api/rooms", { cache: "no-store" })).json();
  const usable = (r) => r && r.room && Array.isArray(r.pieces);
  rooms = [...(usable(got.now?.room) && got.now.room.pieces.length ? [{ id: "now", name: "The room open in the builder", room: got.now.room }] : []),
    ...(got.setups || []).filter((s) => usable(s.room)).map((s) => ({ id: s.id, name: s.name, room: s.room }))];
}
async function open(id) {
  if (id === "studio") return (await fetch(asset("studio/studio.json"))).json();
  await look();
  return rooms.find((r) => r.id === id)?.room;
}
function plan(o) {
  const r = roomOf(o.room), line = r.outline || [[0, 0], [r.w, 0], [r.w, r.d], [0, r.d]], at = "http://www.w3.org/2000/svg", svg = document.createElementNS(at, "svg");
  svg.setAttribute("viewBox", `-0.2 -0.2 ${r.w + 0.4} ${r.d + 0.4}`);
  svg.setAttribute("aria-hidden", "true");
  const add = (tag, more) => { const s = document.createElementNS(at, tag); for (const k in more) s.setAttribute(k, more[k]); svg.append(s); };
  add("polygon", { points: line.map((p) => p.join()).join(" "), style: "fill:var(--raised);stroke:var(--line);stroke-width:.08" });
  for (const p of o.pieces) if (!free(p) && p.z < 1 && p.h > 0.06 && [p.x, p.y, p.w, p.d].every(Number.isFinite)) add("rect", { x: p.x - p.w / 2, y: p.y - p.d / 2, width: p.w, height: p.d, transform: `rotate(${Number(p.turn) || 0} ${p.x} ${p.y})`, style: "fill:var(--raised-2)" });
  return svg;
}
function pick(id, name, o) {
  const r = roomOf(o.room);
  choosing = false;
  say({ type: "room3d-pick", model: id, name: id === "now" ? "" : name, w: r.w, d: r.d, h: r.h });
}
/** The builder is a page in place of all of Studio, so not while anything records or a script runs. */
async function build() {
  const busy = await fetch("/api/state", { cache: "no-store" }).then((r) => r.json()).then((s) => (s.apps || []).some((a) => (a.busy || []).length)).catch(() => true);
  if (busy) { $("why").textContent = "Studio is recording or reading a script. Open the builder when it's done."; return; }
  window.open(`/room/${new URLSearchParams(location.search).get("hire") === "0" ? "?hire=0" : ""}`, "_top");
}
function chooser() {
  const r = told.room, builder = (says) => el("button", { type: "button", class: "main", onclick: build }, says), map = el("button", { type: "button", onclick: () => say({ type: "room3d-map" }) }, "Just use the map for now");
  const why = el("p", { id: "why", role: "status" });
  const card = (id, name, o) => { const s = roomOf(o.room); return el("button", { type: "button", "aria-pressed": String(r.model === id), onclick: () => pick(id, name, o) }, plan(o), el("b", {}, name), el("small", {}, `${s.w} by ${s.d} m`)); };
  const example = STUDIO && el("button", { type: "button", onclick: async () => pick("studio", STUDIO, await open("studio")) }, `I'm in ${STUDIO}`);
  if (!rooms.length) {
    const step = (n, title, text) => el("li", {}, el("b", {}, n), el("div", {}, el("h3", {}, title), el("p", {}, text)));
    return el("div", {}, el("h2", { class: "j" }, "Build your room first"),
      el("p", {}, "This page can show your real lights and cameras inside a 3D model of the room you film in. You make that model in the 3D room builder, and then it appears here."),
      why, el("div", { class: "buttons" }, builder("Open the 3D room builder"), map, example),
      el("ol", {}, step("1", "Build it", "In the 3D room builder, set the room's size and add the furniture."), step("2", "Come back here", "Pick the room, and your real lights and cameras are in it."), step("3", "Use it", "Drag each to where it really stands. Press a light to change the real one.")));
  }
  return el("div", {}, el("h2", { class: "j" }, "Which room are you in?"), el("p", {}, "These are from your 3D room builder. Your lights and cameras stay as they are."),
    el("div", { class: "rooms" }, rooms.map((o) => card(o.id, o.name, o.room))), why,
    el("div", { class: "buttons" }, r.model && el("button", { type: "button", onclick: () => { choosing = false; show(); } }, "Back to the room"), builder("Build or change a room"), example, map));
}

// ---------- the room, and what is really in it ----------
const LAMPS = { softbox: "softbox", light: "cob", ceiling: "cob", lamp: "tube" };
function pieceOf(t) {
  // Turned 0 looks at the back wall in Multicam, and away from it here
  const at = { id: parts.get(t.id) || 0, name: t.name, x: t.x, y: t.y, turn: t.yaw + 180 };
  if (t.kind === "light") return piece("light", { ...at, h: t.z, tilt: t.tilt, type: LAMPS[t.pic] || "cob", stand: t.pic === "ceiling" ? "ceiling" : "floor", spread: t.spread, on: t.on, power: t.power, colour: t.colour });
  if (t.kind === "camera") return piece("camera", { ...at, h: t.z, tilt: t.tilt, lens: 18 / Math.tan(t.spread * Math.PI / 360) });
  if (t.kind === "strip") return piece("led strip", { ...at, z: t.z, w: t.len, on: t.on, power: t.power, colour: t.colour || undefined });
  if (t.kind === "blind") return piece("window", { ...at, z: Math.max(0, t.z - 0.55), w: t.len, colour: t.on ? "#dbe9ff" : "#4a4658" });
  return piece("person", at);
}
hook.real = (p) => { const t = told?.things.find((x) => x.id === ids.get(p.id)); return !!t && t.kind !== "blind" && t.kind !== "strip"; };
// Moved, turned, raised, tilted or zoomed here, as in the builder: Multicam is told what changed, and keeps it. Nothing real moves by it.
const was = new Map(), sent = new Map();   // how each piece was when Multicam last said, and what it was told since that may not have come back yet
const snap = (p) => ({ x: p.x, y: p.y, h: p.h, turn: p.turn, tilt: p.tilt || 0, lens: p.lens });
const round = (v, to = 100) => Math.round(v * to) / to;
let later = 0;
function tellMoves() {
  clearTimeout(later); later = 0;
  for (const t of told?.things || []) {
    const p = state.pieces.find((q) => q.id === parts.get(t.id)), b = was.get(t.id), m = {};
    if (!p || !b || !hook.real(p)) continue;
    if (p.x !== b.x || p.y !== b.y) { m.x = round(p.x); m.y = round(p.y); }
    if (p.turn !== b.turn) m.yaw = Math.round(((p.turn - 180) % 360 + 360) % 360);
    if (t.kind !== "person" && p.h !== b.h) m.z = round(Math.max(0, t.z + p.h - b.h));
    if (t.kind !== "person" && (p.tilt || 0) !== b.tilt) m.tilt = Math.round(p.tilt || 0);
    if (t.kind === "camera" && p.lens !== b.lens) m.spread = round(Math.min(170, Math.max(5, 360 / Math.PI * Math.atan(18 / p.lens))), 10);
    if (!Object.keys(m).length) continue;
    Object.assign(t, m); was.set(t.id, snap(p)); sent.set(t.id, { vals: { ...sent.get(t.id)?.vals, ...m }, at: performance.now() });
    say({ type: "room3d-move", id: t.id, ...m });
    setTimeout(show, 1300);   // if it couldn't be kept, it goes back to where Multicam has it
  }
}
hook.changed = () => { clearTimeout(later); later = setTimeout(tellMoves, 200); status(); };
hook.letGo = (p, slidTo) => {
  const id = ids.get(p.id);
  if (id && slidTo) { tellMoves(); if (told.open !== id) say({ type: "room3d-press", id }); } else if (id) say({ type: "room3d-press", id });
  setTimeout(show, 0);   // what was told while it was held
};
function furnish(o, id) {
  state.room = roomOf(o.room); whole = o;
  // The builder's own lights, cameras and people are a plan. Drawn once with everything in it, unseen, they sit and point as they do there
  state.pieces = [];
  for (const q of o.pieces.slice(0, 80)) if (q && typeof q === "object") state.pieces.push(adopt(piece(q.kind, q)));
  state.sel = -1; draw(); planOf(state.pieces.filter(free));
  // What stands here is what is really there, so its LEDs are off too
  state.pieces = state.pieces.filter((p) => !free(p)).map((p) => piece(p.kind, { ...p, on: false, led: "none" }));
  parts.clear(); ids.clear(); guesses.clear(); hinted = "";
  state.sel = -1; state.dim = 55; state.zoom = 1.2;
  if (id === "studio") state.angle = Math.PI * 5 / 4;
  model = id;
  lights(); setView("angle");
}
/** The plan, told to Multicam in its own terms: it says which real thing is which, and which are not there yet. */
function planOf(some) {
  plans.clear(); shotOf = "";
  const pieces = some.map((p) => {
    let key = `${p.kind}:${p.name}`;
    for (let n = 2; plans.has(key); n++) key = `${p.kind}:${p.name} ${n}`;
    plans.set(key, { ...p, at: 0, on: false });
    const cam = p.kind === "camera", lamp = p.kind === "light", kit = lamp && { softbox: "a softbox", tube: "a tube light" }[p.type];
    return { key, name: p.name, kind: p.kind, on: p.on, power: p.power, colour: lamp ? p.colour : "", hire: p.hire || "", x: p.x, y: p.y, z: p.z + p.h, yaw: Math.round(p.turn + 180) % 360, tilt: Math.round(p.tilt || 0),
      spread: Math.round(cam ? Math.min(170, 360 / Math.PI * Math.atan(18 / p.lens)) : p.spread || 60), pic: !lamp ? "" : p.stand === "ceiling" ? "ceiling" : p.type === "softbox" ? "softbox" : p.type === "tube" ? "lamp" : "light",
      says: cam ? `${p.lens} mm lens${p.mount && p.mount !== "tripod" ? `, on a ${p.mount}` : ""}` : lamp ? `${kit ? `Planned as ${kit}, ` : "Planned "}${p.on ? `at ${p.power}%` : "off"}` : "" };
  });
  say({ type: "room3d-plan", pieces });
}
/** What a camera of the plan would see, with everything in the plan there and lit. Drawn in between two frames, so nobody sees the room change. */
async function shots(key) {
  const p = plans.get(key), full = `${model} ${key}`;
  if (!three || !whole || !p || state.hand || shotOf === full) return;
  shotOf = full;
  const { renderer, scene, eye, nodes } = three, was = [state.pieces, state.sel, state.dim], out = document.createElement("canvas"), C = renderer.domElement;
  const w = Math.min(C.width, 640), h = Math.min(C.height, Math.round(w * 9 / 16)), k = renderer.getPixelRatio();
  try {
    state.pieces = []; state.sel = -1; state.dim = Number(whole.dim) || 60;
    for (const q of whole.pieces.slice(0, 80)) if (q && typeof q === "object") state.pieces.push(adopt(piece(q.kind, q)));
    lights(); draw();
    const cam = state.pieces.filter(free).find((q) => q.kind === "camera" && q.name === p.name && q.x === p.x && q.y === p.y);
    if (!cam) return;
    through(cam); nodes.get(cam.id).visible = false; solidly(true);
    renderer.setScissorTest(true); renderer.setViewport(0, 0, w / k, h / k); renderer.setScissor(0, 0, w / k, h / k);
    renderer.render(scene, eye);
    out.width = 640; out.height = 360;
    out.getContext("2d").drawImage(C, 0, C.height - h, w, h, 0, 0, 640, 360);
  } finally {
    solidly(false);
    [state.pieces, state.sel, state.dim] = was;
    lights(); draw();
  }
  say({ type: "room3d-shot", key, picture: await createImageBitmap(out) });
  // For an AI, which can't draw it (planned_shot in internal/hub/room_plan.go). Nothing here waits for it
  fetch("/api/rooms/shots", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model, key, picture: out.toDataURL("image/jpeg", 0.85) }) }).catch(() => {});
}
const FAINT = 0.32;
/** What is only planned is see-through. A piece that was built again needs it again. */
function pale() {
  for (const p of [...plans.values(), ...guesses.values()]) {
    const g = three.nodes.get(p.id);
    if (!g?.userData.mats || g.userData.pale) continue;
    g.userData.pale = true;
    for (const k of g.userData.mats) { k.m = Object.assign(k.m, { transparent: true, opacity: Math.min(FAINT, k.opacity), depthWrite: false, needsUpdate: true }); k.opacity = k.m.opacity; k.transparent = true; }
  }
}
async function show() {
  if (!told || state.hand || down) { waits = true; return; }
  waits = false;
  if (later) tellMoves();   // what was changed here a moment ago is told first, or what is drawn now would undo it
  const id = told.room.model, turn = ++again;
  if (id && id !== model && !choosing) {
    let o = null;
    try { o = await open(id); if (o) await need(o.pieces); } catch (e) { if (turn === again) { model = null; paper(el("div", {}, el("h2", { class: "j" }, "The 3D room couldn't be loaded"), el("div", { class: "buttons" }, el("button", { type: "button", class: "main", onclick: show }, "Try again")))); } return; }
    if (turn !== again) return;
    if (o) furnish(o, id); else choosing = true;   // it was deleted in the builder
  }
  if (!id || choosing) {
    if (!rooms || choosing) { try { await look(); } catch (e) { rooms ||= []; } }
    if (turn === again) paper(chooser());
    return;
  }
  paper(null);
  const there = new Set(told.things.map((t) => t.id));
  state.pieces = state.pieces.filter((p) => !ids.has(p.id) || there.has(ids.get(p.id)));
  for (const [t, p] of parts) if (!there.has(t)) { parts.delete(t); ids.delete(p); }
  for (const t of told.things) {
    const mine = sent.get(t.id);   // what was told a moment ago may be older than what was done here
    if (mine && performance.now() - mine.at < 1200) Object.assign(t, mine.vals); else sent.delete(t.id);
    const p = pieceOf(t), old = state.pieces.findIndex((q) => q.id === p.id && p.id);
    if (old < 0) { state.pieces.push(p); adopt(p); parts.set(t.id, p.id); ids.set(p.id, t.id); } else state.pieces[old] = p;
    settle(p, true);
    was.set(t.id, snap(p));
  }
  const faint = new Set(told.faint || []);
  for (const [key, p] of plans) {
    const at = state.pieces.indexOf(p);
    if (faint.has(key) && at < 0) { p.id = 0; state.pieces.push(p); adopt(p); } else if (!faint.has(key) && at >= 0) state.pieces.splice(at, 1);
  }
  const cam = state.view === "cam" && state.pieces.findIndex((p) => p.id === state.live);
  state.sel = cam !== false && cam >= 0 ? cam : state.pieces.findIndex((p) => p.id === parts.get(told.open) && p.id);
  if (state.pieces[state.sel]?.kind === "camera") state.live = state.pieces[state.sel].id;
  hinted = ""; guess();   // against where things are now
  draw(); chips();
}

// ---------- what lies over it ----------
const over = $("view").appendChild(el("div", { class: "shoot" })), sheet = el("div", { class: "choose", hidden: true }), names = el("div", {});
const where = el("button", { type: "button", class: "where", title: "Choose another room", onclick: () => { choosing = true; show(); } });
const says = el("p", { class: "says" });
over.append(names, where, says, sheet);
function paper(what) { sheet.hidden = !what; if (what) sheet.replaceChildren(what); for (const e of [names, where, says, $("cube-box")]) e.hidden = !!what; }
const metres = (v) => `${v.toFixed(2)} m`;
/** The line at the bottom: what was just said, else how the chosen one stands, else what to do. */
function status() {
  if (!told) return;
  const waiting = told.things.filter((t) => !t.placed).length, p = state.pieces[state.sel], t = p && told.things.find((x) => x.id === ids.get(p.id));
  const how = t && hook.real(p) && (t.kind === "person" ? `${t.name}. Drag to move, the round arrows turn.`
    : `${t.name}: ${metres(t.z + p.h - (was.get(t.id)?.h ?? p.h))} high, ${!Math.round(p.tilt || 0) ? "level" : `tilted ${Math.abs(Math.round(p.tilt))}° ${p.tilt > 0 ? "up" : "down"}`}${t.kind === "camera" ? `, ${Math.round(p.lens)} mm` : ""}. Tell Studio where the real one is: nothing real moves.`);
  const text = note || how || (guesses.size ? `Your copilot thinks ${guesses.size === 1 ? "one thing stands" : `${guesses.size} things stand`} elsewhere. Faint is where. Take or leave each.` : "") || (told.planning ? (told.faint.length ? "What is faint is your plan. Put the real one there, then press It's there." : "Everything in your plan is in the room. Drag anything that has moved.") : waiting ? `${waiting === 1 ? "1 thing isn't" : `${waiting} things aren't`} placed yet. Drag each to where it really stands.` : "Press a light to change the real one. Drag anything that has moved.");
  if (says.textContent !== text) says.textContent = text;
}
function chips() {
  where.textContent = `${told.room.name} ▾`;
  status();
  const on = document.activeElement?.dataset?.id;
  names.replaceChildren(...told.things.map((t) => { const dot = t.kind === "person" || t.kind === "camera" ? null : el("i"); if (dot && t.on) dot.style.background = t.colour;
    return el("button", { type: "button", class: `chip${t.placed ? "" : " unplaced"}`, "data-id": t.id, "aria-pressed": String(t.id === told.open), onclick: () => { if (!slid) say({ type: "room3d-press", id: t.id }); }, onpointerdown: (e) => slide(e, t.id) }, dot, t.name); }));
  names.append(...(told.faint || []).filter((key) => plans.has(key)).map((key) => el("button", { type: "button", class: "chip faint", "data-plan": key, title: "Planned", onclick: () => say({ type: "room3d-faint", key }) }, plans.get(key).name)));
  hook.after();   // in their places at once: a press before the next frame would miss them
  if (on) [...names.children].find((b) => b.dataset.id === on)?.focus();
}
const spot = new THREE.Vector3(), ray = new THREE.Raycaster(), floor = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
let slid = false;   // the click that comes after a drag is not a press
/** A name moves what it belongs to: easier to take hold of than a thin stand. */
function slide(e, id) {
  const p = state.pieces.find((q) => q.id === parts.get(id)), t = told.things.find((x) => x.id === id), chip = e.currentTarget, box = $("view").getBoundingClientRect();
  if (e.button || !p || t.kind === "strip" || t.kind === "blind") return;
  const at = (m) => { ray.setFromCamera(new THREE.Vector2((m.clientX - box.left) / box.width * 2 - 1, 1 - (m.clientY - box.top) / box.height * 2), three.camera); return ray.ray.intersectPlane(floor, new THREE.Vector3()); };
  const from = at(e), x = p.x, y = p.y, stop = new AbortController(), on = (type, f) => chip.addEventListener(type, f, { signal: stop.signal });
  slid = false;
  if (!from) return;
  chip.setPointerCapture(e.pointerId);
  state.hand = p.id;
  on("pointermove", (m) => {
    const to = at(m);
    if (!to || !slid && Math.hypot(m.clientX - e.clientX, m.clientY - e.clientY) < 5) return;
    slid = true;
    p.x = Math.min(state.room.w, Math.max(0, x + to.x - from.x)); p.y = Math.min(state.room.d, Math.max(0, y + to.z - from.z));
    draw();
  });
  const end = (m) => { stop.abort(); state.hand = 0; if (slid && m.type === "pointerup") tellMoves(); setTimeout(show, 50); };   // after the click, which needs the name that is there now
  on("pointerup", end); on("pointercancel", end);
}
// ---------- the builder's own handles, for what is real ----------
const chosen = () => { const p = state.pieces[state.sel]; return p && hook.real(p) ? p : null; };
const liveCam = () => (state.view === "cam" ? state.pieces.find((p) => p.id === state.live && p.kind === "camera" && hook.real(p)) : null);
/** One small change to the chosen piece, or to the camera being looked through. */
function nudge(f) {
  const p = liveCam() || chosen();
  if (!p) return;
  f(p); p.at = 0;
  draw(); hook.changed();
}
const within = (v, lo, hi) => Math.min(hi, Math.max(lo, v));
const raise = (by) => nudge((p) => { if (p.kind !== "person") p.h = within(p.h + by, 0.1, state.room.h); });
const tilt = (by) => nudge((p) => { if (p.kind !== "person") p.tilt = within((p.tilt || 0) + by, -90, 60); });
const turn = (by) => nudge((p) => { p.turn = ((p.turn + by) % 360 + 360) % 360; });
/** Forwards and sideways as the screen has them: through a camera that is the way it looks, else the way the room is seen. */
function step(fwd, side, by = 0.05) {
  nudge((p) => {
    const a = p.turn * Math.PI / 180, d = three.camera.getWorldDirection(new THREE.Vector3()), far = Math.hypot(d.x, d.z);
    const f = liveCam() ? [-Math.sin(a), Math.cos(a)] : far > 0.05 ? [d.x / far, d.z / far] : [0, -1];
    p.x = within(p.x + (f[0] * fwd - f[1] * side) * by, 0, state.room.w); p.y = within(p.y + (f[1] * fwd + f[0] * side) * by, 0, state.room.d);
  });
}
function peer(p) {
  if (p) { state.live = p.id; state.sel = state.pieces.indexOf(p); setView("cam"); } else if (state.view === "cam") setView(state.back === "cam" ? "angle" : state.back);
  draw(); status();
}
function lockIn() {
  const p = liveCam(), t = p && told.things.find((x) => x.id === ids.get(p.id));
  tellMoves(); peer(null);
  if (t) tell(`${t.name} is kept as you saw it. Set the real one up to match.`);
}
let quiet = 0;
function tell(text, ms = 6000) { note = text; clearTimeout(quiet); if (text) quiet = setTimeout(() => { note = ""; status(); }, ms); status(); }
hook.tell = (text) => { if (state.aiming || !text) tell(text, 15000); };   // only what the builder says about pointing: the rest is for building
const tool = (id, says, title, f) => el("button", { id, type: "button", title, onclick: f }, says);
$("t-right").before(tool("t-lower", "Lower", "Lower it 5 cm (F)", () => raise(-0.05)), tool("t-raise", "Raise", "Raise it 5 cm (R)", () => raise(0.05)),
  tool("t-down", "Tilt ↓", "Tilt it down (G)", () => tilt(-2)), tool("t-up", "Tilt ↑", "Tilt it up (T)", () => tilt(2)),
  tool("t-through", "Look through", "See what this camera sees, and move it from there", () => peer(chosen())));
$("t-name").addEventListener("pointerdown", (e) => { const id = ids.get(chosen()?.id); if (id) slide(e, id); });   // its name moves it, as the names of the others do
// Through a camera: move it from where it looks, with its real picture over the room's, then keep it
let mix = 50, seen = "";
const moves = [["left", "←", "Move it left (A)", 0, -1], ["fwd", "↑", "Move it forwards (W)", 1, 0], ["back", "↓", "Move it back (S)", -1, 0], ["right", "→", "Move it right (D)", 0, 1]];
const real = el("input", { type: "range", min: 0, max: 100, value: mix, "aria-label": "How much of the real picture shows", oninput: (e) => { mix = Number(e.target.value); seen = ""; } });
const realRow = el("label", { class: "mix" }, el("span", {}, "Real picture"), real), noReal = el("span", { class: "mix" }, "No live picture from this camera.");
const looking = el("div", { class: "looking", hidden: true },
  el("div", { class: "pad", role: "group", "aria-label": "Move the camera" }, moves.map(([id, glyph, title, f, s]) => el("button", { type: "button", "data-go": id, title, "aria-label": title, onpointerdown: (e) => hold(e, () => step(f, s, 0.03)) }, glyph)),
    el("button", { type: "button", title: "Lower it (F)", onpointerdown: (e) => hold(e, () => raise(-0.02)) }, "Lower"), el("button", { type: "button", title: "Raise it (R)", onpointerdown: (e) => hold(e, () => raise(0.02)) }, "Raise")),
  realRow, noReal, el("small", {}, "Drag the picture to turn and tilt. Scroll or pinch to zoom."),
  el("button", { type: "button", class: "main", "data-key": "lock", onclick: lockIn }, "Lock it in"));
over.append(looking);
/** A button that is held keeps going. */
function hold(e, f) {
  if (e.button) return;
  f();
  const again = setInterval(f, 70), stop = () => { clearInterval(again); removeEventListener("pointerup", stop); removeEventListener("pointercancel", stop); };
  addEventListener("pointerup", stop); addEventListener("pointercancel", stop);
}
addEventListener("keydown", (e) => {
  if (e.target.closest?.("input, select, textarea") || e.ctrlKey || e.metaKey || e.altKey || !sheet.hidden || !(liveCam() || chosen())) return;
  const k = e.key.length === 1 ? e.key.toLowerCase() : e.key, fine = e.shiftKey ? 0.2 : 1;
  const does = { ArrowUp: () => step(1, 0, 0.05 * fine), w: () => step(1, 0, 0.05 * fine), ArrowDown: () => step(-1, 0, 0.05 * fine), s: () => step(-1, 0, 0.05 * fine), ArrowLeft: () => step(0, -1, 0.05 * fine), a: () => step(0, -1, 0.05 * fine),
    ArrowRight: () => step(0, 1, 0.05 * fine), d: () => step(0, 1, 0.05 * fine), q: () => turn(-5 * fine), e: () => turn(5 * fine), r: () => raise(0.05 * fine), f: () => raise(-0.05 * fine), t: () => tilt(2 * fine), g: () => tilt(-2 * fine),
    Escape: () => { if (liveCam()) lockIn(); } }[k];
  if (does) { e.preventDefault(); does(); }
});
// Nothing is drawn again under a finger: what Multicam said meanwhile waits until it lets go
three?.renderer.domElement.addEventListener("pointerdown", () => { down = true; });
for (const type of ["pointerup", "pointercancel"]) addEventListener(type, () => { if (!down) return; down = false; if (waits) setTimeout(show, 60); });
/** Multicam lays the camera's real picture over its shot here, so it is told where that is. */
function viewed() {
  const p = liveCam(), t = p && told?.things.find((x) => x.id === ids.get(p.id)), box = p && !$("shot").hidden ? $("shot").getBoundingClientRect() : null;
  const holes = box ? [looking, $("finder")].filter((e) => !e.hidden).map((e) => e.getBoundingClientRect()).map((r) => [r.left, r.top, r.width, r.height]) : [];   // the buttons stay clear of the real picture
  const now = box ? `${t.id} ${mix} ${[box.left, box.top, box.width, box.height, ...holes.flat()].map(Math.round)}` : "";
  if (looking.hidden !== !p) { looking.hidden = !p; status(); }
  if (p) { realRow.hidden = !t.live; noReal.hidden = !!t.live; }
  for (const e of [names, where, says, $("cube-box")]) e.style.visibility = p ? "hidden" : "";
  if (now === seen) return;
  seen = now;
  say({ type: "room3d-view", id: box ? t.id : "", mix: mix / 100, rect: box ? [box.left / innerWidth, box.top / innerHeight, box.width / innerWidth, box.height / innerHeight] : null,
    holes: holes.map(([x, y, w, h]) => [x / innerWidth, y / innerHeight, w / innerWidth, h / innerHeight]) });
}
hook.after = () => {
  pale(); viewed();
  // The builder's buttons sit on the chosen piece, where its name would be. Only what is real has them
  const c = chosen(), tools = $("tools"), kit = c && c.kind !== "person";
  if (!c && !tools.hidden) tools.hidden = true;
  for (const [id, on] of [["t-lower", kit], ["t-raise", kit], ["t-down", kit], ["t-up", kit], ["t-through", c?.kind === "camera"]]) if ($(id).hidden !== !on) $(id).hidden = !on;
  const v = $("view"), w = v.clientWidth, h = v.clientHeight;
  tips.style.visibility = liveCam() || !sheet.hidden ? "hidden" : "";
  for (const b of tips.children) {
    const p = guesses.get(b.dataset.id);
    if (!p) continue;
    spot.set(p.x, p.z + top(p) + 0.1, p.y).project(three.camera);
    b.style.left = `${Math.min(w - 130, Math.max(130, (spot.x + 1) / 2 * w))}px`; b.style.top = `${Math.max(90, (1 - spot.y) / 2 * h)}px`;
  }
  if (names.hidden) return;
  for (const b of names.children) {
    const p = state.pieces.find((q) => q.id === (b.dataset.plan ? plans.get(b.dataset.plan)?.id : parts.get(b.dataset.id)));
    if (!p || p === c && !tools.hidden) { b.hidden = true; continue; }
    b.hidden = false;
    spot.set(p.x, p.z + top(p) + 0.1, p.y).project(three.camera);
    const half = b.offsetWidth / 2 + 4;
    b.style.left = `${Math.min(w - half, Math.max(half, (spot.x + 1) / 2 * w))}px`; b.style.top = `${(1 - spot.y) / 2 * h}px`;
  }
};
// ---------- checked against the cameras, by an AI ----------
// An AI that may look through the cameras asks Studio for this room's own drawing from where each real camera stands (check_room in
// internal/hub/room_plan.go), holds the two together, and says where it thinks things really are. Those show faint, to take or leave.
function drawReal() {
  const { renderer, scene, eye, nodes } = three, C = renderer.domElement, w = Math.min(C.width, 640), h = Math.min(C.height, Math.round(w * 9 / 16)), k = renderer.getPixelRatio();
  const unreal = [...plans.values(), ...guesses.values()].map((p) => nodes.get(p.id)).filter((g) => g?.visible), sends = [];
  const dim = state.dim;
  state.dim = 100; lights();   // with the room's own light up: what is compared is where things are, and a dark room hides that
  for (const g of unreal) g.visible = false;
  for (const t of told.things.filter((x) => x.kind === "camera" && x.placed).slice(0, 6)) {
    const cam = state.pieces.find((p) => p.id === parts.get(t.id)), self = cam && nodes.get(cam.id), out = document.createElement("canvas");
    if (!cam) continue;
    through(cam); if (self) self.visible = false;
    renderer.setScissorTest(true); renderer.setViewport(0, 0, w / k, h / k); renderer.setScissor(0, 0, w / k, h / k);
    renderer.render(scene, eye);
    if (self) self.visible = true;
    out.width = 640; out.height = 360;
    out.getContext("2d").drawImage(C, 0, C.height - h, w, h, 0, 0, 640, 360);
    sends.push(fetch("/api/rooms/shots", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model, key: `real:${t.id}`, picture: out.toDataURL("image/jpeg", 0.85) }) }));
  }
  for (const g of unreal) g.visible = true;
  state.dim = dim; lights();
  return Promise.all(sends);
}
const tips = el("div", { class: "tips" });
over.append(tips);
function done(id, take) {
  const g = hints.find((x) => x.thing === id);
  if (take && g) say({ type: "room3d-move", id, ...Object.fromEntries(["x", "y", "z", "yaw", "tilt"].filter((k) => Number.isFinite(g[k])).map((k) => [k, g[k]])) });
  hints = hints.filter((x) => x.thing !== id); guess();
  fetch("/api/rooms/wanted", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ done: id }) }).catch(() => {});
}
/** The faint pieces and their cards, as the hints are now. */
function guess() {
  const key = JSON.stringify(hints);
  if (key === hinted || !told || !model) return;
  hinted = key;
  state.pieces = state.pieces.filter((p) => ![...guesses.values()].includes(p));
  guesses.clear();
  const cards = [];
  for (const g of hints) {
    const t = told.things.find((x) => x.id === g.thing), now = t && state.pieces.find((p) => p.id === parts.get(t.id));
    if (!now || !hook.real(now)) continue;
    const p = piece(now.kind, { ...now, id: 0, at: 0, on: false, x: g.x ?? now.x, y: g.y ?? now.y, ...(Number.isFinite(g.z) && t.kind !== "person" ? { h: Math.max(0.1, now.h + g.z - t.z) } : {}),
      ...(Number.isFinite(g.yaw) ? { turn: g.yaw + 180 } : {}), ...(Number.isFinite(g.tilt) && t.kind !== "person" ? { tilt: g.tilt } : {}) });
    state.pieces.push(adopt(p)); guesses.set(t.id, p);
    const far = Math.hypot(p.x - now.x, p.y - now.y);
    cards.push(el("div", { class: "tip", "data-id": t.id }, el("b", {}, `${t.name}: ${far >= 0.05 ? `about ${far < 1 ? `${Math.round(far * 100)} cm` : `${far.toFixed(1)} m`} from where the room has it?` : "turned or raised like this?"}`), g.why ? el("small", {}, g.why) : null,
      el("span", {}, el("button", { type: "button", class: "main", "data-key": "take", onclick: () => done(t.id, true) }, "Move it here"), el("button", { type: "button", "data-key": "leave", onclick: () => done(t.id, false) }, "No"))));
  }
  tips.replaceChildren(...cards);
  draw(); status();
}
let drew = 0, asking = false;
setInterval(async () => {
  if (document.hidden || asking || !told || !model || !sheet.hidden || !three) return;
  asking = true;
  try {
    const got = await (await fetch("/api/rooms/wanted", { cache: "no-store" })).json();
    hints = Array.isArray(got.hints) ? got.hints : [];
    if (!state.hand && !down) guess();
    if (got.draw > drew && !state.hand && !down) {
      await drawReal(); drew = got.draw;
      await fetch("/api/rooms/wanted", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ drawn: got.draw }) });
    }
  } catch (e) { /* Studio is busy: the next one asks again */ }
  asking = false;
}, 2000);
/** The room as it really stood, kept as a set-up of its own. The plan it came from stays as it was made. */
async function asShot() {
  if (!whole || !told || !model) return;
  const kit = ["camera", "light", "person"], real = told.things.filter((t) => kit.includes(t.kind) && t.placed).map((t) => {
    const p = state.pieces.find((q) => q.id === parts.get(t.id)), plan = plans.get(told.match?.[t.id]);
    if (!p) return null;
    const now = { id: 0, at: 0, x: p.x, y: p.y, z: p.z, turn: p.turn, ...(t.kind === "person" ? {} : { h: p.h, tilt: p.tilt || 0 }), ...(t.kind === "camera" ? { lens: Math.round(p.lens) } : {}),
      ...(t.kind === "light" ? { on: t.on, power: t.power || plan?.power, colour: t.colour || plan?.colour } : {}) };
    return plan ? { ...plan, ...now } : { ...p, ...now, name: t.name };
  }).filter(Boolean);
  const day = new Date(), name = `${told.room.name}, as shot ${day.getDate()} ${day.toLocaleString("en-GB", { month: "short" })}`.slice(0, 60);
  const id = `shot${model.replace(/[^a-z0-9]/g, "").slice(0, 24)}${day.toISOString().slice(0, 10).replace(/-/g, "")}`;
  const room = { ...whole, id, name, pieces: [...whole.pieces.filter((q) => q && !kit.includes(q.kind)), ...real] };
  const ok = await fetch(`/api/rooms/setups/${id}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name, room }) }).then((r) => r.ok).catch(() => false);
  say({ type: "room3d-saved", name: ok ? name : "" });
}
// The room may have been changed in the builder meanwhile, on another device
document.addEventListener("visibilitychange", () => { if (!document.hidden) { model = rooms = null; show(); } });
paper(el("div", {}, el("p", {}, "Opening the room.")));
say({ type: "room3d-ready" });
