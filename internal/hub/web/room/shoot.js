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
const plans = new Map();   // the set-up's own lights, cameras and people: what the plan calls each -> its piece, with what stands there really left out
let boss = "", told = null, model = null, rooms = null, choosing = false, again = 0, whole = null, shotOf = "";

// Multicam is this machine too, on a port of its own. The first message that fits says which, and only it is answered.
const say = (m) => window.parent.postMessage({ ...m }, boss || "*");
addEventListener("message", (e) => {
  if (e.source !== window.parent || e.data?.type !== "room3d" || new URL(e.origin).hostname !== location.hostname) return;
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
/** It stays where it was put, until Multicam says where it is. */
function moved(t, p) { t.x = p.x; t.y = p.y; say({ type: "room3d-move", id: t.id, x: p.x, y: p.y }); }
hook.letGo = (p, slidTo) => {
  const id = ids.get(p.id);
  if (id && slidTo) moved(told.things.find((t) => t.id === id), p); else if (id) say({ type: "room3d-press", id });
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
  parts.clear(); ids.clear();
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
  for (const p of plans.values()) {
    const g = three.nodes.get(p.id);
    if (!g?.userData.mats || g.userData.pale) continue;
    g.userData.pale = true;
    for (const k of g.userData.mats) { k.m = Object.assign(k.m, { transparent: true, opacity: Math.min(FAINT, k.opacity), depthWrite: false, needsUpdate: true }); k.opacity = k.m.opacity; k.transparent = true; }
  }
}
async function show() {
  if (!told || state.hand) return;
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
    const p = pieceOf(t), was = state.pieces.findIndex((q) => q.id === p.id && p.id);
    if (was < 0) { state.pieces.push(p); adopt(p); parts.set(t.id, p.id); ids.set(p.id, t.id); } else state.pieces[was] = p;
    settle(p, true);
  }
  const faint = new Set(told.faint || []);
  for (const [key, p] of plans) {
    const at = state.pieces.indexOf(p);
    if (faint.has(key) && at < 0) { p.id = 0; state.pieces.push(p); adopt(p); } else if (!faint.has(key) && at >= 0) state.pieces.splice(at, 1);
  }
  state.sel = state.pieces.findIndex((p) => p.id === parts.get(told.open) && p.id);
  draw(); chips();
}

// ---------- what lies over it ----------
const over = $("view").appendChild(el("div", { class: "shoot" })), sheet = el("div", { class: "choose", hidden: true }), names = el("div", {});
const where = el("button", { type: "button", class: "where", title: "Choose another room", onclick: () => { choosing = true; show(); } });
const says = el("p", { class: "says" });
over.append(names, where, says, sheet);
function paper(what) { sheet.hidden = !what; if (what) sheet.replaceChildren(what); for (const e of [names, where, says, $("cube-box")]) e.hidden = !!what; }
function chips() {
  where.textContent = `${told.room.name} ▾`;
  const waiting = told.things.filter((t) => !t.placed).length;
  says.textContent = told.planning ? (told.faint.length ? "What is faint is your plan. Put the real one there, then press It's there." : "Everything in your plan is in the room. Drag anything that has moved.") : waiting ? `${waiting === 1 ? "1 thing isn't" : `${waiting} things aren't`} placed yet. Drag each to where it really stands.` : "Press a light to change the real one. Drag anything that has moved.";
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
  const end = (m) => { stop.abort(); state.hand = 0; if (slid && m.type === "pointerup") moved(t, p); setTimeout(show, 50); };   // after the click, which needs the name that is there now
  on("pointerup", end); on("pointercancel", end);
}
hook.after = () => {
  pale();
  if (names.hidden) return;
  const v = $("view"), w = v.clientWidth, h = v.clientHeight;
  for (const b of names.children) {
    const p = state.pieces.find((q) => q.id === (b.dataset.plan ? plans.get(b.dataset.plan)?.id : parts.get(b.dataset.id)));
    if (!p) { b.hidden = true; continue; }
    spot.set(p.x, p.z + top(p) + 0.1, p.y).project(three.camera);
    const half = b.offsetWidth / 2 + 4;
    b.style.left = `${Math.min(w - half, Math.max(half, (spot.x + 1) / 2 * w))}px`; b.style.top = `${(1 - spot.y) / 2 * h}px`;
  }
};
// The room may have been changed in the builder meanwhile, on another device
document.addEventListener("visibilitychange", () => { if (!document.hidden) { model = rooms = null; show(); } });
paper(el("div", {}, el("p", {}, "Opening the room.")));
say({ type: "room3d-ready" });
