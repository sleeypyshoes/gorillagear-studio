// Room builder sandbox: build a room like a game, then set up cameras and lights in it
// and see each shot. A test before any of it goes into Studio.
//
// Measurements are metres. x runs from the left wall, y from the back wall to the
// front, z up from the floor. A piece's x and y are its middle. Turn is degrees
// clockwise seen from above; at 0 its front faces into the room, away from the back wall.
//
// In the 3D view a piece at (x, y, z) stands at (x, z, y), and its front faces +z.

import * as THREE from "./vendor/three.module.min.js";
import { GLTFLoader } from "./vendor/loaders/GLTFLoader.js";
import { ramp, flat, INK, FAINT, outlined, gearShape, LIGHTS, ROUND } from "./shapes.js";
import { DUMMY, dummy, dummyReady, loadDummy, play, bend } from "./people.js";
import { FIGURES, pose as setPose, hang, act, topOf } from "./figures.js";

// What this copy of the page has is written on <html>: which tunes (data-tunes), the person's own studio
// model (data-studio), and where Back goes when the page is part of Studio (data-back).
const HAS = document.documentElement.dataset;
// Studio has one switch for every link to hire. With it off, the page that opens this one says so, and nothing here speaks of hire.
if (new URLSearchParams(location.search).get("hire") === "0") HAS.hire = "off";
// On Studio's Room page this page is only the room, with the real kit in it (shoot.js): nothing is built, kept, played or won there.
const SHOOT = HAS.use === "shoot", hook = {};
// A copy made as one file carries its models and sounds inside itself, and asset() finds them there.
const asset = (path) => (window.ROOM_FILES && window.ROOM_FILES[path]) || path;
THREE.DefaultLoadingManager.setURLModifier(asset);

const $ = (id) => document.getElementById(id);
const rad = THREE.MathUtils.degToRad, deg = THREE.MathUtils.radToDeg;

// kind: [label, model file or "", width, depth, height, usual height off the floor, colour]
// For a camera or a light the height is how high its lens or lamp is.
const KINDS = {
  "camera": ["Camera on a tripod", "", 0.7, 0.7, 1.4, 0, "#22212b"],
  "light": ["Light on a stand", "", 0.7, 0.7, 1.8, 0, "#ffe2b0"],
  "person": ["Person", "", 0.5, 0.35, 1.7, 0, "#8b6cf0"],
  "sofa": ["Sofa", "loungeSofa", 1.9, 0.85, 0.8, 0, "#6d7f96"],
  "corner sofa": ["Corner sofa", "loungeSofaCorner", 2.2, 2.2, 0.8, 0, "#6d7f96"],
  "armchair": ["Armchair", "loungeChairRelax", 0.8, 0.9, 0.9, 0, "#6d7f96"],
  "chair": ["Chair", "chairModernCushion", 0.45, 0.45, 0.9, 0, "#4c5563"],
  "desk chair": ["Desk chair", "chairDesk", 0.6, 0.6, 0.95, 0, "#4c5563"],
  "bed": ["Bed", "bedDouble", 1.6, 2.0, 0.6, 0, "#b9b3c9"],
  "desk": ["Desk", "desk", 1.4, 0.7, 0.75, 0, "#8a6f52"],
  "table": ["Table", "table", 1.6, 0.9, 0.75, 0, "#8a6f52"],
  "coffee table": ["Coffee table", "tableCoffee", 1.0, 0.6, 0.4, 0, "#8a6f52"],
  "round table": ["Round table", "tableRound", 0.9, 0.9, 0.75, 0, "#8a6f52"],
  "bedside": ["Bedside table", "cabinetBedDrawerTable", 0.45, 0.4, 0.5, 0, "#9a7d5c"],
  "shelves": ["Shelves", "bookcaseOpen", 0.8, 0.35, 1.8, 0, "#9a7d5c"],
  "shelving": ["Shelves, built to size", "", 1.2, 0.35, 1.8, 0, "#9a7d5c"],
  "cabinet": ["Cabinet", "bookcaseClosedWide", 1.2, 0.4, 1.0, 0, "#9a7d5c"],
  "tv unit": ["TV unit", "cabinetTelevisionDoors", 1.6, 0.4, 0.5, 0, "#9a7d5c"],
  "tv": ["TV", "televisionModern", 1.2, 0.12, 0.7, 0.5, "#22222a"],
  "monitor": ["Monitor", "computerScreen", 0.6, 0.2, 0.45, 0.75, "#22222a"],
  "keyboard": ["Keyboard", "computerKeyboard", 0.45, 0.15, 0.03, 0.75, "#3a3a44"],
  "table lamp": ["Table lamp", "lampRoundTable", 0.25, 0.25, 0.45, 0.75, "#d9cfae"],
  "small plant": ["Small plant", "plantSmall1", 0.25, 0.25, 0.35, 0.75, "#4f8a55"],
  "books": ["Books", "books", 0.25, 0.15, 0.2, 0.75, "#a0584f"],
  "speaker": ["Speaker", "speaker", 0.25, 0.25, 1.0, 0, "#2c2c34"],
  "floor lamp": ["Floor lamp", "lampRoundFloor", 0.35, 0.35, 1.6, 0, "#d9cfae"],
  "led strip": ["LED strip", "", 1.0, 0.03, 0.03, 0, "#a05bff"],
  "plant": ["Plant", "pottedPlant", 0.5, 0.5, 1.1, 0, "#4f8a55"],
  "rug": ["Rug", "rugRectangle", 2.0, 1.4, 0.02, 0, "#7a5f8f"],
  "round rug": ["Round rug", "rugRound", 1.5, 1.5, 0.02, 0, "#7a5f8f"],
  "door": ["Door", "", 0.85, 0.06, 2.0, 0, "#b08d68"],
  "window": ["Window", "", 1.2, 0.06, 1.1, 0.9, "#9fd0e8"],
  "block": ["Something else", "", 0.8, 0.5, 0.8, 0, "#77738a"],
};
// The shelf under the room: [heading, [[kind, name on the shelf, how it starts], ...]]
// GORILLAGEAR's own kit, which can be hired: [name, pounds a day, its page], as on gorillagear.uk on 29 December 2026.
const HIRE_SITE = "https://gorillagear.uk/", HIRE_AT = "29 December";
const HIRE = {
  a7iv: ["Sony A7 IV", 35, "sony-a7iv-body-kit"],
  a7iii: ["Sony A7 III", 25, "sony-a7-iii-body-24-2mp-full-frame-sony-e"],
  fx30: ["Sony FX30", 28, "sony-fx30-body-kit"],
  action5: ["DJI Osmo Action 5 Pro", 20, "dji-osmo-action-5-pro"],
  rs4: ["DJI RS 4 gimbal", 20, "dji-rs-4-gimbal-with-briefcase-handle"],
  shark: ["iFootage Shark Slider Nano II", 25, "ifootage-shark-slider-nano-ii-460"],
  tribex: ["SmallRig TRIBEX II tripod", 15, "smallrig-tribex-ii-carbon-fibre-tripod-with-fluid-head"],
  boom: ["Pixapro boom arm with stand", 6, "pixapro-boom-arm-66-160cm-with-light-stand"],
  stand: ["Soonpho 2 m light stand", 5, "soonpho-200cm-aluminium-light-stand"],
  softbox: ["SmallRig RA-D60 softbox", 4, "smallrig-ra-d60-mini-parabolic-softbox"],
  rc100c: ["SmallRig RC 100C colour light", 25, "smallrig-rc-100c-rgb-led-light"],
  rc100b: ["SmallRig RC 100B light", 20, "smallrig-rc-100b-bi-colour-led-light"],
  rc100cKit: ["SmallRig RC 100C with softbox and stand", 35, "smallrig-rc-100c-rgb-light-softbox-and-stand-bundle"],
  rc100bKit: ["SmallRig RC 100B with softbox and stand", 30, "smallrig-rc-100b-light-softbox-and-stand-bundle"],
  mtpro: ["Aputure MT Pro tube light", 10, "aputure-mt-pro-rgb-tube-light"],
  lens1625: ["Sony FE 16-25mm F2.8 G lens", 25, "sony-fe-16-25mm-f2-8-g"],
  lens2450: ["Sony FE 24-50mm F2.8 G lens", 25, "sony-fe-24-50mm-f2-8-g"],
  lens35: ["Sigma 35mm F1.4 Art lens", 20, "sigma-35mm-f1-4-dg-dn-art-sony-e-mount"],
  lens70200: ["Sony FE 70-200mm F4 G II lens", 25, "sony-fe-70-200mm-f4-macro-g-oss-ii"],
  prompter: ["Teleprompter kit with 14-inch screen", 75, "teleprompter-kit-prompter-and-14-inch-screen"],
};
const HIRE_CAMS = ["a7iv", "a7iii", "fx30", "action5"], HIRE_LIGHTS = ["rc100c", "rc100b", "mtpro"];
// Everything from GORILLAGEAR that one piece stands for: the camera with its lens and what it stands on, a light
// with its softbox and stand. A camera of your own on GORILLAGEAR's teleprompter counts for the teleprompter.
function hireOf(p) {
  const out = [];
  if (p.kind === "camera") {
    if (p.hire) {
      out.push(p.hire);
      if (p.hire !== "action5") out.push(p.lens === 35 ? "lens35" : p.lens < 24 ? "lens1625" : p.lens <= 60 ? "lens2450" : "lens70200");
      if (p.mount === "gimbal") out.push("rs4"); else if (p.mount === "slider") out.push("shark", "tribex"); else if (p.mount === "boom") out.push("boom"); else if (p.mount === "tripod") out.push("tribex");
    }
    if (p.prompter) out.push("prompter");
  } else if (p.kind === "light" && p.hire) {
    const soft = p.type === "softbox";
    if (p.hire !== "mtpro" && soft && p.stand === "floor") out.push(`${p.hire}Kit`);
    else {
      out.push(p.hire);
      if (p.hire !== "mtpro") { if (soft) out.push("softbox"); if (p.stand === "floor") out.push("stand"); else if (p.stand === "boom") out.push("boom"); }
    }
  }
  return out;
}
const pounds = (n) => `£${n}`;
const hireSum = (keys) => keys.reduce((sum, k) => sum + HIRE[k][1], 0);

const SHELF = [
  ["GORILLAGEAR kit", [["camera", "Sony A7 IV", { hire: "a7iv" }], ["camera", "Sony A7 III", { hire: "a7iii" }], ["camera", "Sony FX30", { hire: "fx30" }], ["camera", "Osmo Action 5 Pro", { hire: "action5", lens: 16, h: 1.2 }],
    ["camera", "A7 IV on the RS 4 gimbal", { hire: "a7iv", mount: "gimbal" }], ["camera", "A7 IV on the Shark Slider", { hire: "a7iv", mount: "slider" }], ["camera", "A7 IV with the teleprompter", { hire: "a7iv", prompter: true }],
    ["light", "RC 100C with softbox", { hire: "rc100c", type: "softbox" }], ["light", "RC 100B with softbox", { hire: "rc100b", type: "softbox" }], ["light", "RC 100C on a boom arm", { hire: "rc100c", type: "softbox", stand: "boom", h: 2.1, tilt: -40 }],
    ["light", "MT Pro tube light", { hire: "mtpro", type: "tube", h: 0.17, power: 60 }]]],
  ["Filming", [["camera", "Camera"], ["camera", "Camera on a gimbal", { mount: "gimbal" }], ["camera", "Camera on a slider", { mount: "slider" }], ["camera", "Camera on a boom arm", { mount: "boom", h: 2.1, tilt: -35 }], ["light", "Softbox light", { type: "softbox" }], ["light", "Light on a boom arm", { type: "softbox", stand: "boom", h: 2.1 }], ["light", "Spotlight", { type: "cob" }], ["light", "Lantern light", { type: "lantern" }],
    ["light", "LED panel", { type: "panel" }], ["light", "Tube light", { type: "tube", h: 0.17, power: 60 }], ["person", "Person"]]],
  ["Seats", [["sofa"], ["corner sofa"], ["armchair"], ["chair"], ["desk chair"], ["bed"]]],
  ["Tables", [["desk"], ["table"], ["coffee table"], ["round table"], ["bedside"]]],
  ["Storage", [["shelving"], ["shelving", "Shelves with LED strips", { led: "shelves" }], ["shelves"], ["cabinet"], ["tv unit"]]],
  ["On top", [["tv"], ["monitor"], ["keyboard"], ["table lamp"], ["small plant"], ["books"], ["speaker"]]],
  ["Around", [["led strip"], ["floor lamp"], ["plant"], ["rug"], ["round rug"], ["block"]]],
];
const GEAR = { camera: true, light: true };
// Where what a camera points at sits in its shot: "thirds" chooses for itself, the rest name a row (top, middle,
// bottom) and a column (left, centre, right) of the thirds.
const FRAMES = ["thirds", "tl", "tc", "tr", "ml", "mc", "mr", "bl", "bc", "br"];
const OLD_FRAMES = { left: "tl", right: "tr", top: "tc", centre: "mc" };
const FRAME_SAYS = { thirds: "Auto", tl: "Top left", tc: "Top middle", tr: "Top right", ml: "Middle left", mc: "Dead centre", mr: "Middle right", bl: "Bottom left", bc: "Bottom middle", br: "Bottom right" };
const STANDS = ["floor", "boom", "ceiling"];
// The colours to click for a person, a rug or a piece of furniture.
const COLOURS = [["#8b6cf0", "Purple"], ["#4a7dff", "Blue"], ["#2fb5c4", "Teal"], ["#3fae6a", "Green"], ["#e8c23a", "Yellow"], ["#f08a3c", "Orange"], ["#e0524a", "Red"], ["#ec6fa8", "Pink"],
  ["#f2efe6", "White"], ["#a9a9b3", "Grey"], ["#4b4b57", "Charcoal"], ["#22212b", "Black"], ["#8a5a3b", "Brown"], ["#d8b48a", "Sand"]];
const MOUNTS = { tripod: "Camera", gimbal: "Camera on a gimbal", slider: "Camera on a slider", boom: "Camera on a boom arm", ceiling: "Camera on the ceiling" };
const SEATS = /\b(sofa|settee|couch|armchair|chair|stool|bench|bed|seat)s?\b/i;
// Cameras, lights and people still move when the furniture is locked.
const free = (p) => !!GEAR[p.kind] || p.kind === "person";
const fixed = (p) => (SHOOT ? !hook.real?.(p) : state.lock && !free(p)) || (state.lockLights && p.kind === "light") || (state.lockCams && p.kind === "camera");
// The three locks: what is kept in state, its tick above the room, and how to say it.
const LOCKS = { lock: ["lock", "furniture", "is", "it"], lockLights: ["lock-lights", "lights", "are", "them"], lockCams: ["lock-cams", "cameras", "are", "them"] };
const lockOf = (p) => LOCKS[p.kind === "light" ? "lockLights" : p.kind === "camera" ? "lockCams" : "lock"];
const lockedSays = (p, to) => { const [, what, be, it] = lockOf(p); return `The ${what} ${be} locked. Unlock ${it} above the room to ${to}.`; };

const state = {
  room: { w: 10, d: 5, h: 4 }, pieces: [], sel: -1,
  view: "angle", back: "angle", angle: Math.PI / 4, tilt: Math.atan2(42.4, 60), side: 0, zoom: 1, pan: { x: 0, y: 0 },
  carry: false, held: 0, live: 0, lock: false, lockLights: false, lockCams: false, dim: 45, naming: false, runs: new Map(),
  hand: 0,     // the piece the pointer has hold of, moved yet or not
  framing: 0,  // the camera whose framing grid is up
  more: new Set(),   // the ids of every piece chosen, when more than one is: they move, turn and go together
  adding: false,     // "Pick more" is on: a click adds a piece to those chosen
  aiming: 0,   // the camera or light that is waiting for you to click what it should point at
  turns: "rig", // what the round arrows turn on a slider: "rig" is rail and camera together, "head" the camera alone
};
const num = (v, lo, hi, or) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : or; };
const round = (v) => Math.round(v * 100) / 100;
const byId = (id) => state.pieces.find((p) => p.id === id);
const chosen = () => state.pieces[state.sel];
// Every piece that is chosen, the one in your hand first. Several can be chosen at once, and a group always goes
// as one: choosing any of it chooses all of it.
function picked() {
  const c = chosen();
  if (!c) { if (state.more.size) state.more.clear(); return []; }
  if (state.more.size && !state.more.has(c.id)) state.more.clear();
  const ids = new Set([c.id, ...state.more]), groups = new Set(state.pieces.filter((q) => ids.has(q.id) && q.group).map((q) => q.group));
  return [c, ...state.pieces.filter((q) => q !== c && (ids.has(q.id) || (q.group && groups.has(q.group))))];
}
// Shift or Ctrl with a click, or a click while "Pick more" is on: adds the piece to those chosen, or takes it out.
function toggle(p) {
  const now = picked();
  if (!now.length) { state.sel = state.pieces.indexOf(p); return; }
  const ids = new Set(now.map((q) => q.id)), out = ids.has(p.id), mates = p.group ? state.pieces.filter((q) => q.group === p.group) : [p];
  for (const q of mates) { if (out) ids.delete(q.id); else ids.add(q.id); }
  if (!ids.size) { state.sel = -1; state.more.clear(); return; }
  const lead = out ? state.pieces.find((q) => ids.has(q.id)) : p;
  state.more = ids.size > 1 ? ids : new Set();
  state.sel = state.pieces.indexOf(lead);
}
const sameGroup = (ps) => ps.length > 1 && !!ps[0].group && ps.every((q) => q.group === ps[0].group) && state.pieces.filter((q) => q.group === ps[0].group).length === ps.length;
function group() {
  const ps = picked();
  if (ps.length < 2) return;
  if (sameGroup(ps)) {
    for (const q of ps) q.group = 0;
    state.more = new Set(ps.map((q) => q.id));
    tell("Ungrouped. They are still all chosen: click the floor to let go.", 3500);
    sfx("padlock-opens", 0.7);
  } else {
    const id = Math.max(0, ...state.pieces.map((q) => q.group || 0)) + 1;
    for (const q of ps) q.group = id;
    tell(`${ps.length} pieces are one group now. Drag any of them and they all go.`, 3500);
    sfx("metal-latch", 0.8); award("group");
  }
  mark(); draw();
}

// Shelves built to size: how many shelves, how many sections side by side, a back or none, and LED strips of their own.
const LEDS = { none: "None", shelves: "Under each shelf", back: "Round the back, to light the wall" };
const GLOWS = [["#a05bff", "Purple"], ["#4a7dff", "Blue"], ["#2fd0c4", "Teal"], ["#3fd06a", "Green"], ["#ffd23a", "Yellow"], ["#ff8a3c", "Orange"], ["#ff4a4a", "Red"], ["#ff6fb8", "Pink"], ["#ffe2b0", "Warm white"], ["#eaf2ff", "Cool white"]];
const hex = (v, or) => (/^#[0-9a-f]{6}$/i.test(v || "") ? v.toLowerCase() : or);
function built(p, more = {}) {
  p.shelves = Math.round(num(more.shelves, 1, 10, 4));
  p.cols = Math.round(num(more.cols, 1, 6, 1));
  p.back = more.back !== false;
  p.led = LEDS[more.led] ? more.led : "none";
  p.glow = hex(more.glow, "#a05bff");
  p.power = Math.round(num(more.power, 5, 100, 70));
}
// An LED strip is as long as its width. Dropped on furniture it fixes along that piece's front or back and goes where it goes.
function stripped(p, more = {}) {
  p.power = Math.round(num(more.power, 5, 100, 70));
  p.on = more.on !== false;
  p.fixed = Number.isInteger(more.fixed) && more.fixed > 0 ? more.fixed : 0;
  p.side = more.side === "back" ? "back" : "front";
}
const boardOf = (p) => Math.min(0.03, p.w / 8, p.h / 8);
// The top face of each board of built shelves, from the bottom one to the top, above the piece's foot.
const levelsOf = (p) => { const t = boardOf(p), foot = Math.min(0.05, p.h / 6); return Array.from({ length: p.shelves + 1 }, (_, i) => foot + t + (p.h - t - foot) * i / p.shelves); };
const shine = (colour, power) => `#${new THREE.Color(colour).multiplyScalar(0.55 + 0.45 * power / 100).getHexString()}`;
// The pieces that glow with LEDs, in order: only the first eight light the room, the rest just glow.
const ledLit = (p) => (p.kind === "shelving" && p.led !== "none") || (p.kind === "led strip" && p.on);
const ledShines = (p) => ledLit(p) && state.pieces.filter(ledLit).indexOf(p) < 8;

function piece(kind, more = {}) {
  if (!KINDS[kind]) kind = "block";
  const k = KINDS[kind], r = state.room, gear = GEAR[kind], fine = free({ kind }) ? 1 : 15;
  const p = {
    id: Number.isInteger(more.id) && more.id > 0 ? more.id : 0,
    kind,
    name: String(more.name || k[0]).slice(0, 40),
    w: gear ? k[2] : num(more.w, 0.02, 20, k[2]), d: gear ? k[3] : num(more.d, 0.02, 20, k[3]), h: num(more.h, gear ? 0.15 : 0.01, 6, k[4]),
    z: num(more.z, 0, 6, k[5]),
    turn: ((Math.round(num(more.turn, -3600, 3600, 0) / fine) * fine) % 360 + 360) % 360,
    colour: /^#[0-9a-f]{6}$/i.test(more.colour || "") ? more.colour.toLowerCase() : k[6],
    group: Number.isInteger(more.group) && more.group > 0 ? more.group : 0,
    born: 0,
  };
  if (gear) { p.tilt = Math.round(num(more.tilt, -90, 60, kind === "light" ? -15 : 0)); p.at = Number.isInteger(more.at) ? more.at : 0; }
  if (kind === "camera") {
    p.lens = Math.round(num(more.lens, 12, 200, 35));
    // What it stands on. A slider's rail has a length and a direction of its own, and the camera is somewhere along it.
    p.mount = MOUNTS[more.mount] ? more.mount : "tripod";
    // How it frames a person it points at: on the thirds unless told otherwise.
    p.frame = FRAMES.includes(OLD_FRAMES[more.frame] || more.frame) ? OLD_FRAMES[more.frame] || more.frame : "thirds";
    // A real camera of GORILLAGEAR's, or none in particular. And whether it looks through their teleprompter.
    p.hire = HIRE_CAMS.includes(more.hire) ? more.hire : "";
    p.prompter = more.prompter === true;
    p.rail = round(num(more.rail, 0.3, 2, 0.46));
    p.along = Math.round(num(more.along, 0, 359, p.turn));
    p.slide = Math.round(num(more.slide, 0, 100, 50) * 10) / 10;
    // On a boom arm the stand is `reach` behind the camera, the way `swing` points, as for a light.
    p.swing = Math.round(num(more.swing, 0, 359, p.turn));
    p.reach = round(num(more.reach, 0.3, 2.5, 1.2));
  }
  if (kind === "light") {
    p.type = LIGHTS[more.type] ? more.type : "softbox";
    p.hire = HIRE_LIGHTS.includes(more.hire) ? more.hire : "";
    p.spread = Math.round(num(more.spread, 10, 120, Math.min(LIGHTS[p.type][1], 120)));
    p.power = Math.round(num(more.power, 5, 100, 70));
    p.on = more.on !== false;
    // What it stands on. A boom arm has a direction and a length of its own: the stand is that far behind the lamp.
    p.stand = STANDS.includes(more.stand) ? more.stand : more.hang === true ? "ceiling" : "floor";
    p.hang = p.stand === "ceiling";
    p.swing = Math.round(num(more.swing, 0, 359, p.turn));
    p.reach = round(num(more.reach, 0.3, 2.5, 1.2));
  }
  if (kind === "person") {
    p.seat = round(num(more.seat, 0.1, 1.5, 0.45)); p.sat = Number.isInteger(more.sat) && more.sat > 0 ? more.sat : 0; p.spot = Number.isInteger(more.spot) && more.spot > 0 ? more.spot : 0;
    // Sitting needs a seat. Without one a person stands, unless somebody sat them there on purpose (`perch`).
    p.perch = more.perch === true && !p.sat;
    // Knocked over, and which way they fell (degrees round the room, from the furniture that did it).
    p.down = more.down === true && !p.sat;
    p.fall = num(more.fall, 0, 360, 0);
    p.pose = more.pose === "sit" && (p.sat || p.perch) && !p.down ? "sit" : "stand";
    // Who or what they keep looking at, if anything.
    p.at = Number.isInteger(more.at) ? more.at : 0;
  }
  if (kind === "shelving") built(p, more);
  if (kind === "led strip") stripped(p, more);
  // A piece from somebody's own 3D model keeps that model's shape.
  if (typeof more.file === "string" && models[more.file]) p.file = more.file;
  p.x = round(num(more.x, 0, r.w, r.w / 2));
  p.y = round(num(more.y, 0, r.d, r.d / 2));
  return p;
}
let nextId = 1;
function adopt(p) {
  if (!p.id || state.pieces.some((q) => q !== p && q.id === p.id)) p.id = nextId;
  nextId = Math.max(nextId, p.id + 1);
  return p;
}
// "Camera 1", "Camera 2": the lowest number not in use. Anything else only gets a number from the second one on.
function fresh(kind, base) {
  const counted = !base && GEAR[kind];
  base ||= { camera: "Camera", light: "Light" }[kind] || KINDS[kind][0];
  const used = new Set(state.pieces.map((p) => p.name.toLowerCase()));
  if (!counted && !used.has(base.toLowerCase())) return base;
  for (let n = counted ? 1 : 2; ; n++) if (!used.has(`${base} ${n}`.toLowerCase())) return `${base} ${n}`;
}
const cameras = () => state.pieces.filter((p) => p.kind === "camera");
// The camera whose picture shows. There is always one if the room has a camera.
function onAir() {
  let c = byId(state.live);
  // On a shoot only a real camera that somebody chose: nothing shows its shot until then
  if (SHOOT) return c && c.kind === "camera" && hook.real?.(c) ? c : null;
  if (!c || c.kind !== "camera") { c = cameras()[0]; state.live = c ? c.id : 0; }
  return c || null;
}
const nearest = (p) => state.pieces.filter((q) => q.kind === "person" && q !== p).sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
const sitting = (p) => p.kind === "person" && p.pose === "sit";
// Whether people are drawn as the little dummy, which has animations of its own.
const model = () => $("person").value === "dummy" && dummyReady();
// How high the top of a piece is above its foot. The dummy sits on the floor when it has no seat.
const figure = () => (FIGURES[$("person").value] ? $("person").value : "sign");
const head = (p) => !model() ? topOf(figure(), p.h, sitting(p) ? p.seat : null) : !sitting(p) ? p.h : p.sat ? p.seat + DUMMY.sitTop * p.h : DUMMY.floorTop * p.h;
const top = (p) => p.kind === "person" ? (p.down ? 0.35 : head(p)) : GEAR[p.kind] ? p.h + (p.kind === "light" && p.type === "softbox" ? 0.5 : 0.3) : p.h;
// The point a camera or light aims at when it is pointed at this piece: a person's face, the middle of anything else.
const face = (q) => q.kind === "person" && q.down ? new THREE.Vector3(q.x + Math.cos(rad(q.fall)) * 0.88 * q.h, q.z + 0.15, q.y + Math.sin(rad(q.fall)) * 0.88 * q.h)
  : new THREE.Vector3(q.x, q.z + (q.kind === "person" ? top(q) - (model() ? DUMMY.face : 0.1) * q.h : GEAR[q.kind] ? q.h : q.h / 2), q.y);
// A slider's carriage runs all but 23 cm of its rail. How far the camera is from the middle of the rail, in metres:
const rides = (p) => Math.max(0.05, p.rail - 0.23);
const slid = (p) => (p.kind === "camera" && p.mount === "slider" ? (p.slide / 100 - 0.5) * rides(p) : 0);
const lensAt = (p) => { const s = slid(p), a = rad(p.along || 0); return new THREE.Vector3(p.x + Math.cos(a) * s, p.z + p.h, p.y + Math.sin(a) * s); };
const facing = (p) => { const t = rad(p.turn), u = rad(p.tilt || 0); return new THREE.Vector3(-Math.sin(t) * Math.cos(u), Math.sin(u), Math.cos(t) * Math.cos(u)); };

const onBoom = (p) => (p.kind === "camera" && p.mount === "boom") || (p.kind === "light" && p.stand === "boom");
const footOf = (p) => { const a = rad(p.swing); return { x: p.x - Math.cos(a) * p.reach, y: p.y - Math.sin(a) * p.reach }; };

// ---------- solid furniture ----------

// Furniture is solid: a tripod, a light stand or a person can't stand inside it. Rugs, doors, windows and the
// small things that sit on a table don't count.
const solid = (q) => !free(q) && !onWall(q) && !q.kind.endsWith("rug") && q.z < 0.4 && q.h > 0.15;
// Whether a camera, light or person stands on the floor at all, where its foot is, and how much floor it needs.
const grounded = (p) => p.kind === "person" || (p.kind === "camera" ? p.mount !== "ceiling" : p.kind === "light" && p.stand !== "ceiling");
const standsAt = (p) => (onBoom(p) ? footOf(p) : { x: p.x, y: p.y });
const girth = (p) => (p.kind === "person" ? 0.2 : 0.26);
const probe = new THREE.Raycaster(), plumb = new THREE.Vector3(0, -1, 0), above = new THREE.Vector3();
const RIM = [[0, 0], ...[0, 1, 2, 3, 4, 5].map((i) => [Math.cos(i * Math.PI / 3), Math.sin(i * Math.PI / 3)])];
// Whether a foot this wide at this spot is in a piece of furniture. Its real shape is what counts, looked at from
// straight above, so someone can stand in the curve of a backdrop or in the corner of a corner sofa.
function standsIn(x, y, r, q) {
  const t = rad(q.turn), dx = x - q.x, dy = y - q.y, lx = dx * Math.cos(t) + dy * Math.sin(t), ly = -dx * Math.sin(t) + dy * Math.cos(t);
  if (Math.abs(lx) > q.w / 2 + r || Math.abs(ly) > q.d / 2 + r) return false;
  const g = three && three.nodes.get(q.id);
  if (!g) return Math.abs(lx) < q.w / 2 + r / 2 && Math.abs(ly) < q.d / 2 + r / 2;
  stand(g, q); g.rotation.y = -t; g.updateMatrixWorld(true);
  for (const [ax, ay] of RIM) {
    above.set(x + ax * r, 30, y + ay * r);
    probe.set(above, plumb);
    if (probe.intersectObject(g.userData.body, true).some((f) => f.object.isMesh && f.point.y > q.z + 0.12)) return true;
  }
  return false;
}
// The furniture a piece's foot is in, if any.
const blockerAt = (p, x, y) => state.pieces.find((q) => q !== p && solid(q) && standsIn(x, y, girth(p), q)) || null;
const blocker = (p) => { const f = standsAt(p); return blockerAt(p, f.x, f.y); };
// The nearest clear spot on the floor, looking first on the far side from the furniture that is in the way.
function freeSpot(p, fx, fy, away) {
  const a0 = away && Math.hypot(fx - away.x, fy - away.y) > 0.01 ? Math.atan2(fy - away.y, fx - away.x) : rad(p.turn) + Math.PI / 2;
  for (let r = 0.05; r <= 3.001; r += 0.05) for (let k = 0; k <= 12; k++) for (const side of k === 0 || k === 12 ? [1] : [1, -1]) {
    const a = a0 + side * k * Math.PI / 12, x = fx + Math.cos(a) * r, y = fy + Math.sin(a) * r;
    if (inRoom(x, y) && x > 0.1 && y > 0.1 && x < state.room.w - 0.1 && y < state.room.d - 0.1 && !blockerAt(p, x, y)) return { x, y, a };
  }
  return null;
}
function moveFoot(p, f, to) { p.x = round(p.x + to.x - f.x); p.y = round(p.y + to.y - f.y); }
// Someone bumped by furniture goes over, away from it, and stays down until they're picked up or told to stand.
function knock(p, a) {
  if (p.down) return;
  // They land where there is floor for them: not through a wall, not across the furniture.
  const clear = (b) => [0.45, 0.95].every((k) => { const x = p.x + Math.cos(b) * p.h * k, y = p.y + Math.sin(b) * p.h * k; return inRoom(x, y) && !blockerAt(p, x, y); });
  let way = a;
  for (const turn of [0, 1, -1, 2, -2, 3, -3, 4, -4, 5, -5, 6]) { if (clear(a + turn * Math.PI / 6)) { way = a + turn * Math.PI / 6; break; } }
  p.down = true; p.fall = ((Math.round(deg(way)) % 360) + 360) % 360;
  p.pose = "stand"; p.sat = 0; p.perch = false;
  sfx("good-thunk", 0.9); sfx("low-bubble-pop", 0.6, 0.12, 0.7);
  award("tumble");
  tip("down", `${p.name} has gone over. Click them, or pick them up, and they stand again.`);
}
function getUp(p) {
  if (!p.down) return;
  p.down = false;
  sfx("slide-whistle-up", 0.4, 0, 1.3);
  mark(); draw();
}
// Furniture that has just moved pushes cameras and lights out of its way, and knocks people over.
function shove(moved, not = []) {
  const blocks = moved.filter(solid);
  if (!blocks.length) return;
  for (const o of state.pieces) {
    if (!free(o) || not.includes(o) || fixed(o) || !grounded(o) || o.id === state.held || (o.kind === "person" && o.sat)) continue;
    const f = standsAt(o), q = blocks.find((b) => standsIn(f.x, f.y, girth(o), b));
    if (!q) continue;
    const to = freeSpot(o, f.x, f.y, q);
    if (!to) continue;
    moveFoot(o, f, to);
    if (o.kind === "person") knock(o, to.a); else sfx("soft-tap", 0.5);
  }
}
// A piece put down in the furniture ends up beside it. A person put on something that isn't a seat slides off.
function bump(p, quiet = false) {
  if (!free(p) || !grounded(p) || (p.kind === "person" && (p.sat || sitting(p)))) return;
  const f = standsAt(p), q = blockerAt(p, f.x, f.y);
  if (!q) return;
  const to = freeSpot(p, f.x, f.y, q);
  if (!to) return;
  moveFoot(p, f, to);
  if (p.kind === "person") { knock(p, to.a); if (!quiet) tell(`${p.name} slid off the ${q.name.toLowerCase()}. Click them and they stand again.`, 3500); }
  else if (!quiet) tell(`${p.name} can't stand in the ${q.name.toLowerCase()}, so it's beside it.`, 3000);
}

// ---------- pointing ----------

// A camera or light can keep pointing at one piece, wherever either of them moves.
function aimAt(p) {
  const q = byId(p.at);
  if (!q || q === p) { p.at = 0; return; }
  const to = face(q).sub(lensAt(p)), flatly = Math.hypot(to.x, to.z);
  let turn = Math.atan2(-to.x, to.z), tilt = Math.atan2(to.y, flatly);
  if (p.kind === "camera" && flatly > 0.05) {
    // A third of the way from the middle of a 36 by 20.25 mm frame is 6 mm across and 3.375 mm up.
    let col = 0, row = 0;
    if (p.frame !== "thirds") { row = 1 - "tmb".indexOf(p.frame[0]); col = "lcr".indexOf(p.frame[1]) - 1; }
    else if (q.kind === "person") {
      // By itself: a person's eyes on the top line, and the space left in front of them, going by which way
      // they face as the camera sees it. A thing goes in the middle.
      const t = rad(q.turn), across = (-Math.sin(t) * -to.z + Math.cos(t) * to.x) / flatly;
      row = 1; col = across < -0.2 ? 1 : -1;
    }
    tilt -= row * Math.atan(3.375 / p.lens);
    turn -= col * Math.atan(6 / p.lens);
  }
  if (flatly > 0.05) p.turn = round((deg(turn) + 360) % 360);
  p.tilt = round(num(deg(tilt), -90, 60, 0));
}
// A person can keep looking at something too: standing, they turn to face it; on a seat they face the way the
// seat does and turn their head (puppet() does the head).
function faceAt(p) {
  const q = byId(p.at);
  if (!q || q === p) { p.at = 0; return; }
  if (p.sat || p.down || p.id === state.held || p.id === state.hand) return;
  const to = face(q), dx = to.x - p.x, dy = to.z - p.y;
  if (Math.hypot(dx, dy) > 0.05) p.turn = round((deg(Math.atan2(-dx, dy)) + 360) % 360);
}
const canPoint = (p) => !!GEAR[p.kind] || p.kind === "person";
function follow() {
  seated();
  fixedStrips();
  for (const p of state.pieces) { if (!p.at) continue; if (GEAR[p.kind]) aimAt(p); else if (p.kind === "person") faceAt(p); }
}

const ray = new THREE.Raycaster();
// What a camera or light is pointed at, and how far away that is.
function reads(p) {
  const from = lensAt(p), dir = facing(p), q = byId(p.at);
  const owner = (o) => { while (o.parent !== three.group) o = o.parent; return byId(o.userData.id); };
  if (q) {
    // Pointed at something: is anything standing in between?
    const to = face(q), far = from.distanceTo(to);
    let block = "";
    if (three && far > 0.6) {
      ray.set(from, to.sub(from).normalize());
      ray.far = far - 0.25;
      const between = [...three.nodes.values()].filter((g) => g.userData.id !== p.id && g.userData.id !== q.id && g.visible);
      const f = ray.intersectObjects(between, true).find((f) => f.object.isMesh && f.distance > 0.3);
      ray.far = Infinity;
      block = (f && owner(f.object)?.name) || "";
    }
    return { name: q.name, far, person: q.kind === "person", block };
  }
  if (three) {
    ray.set(from, dir);
    const others = [...three.nodes.values()].filter((g) => g.userData.id !== p.id && g.visible);
    const f = ray.intersectObjects(others, true).find((f) => f.object.isMesh);
    const hit = f && owner(f.object);
    if (hit) return { name: hit.name, far: f.distance, person: hit.kind === "person" };
  }
  const { w, d, h } = state.room;
  let far = 50, name = "the wall";
  for (const [o, v, hi, what] of [[from.x, dir.x, w, "the wall"], [from.y, dir.y, h, dir.y > 0 ? "the ceiling" : "the floor"], [from.z, dir.z, d, "the wall"]]) {
    const t = v > 1e-6 ? (hi - o) / v : v < -1e-6 ? -o / v : Infinity;
    if (t > 0 && t < far) { far = t; name = what; }
  }
  return { name, far, person: false };
}
const metres = (m) => `${m < 10 ? m.toFixed(1) : Math.round(m)} m`;
// What kind of shot a camera gets of a person, from how much height fits in the frame.
function shot(p, r) {
  const tall = r.far * 20.25 / p.lens;
  return !r.person ? "" : tall >= 3 ? "Very wide shot" : tall >= 1.9 ? "Wide shot" : tall >= 1.0 ? "Mid shot" : tall >= 0.5 ? "Close-up" : "Tight close-up";
}
function caption(p) {
  const r = reads(p), s = shot(p, r);
  return `${p.lens} mm · ${s ? `${s} · ` : ""}${metres(r.far)} to ${r.name}${r.block ? ` · ${r.block} is in the way` : ""}`;
}

// ---------- the 3D view ----------

let three = null;   // { renderer, scene, camera, eye, mini, group, nodes, room, box, hemi, sun, solid }
const models = {};  // file -> THREE.Object3D, once loaded
let shade = true;   // the shadows need drawing again

function start3d() {
  const view = $("view");
  let renderer;
  try { renderer = new THREE.WebGLRenderer({ antialias: false }); }
  catch (e) { $("no3d").hidden = false; return; }
  renderer.localClippingEnabled = true;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.autoUpdate = false;
  view.prepend(renderer.domElement);
  const scene = new THREE.Scene();
  scene.background = new THREE.Color(getComputedStyle(document.body).getPropertyValue("--bg-2").trim() || "#141220");
  const [hemi, sun] = lit(scene);
  const camera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.1, 300), mini = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.1, 300);
  const eye = new THREE.PerspectiveCamera(40, 16 / 9, 0.1, 80);
  // Aim wedges and the box round the chosen piece are for you, not for the cameras in the room.
  camera.layers.enable(1); mini.layers.enable(1);
  mini.up.set(0, 0, -1);
  const group = new THREE.Group();
  scene.add(group);
  three = { renderer, scene, camera, eye, mini, group, nodes: new Map(), room: [], roomKey: "", box: null, hemi, sun, solid: false };
  lights();
  new ResizeObserver(size).observe(view);
  size();
  let drawn = 0;
  renderer.setAnimationLoop((now) => {
    if (SHOOT) { if (now - drawn < 45) return; drawn = now; }   // it shares the machine with the real cameras' pictures
    cast(now);
    glide(now);
    pad(now);
    for (const p of state.pieces) {
      const g = three.nodes.get(p.id);
      if (!g) continue;
      // Pieces pop in: each waits for its turn, then lands a little big and settles.
      const age = now - p.born, seen = age >= 0, s = age < 180 ? 1 + 0.22 * (1 - Math.max(age, 0) / 180) : 1;
      if (g.visible !== seen) { g.visible = seen; shade = true; }
      if (g.scale.x !== s) { g.scale.setScalar(s); shade = true; }
      if (p.kind === "person") puppet(g, p, now);
    }
    run(now);
    if (three.box) three.box.update();
    for (const b of three.boxes || []) b.update();
    if (three.over) three.over.update();
    paint();
    labels();
    if (SHOOT) hook.after?.();
  });
  drag(renderer.domElement);
  loadModels();
  if (!SHOOT) { loadSounds(); loadMusic(); badges(); level(); }
  loadDummy().then(draw, () => {});
}

function lit(scene) {
  const hemi = new THREE.HemisphereLight("#ffffff", "#3a3548", 1.3), sun = new THREE.DirectionalLight("#ffffff", 2.2);
  sun.position.set(3, 6, 4);
  // The room's own lights come from overhead and put a shadow under everything, which is what makes a piece sit on the floor.
  sun.castShadow = true;
  sun.shadow.mapSize.set(2048, 2048);
  sun.shadow.bias = -0.0008; sun.shadow.normalBias = 0.03; sun.shadow.radius = 2.5;
  scene.add(hemi, sun, sun.target);
  return [hemi, sun];
}
// The room's own lights, from off to full. Turned down, the lights on stands show what they do.
function lights() {
  $("dim").value = state.dim;
  $("dim-says").textContent = `${state.dim}%`;
  if (!three) return;
  const k = state.dim / 100;
  // Turned down, the room goes properly dark, so each light on a stand shows its own pool and its own shadows.
  three.hemi.intensity = 1.05 * (0.035 + 0.965 * k * k);
  three.sun.intensity = 2.0 * k * k;
  const { w, d, h } = state.room, c = three.sun.shadow.camera, far = Math.hypot(w, d) / 2 + 1;
  three.sun.target.position.set(w / 2, 0, d / 2);
  three.sun.position.set(w / 2 + 3, 12, d / 2 + 4);
  Object.assign(c, { left: -far, right: far, top: far, bottom: -far, near: 1, far: 12 + h + 8 });
  c.updateProjectionMatrix();
  three.sun.castShadow = $("shadows").checked && k > 0.02;
  shade = true;
}

// Drawn with few pixels and scaled up without smoothing, for the 16-bit look.
const pixel = () => {
  const dpr = devicePixelRatio || 1, want = { light: 1.5, strong: 3 }[$("pixels").value];
  return want ? Math.max(1, Math.round(want * dpr)) / dpr : 1 / Math.min(dpr, 2);
};
function size() {
  const v = $("view"), w = v.clientWidth || 600, h = v.clientHeight || 400, px = pixel();
  three.renderer.setSize(Math.round(w / px), Math.round(h / px), false);
  frame();
}

// The room view: from above, from the front, or at an angle. At an angle the room spins left and right, always at the same height.
function frame() {
  if (!three) return;
  const { w, d, h } = state.room, v = $("view"), aspect = (v.clientWidth || 600) / (v.clientHeight || 400);
  const view = state.view === "cam" ? state.back : state.view;
  // Which way round (0 is the front), how steeply down, how high the middle of the picture is, and how much it takes in.
  if (view === "top") EYE.want = { az: 0, el: Math.PI / 2, y: 0, half: Math.max(d, w / aspect) / 2 * 1.12 };
  else if (view === "front") EYE.want = { az: state.side * Math.PI / 2, el: 0, y: h / 2, half: Math.max(h, (state.side % 2 ? d : w) / aspect) / 2 * 1.15 };
  else {
    const across = Math.hypot(w, d), el = state.tilt;
    EYE.want = { az: state.angle, el, y: h * 0.4, half: Math.max(across / aspect, across * Math.sin(el) + h * Math.cos(el)) / 2 * 1.08 };
  }
  if (EYE.az === null || !EYE.glide || CALM.matches) arrive();
  seeFrom();
  // The small map that shows while you look through a camera: the whole room from above.
  const m = three.mini, mh = Math.max(d, w / (16 / 9)) / 2 * 1.1;
  m.left = -mh * 16 / 9; m.right = mh * 16 / 9; m.top = mh; m.bottom = -mh;
  m.position.set(w / 2, 60, d / 2); m.lookAt(w / 2, 0, d / 2); m.updateProjectionMatrix();
  fade();
  cube();
}
// Where the room is seen from just now. It goes straight to where the view says while you drag, and glides there after a click on
// the cube or a turn, so that the room moves as the cube does.
const EYE = { az: null, el: 0, y: 0, half: 1, want: null, glide: false, at: 0 }, FAR_OFF = 73.5, STEEP = Math.atan2(42.4, 60);
const CALM = matchMedia("(prefers-reduced-motion: reduce)");
const shortWay = (to, from) => from + ((((to - from) % (Math.PI * 2)) + Math.PI * 3) % (Math.PI * 2) - Math.PI);
function arrive() {
  const t = EYE.want;
  EYE.az = shortWay(t.az, EYE.az ?? t.az); EYE.el = t.el; EYE.y = t.y; EYE.half = t.half; EYE.glide = false;
}
function seeFrom() {
  const { w, d } = state.room, c = three.camera, v = $("view"), aspect = (v.clientWidth || 600) / (v.clientHeight || 400);
  const sa = Math.sin(EYE.az), ca = Math.cos(EYE.az), se = Math.sin(EYE.el), ce = Math.cos(EYE.el), mid = new THREE.Vector3(w / 2, EYE.y, d / 2);
  c.up.set(-sa * se, ce, -ca * se);
  c.position.set(mid.x + sa * ce * FAR_OFF, mid.y + se * FAR_OFF, mid.z + ca * ce * FAR_OFF);
  // The view slides only as far as zooming in has cut off, so the room never leaves the screen.
  let half = EYE.half;
  const pan = state.pan, most = half * Math.max(0, 1 - 1 / state.zoom);
  pan.x = num(pan.x, -most * aspect, most * aspect, 0); pan.y = num(pan.y, -most, most, 0);
  half /= state.zoom;
  c.left = -half * aspect + pan.x; c.right = half * aspect + pan.x; c.top = half + pan.y; c.bottom = -half + pan.y;
  c.lookAt(mid);
  c.updateProjectionMatrix();
}
// One step of the glide, each time the picture is drawn.
function glide(now) {
  if (!EYE.glide || !EYE.want || !three) return;
  const dt = Math.min(now - (EYE.at || now), 50), k = 1 - Math.exp(-dt / 95), t = EYE.want, az = shortWay(t.az, EYE.az);
  EYE.at = now;
  EYE.az += (az - EYE.az) * k; EYE.el += (t.el - EYE.el) * k; EYE.y += (t.y - EYE.y) * k; EYE.half += (t.half - EYE.half) * k;
  if (Math.abs(az - EYE.az) < 0.003 && Math.abs(t.el - EYE.el) < 0.003) arrive();
  seeFrom();
  cube();
}

// ---------- the view cube ----------
// A little cube in the corner that sits the way the room does. Click a face to look from that side, a corner
// of its top for the angled view from there. There is no looking from underneath.
const SIDES = ["front", "right", "back", "left"];
function cube() {
  const el = $("cube");
  if (!el) return;
  const view = state.view === "cam" ? state.back : state.view;
  if (EYE.az === null) return;
  el.style.transform = `rotateX(${(-deg(EYE.el)).toFixed(2)}deg) rotateY(${(-deg(EYE.az)).toFixed(2)}deg)`;
  for (const f of el.querySelectorAll(".face")) f.setAttribute("aria-pressed", String(f.dataset.face === "top" ? view === "top" : view === "front" && +f.dataset.face === state.side));
  const quarters = (state.angle - Math.PI / 4) / (Math.PI / 2), sides = state.angle / (Math.PI / 2), on = (n) => Math.abs(n - Math.round(n)) < 0.01, which = (n) => ((Math.round(n) % 4) + 4) % 4;
  const corner = view === "angle" && on(quarters) && Math.abs(state.tilt - STEEP) < 0.01 ? which(quarters) : -1;
  const edge = view === "angle" && on(sides) && Math.abs(state.tilt - Math.PI / 4) < 0.01 ? which(sides) : -1;
  for (const k of el.querySelectorAll(".corner")) k.classList.toggle("on", +k.dataset.corner === corner);
  for (const k of el.querySelectorAll(".edge")) k.classList.toggle("on", +k.dataset.edge === edge);
}
function cubeStarts() {
  const stage = $("cube-stage");
  let from = null;
  stage.addEventListener("pointerdown", (e) => { from = { x: e.clientX, moved: false, id: e.pointerId }; });
  stage.addEventListener("pointermove", (e) => {
    if (!from || e.pointerId !== from.id) return;
    const dx = e.clientX - from.x;
    if (!from.moved && Math.abs(dx) < 5) return;
    // Dragging the cube spins the room, as dragging the floor does.
    if (!from.moved) { from.moved = true; stage.setPointerCapture(e.pointerId); stage.classList.add("spinning"); if (state.view !== "angle") { if (state.view === "front") state.angle = state.side * Math.PI / 2; setView("angle"); } }
    EYE.glide = false;
    state.angle -= dx * 0.012; from.x = e.clientX;
    frame();
  });
  const done = (e) => {
    if (!from || e.pointerId !== from.id) return;
    const moved = from.moved;
    from = null; stage.classList.remove("spinning");
    if (moved) { stage.dataset.dragged = "1"; setTimeout(() => { delete stage.dataset.dragged; }, 0); }
  };
  stage.addEventListener("pointerup", done);
  stage.addEventListener("pointercancel", done);
  stage.addEventListener("click", (e) => {
    if (stage.dataset.dragged) return;
    const corner = e.target.closest(".corner"), edge = e.target.closest(".edge"), face = e.target.closest(".face");
    if (corner) { state.angle = (+corner.dataset.corner * 2 + 1) * Math.PI / 4; state.tilt = STEEP; setView("angle"); }
    // An edge of the top: from that side, looking down at 45 degrees.
    else if (edge) { state.angle = +edge.dataset.edge * Math.PI / 2; state.tilt = Math.PI / 4; setView("angle"); }
    else if (face && face.dataset.face === "top") setView("top");
    else if (face) { state.side = +face.dataset.face; setView("front"); }
    else return;
    sfx("quick-air-whoosh", 0.35);
  });
  // Reset: the view the room opens in, with nothing zoomed or slid.
  $("cube-home").addEventListener("click", () => { state.angle = Math.PI / 4; state.tilt = STEEP; state.zoom = 1; setView("angle"); sfx("quick-air-whoosh", 0.35); });
  $("cube-left").addEventListener("click", () => { setView("turnback"); sfx("quick-air-whoosh", 0.35); });
  $("cube-right").addEventListener("click", () => { setView("turn"); sfx("quick-air-whoosh", 0.35); });
}

const HINTS = {
  top: "Drag a piece to move it. Scroll zooms, and when zoomed in you can drag the floor to slide the view.",
  front: "Looking only, from one side. Click the cube's Top, or Reset, to move things.",
  angle: "Drag a piece to move it. Drag the floor to spin the room, or click a face of the cube. Scroll zooms, and right-drag slides the view when zoomed in.",
  cam: "This is the camera's shot. Drag to pan and tilt the camera, scroll to change its lens. 1 to 9 cut between cameras. Esc goes back to the room.",
};
function setView(view) {
  const quarter = Math.PI / 2;
  if (view === "cam" && !onAir()) { tell("Put a camera in the room first. It's the first thing on the shelf."); view = state.view; }
  const turning = view === "turn" ? 1 : view === "turnback" ? -1 : 0;
  EYE.glide = true; EYE.at = 0;
  if (turning && state.view === "front") state.side = (state.side + turning + 4) % 4;   // Turn walks round the four sides
  else if (turning) {
    // A quarter on from a corner or a side. From anywhere between, to the next corner that way.
    const eighths = state.angle / (quarter / 2), corners = (state.angle - quarter / 2) / quarter;
    state.view = "angle";
    state.angle = Math.abs(eighths - Math.round(eighths)) < 1e-3 ? state.angle + turning * quarter
      : (turning > 0 ? Math.floor(corners + 1e-6) + 1 : Math.ceil(corners - 1e-6) - 1) * quarter + quarter / 2;
  }
  else {
    if (view === "cam" && state.view !== "cam") state.back = state.view;
    state.view = view;
    if (view === "cam") award("look");
  }
  if (state.view === "cam") {
    // Its settings show on the left while you look through it.
    if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.held = 0; }
    state.sel = state.pieces.indexOf(onAir());
  }
  state.pan.x = state.pan.y = 0;
  for (const b of document.querySelectorAll("[data-view]")) b.setAttribute("aria-pressed", String(b.dataset.view === state.view));
  $("view-says").textContent = state.view === "front" ? `From the ${SIDES[state.side]}. ${HINTS.front}` : HINTS[state.view];
  $("view").classList.toggle("looking", state.view === "cam");
  draw();
}
// A slider that is running carries its camera to one end of the rail and back, over and over.
const RUN = 9000;   // one trip there and back, in milliseconds
function run(now) {
  if (!state.runs.size) return;
  for (const [id, from] of state.runs) {
    const p = byId(id);
    if (!p || p.kind !== "camera" || p.mount !== "slider") { state.runs.delete(id); continue; }
    p.slide = Math.round((50 - 50 * Math.cos((now - from) / RUN * 2 * Math.PI)) * 10) / 10;
    if (state.view === "cam" && onAir() === p && now - from > 1500) award("slide");
    if (p === chosen() && document.activeElement !== $("p-slide")) { $("p-slide").value = p.slide; $("p-slide-says").textContent = along(p); }
  }
  follow(); pose();
}
const along = (p) => `${Math.round(p.slide / 100 * rides(p) * 100)} of ${Math.round(rides(p) * 100)} cm`;
function runSlider(p) {
  if (state.runs.has(p.id)) { state.runs.delete(p.id); mark(); }
  // It starts from where the camera is now, heading for the far end.
  else {
    state.runs.set(p.id, performance.now() - Math.acos(1 - p.slide / 50) / (2 * Math.PI) * RUN); state.live = p.id;   // and the small picture shows its shot
    if (!byId(p.at)) tell(`${p.name} slides looking straight ahead. Press "Point at…" first and it keeps them in shot all the way along.`, 6000);
  }
  sfx("metal-latch", 0.9, 0, state.runs.has(p.id) ? 1 : 0.8);
  draw();
}
function through() {
  if (state.view === "cam") setView(state.back); else setView("cam");
}
// Cut to the nth camera, as a vision mixer would.
function cut(n) {
  const c = cameras()[n];
  if (!c) return;
  const was = state.live;
  state.live = c.id;
  if (state.view === "cam") {
    state.sel = state.pieces.indexOf(c);
    const s = $("shot");
    s.classList.remove("cut"); void s.offsetWidth; s.classList.add("cut");
    if (was && was !== c.id) award("cut");
  }
  sfx("camera-shutter-snap", 0.8);
  draw();
}

function loadModels() {
  const files = [...new Set(Object.values(KINDS).map((k) => k[1]).filter(Boolean))];
  const loader = new GLTFLoader();
  let left = files.length;
  const done = () => { if (--left === 0) { draw(); shelf(); } };
  for (const f of files) {
    loader.load(`models/${f}.glb`, (g) => {
      // The kit's models are flat-coloured and unlit: give them a surface that takes light.
      g.scene.traverse((o) => {
        if (!o.isMesh) return;
        const toon = (m) => new THREE.MeshToonMaterial({ color: m.color, map: m.map || null, vertexColors: m.vertexColors, transparent: m.transparent, opacity: m.opacity, gradientMap: ramp });
        o.material = Array.isArray(o.material) ? o.material.map(toon) : toon(o.material);
      });
      models[f] = g.scene;
      done();
    }, undefined, done);
  }
}
// Loads the pieces of somebody's own 3D model that these pieces name and that aren't loaded yet.
async function need(pieces) {
  const files = [...new Set(pieces.map((p) => p?.file).filter((f) => typeof f === "string" && /^studio\/[a-z0-9-]+$/.test(f) && !models[f]))], loader = new GLTFLoader();
  await Promise.all(files.map(async (f) => {
    const g = await loader.loadAsync(`${f}.glb`);
    g.scene.traverse((o) => {
      if (!o.isMesh) return;
      o.geometry.computeVertexNormals();
      o.material = new THREE.MeshToonMaterial({ color: o.material.color, gradientMap: ramp });
    });
    models[f] = g.scene;
  }));
}

// Where a camera looks or a light shines, as a faint wedge on the floor. It stops at the walls.
const inside = () => [new THREE.Plane(new THREE.Vector3(1, 0, 0), 0), new THREE.Plane(new THREE.Vector3(-1, 0, 0), state.room.w),
  new THREE.Plane(new THREE.Vector3(0, 0, 1), 0), new THREE.Plane(new THREE.Vector3(0, 0, -1), state.room.d)];
function reach(p) {
  const cam = p.kind === "camera", all = !cam && ROUND[p.type], half = all ? Math.PI : Math.min(cam ? Math.atan(18 / p.lens) : rad(p.spread / 2), 1.45);
  const m = new THREE.Mesh(new THREE.CircleGeometry(all ? 1.6 : cam ? 4 : 3, all ? 28 : 16, -Math.PI / 2 - half, half * 2),
    new THREE.MeshBasicMaterial({ color: cam ? "#8fd3ff" : p.colour, transparent: true, opacity: cam ? (p.id === state.live ? 0.34 : 0.2) : 0.09, depthWrite: false, side: THREE.DoubleSide, clippingPlanes: inside() }));
  m.rotation.x = -Math.PI / 2;
  m.position.y = 0.08 - p.z;
  m.raycast = () => {};
  m.layers.set(1);
  return m;
}

function person(p) {
  if (model()) {
    const root = dummy(p.colour);
    root.scale.setScalar(p.h);
    return root;
  }
  const root = FIGURES[figure()](p.colour), s = p.h / 1.7;
  root.scale.setScalar(s);
  setPose(root.userData.rig, sitting(p) ? p.seat / s : null);
  return root;
}
// Where a piece's shape goes. A sitting dummy sits down backwards, so its feet start in front of the seat;
// one that was just told to sit or stand slides there, it doesn't jump.
function stand(g, p) {
  const u = g.userData, t = rad(p.turn), off = u.off || 0;
  g.position.set(p.x - Math.sin(t) * off + (u.slipX || 0), p.z + (u.lift || 0) + (u.rise || 0), p.y + Math.cos(t) * off + (u.slipY || 0));
}
const near0 = (v, by = 0.004) => Math.abs(v) < by;
const pivot = new THREE.Vector3();
const LIFT = 0.35;   // how far off the floor a person in your hand is
// A person in your hand hangs from it and swings behind the way you carry them, then lands.
function puppet(g, p, now) {
  const u = g.userData, a = u.actor, up = state.held === p.id;
  const dt = Math.min(0.05, Math.max(0.001, (now - (u.seen || now)) / 1000));
  u.seen = now;
  u.lift ||= 0; u.off ||= 0; u.rise ||= 0; u.slipX ||= 0; u.slipY ||= 0;
  if (u.fall === undefined) u.fall = p.down ? 1 : 0;   // somebody already down when the room opens is drawn down, not falling
  u.sx ||= 0; u.sz ||= 0; u.wx ||= 0; u.wz ||= 0; u.fx ||= 0; u.fz ||= 0;
  // Standing, the dummy is up on its long legs; sitting, they stick out in front.
  const legs = !a ? 0 : up || !sitting(p) ? 1 : 0;
  if (a && u.legs === undefined) u.legs = legs;
  const chair = !!a && !up && sitting(p) && !!p.sat;
  const floor = !!a && !up && sitting(p) && !p.sat;
  const want = { lift: up ? LIFT : 0, off: chair ? DUMMY.back * p.h : 0, rise: chair ? Math.max(-0.05, p.seat - DUMMY.seat * p.h) : floor ? DUMMY.floor * p.h : 0 };
  const first = a && u.mode === undefined;
  if (first) { u.off = want.off; u.rise = want.rise; u.px = p.x; u.py = p.y; u.knees = chair ? 1 : 0; }
  const still = !up && (!a || (near0(u.legs - legs) && near0((u.knees || 0) - (chair ? 1 : 0)))) && near0(u.lift) && near0(u.off - want.off) && near0(u.rise - want.rise) && near0(u.slipX) && near0(u.slipY) && near0(u.sx, 0.01) && near0(u.sz, 0.01) && near0(u.wx, 0.05) && near0(u.wz, 0.05) && near0(u.fall - (p.down && !up ? 1 : 0));
  const acts = !a && !up && !p.down && ($("alive").checked || !!p.at);
  if (still && !a && !first && !acts) { u.px = p.x; u.py = p.y; if (u.acted) { u.acted = false; setPose(u.rig, sitting(p) ? p.seat / (p.h / 1.7) : null); shade = true; } return; }
  const ease = (from, to, rate) => (near0(to - from) ? to : from + (to - from) * Math.min(1, dt * rate));
  u.lift = ease(u.lift, want.lift, 14);
  u.off = ease(u.off, want.off, 7);
  u.rise = ease(u.rise, want.rise, 9);
  if (a) { u.legs = ease(u.legs, legs, 5); u.body.userData.model.position.y = DUMMY.legs * u.legs; }
  u.slipX = ease(u.slipX, 0, 6); u.slipY = ease(u.slipY, 0, 6);
  // How fast the hand is going, seen from the person: they trail behind it, and swing on when it stops.
  const t = rad(p.turn), vx = (p.x - (u.px ?? p.x)) / dt, vy = (p.y - (u.py ?? p.y)) / dt;
  u.px = p.x; u.py = p.y;
  const k = Math.min(1, dt * 10);
  u.fx += ((up ? vx * Math.cos(t) + vy * Math.sin(t) : 0) - u.fx) * k;
  u.fz += ((up ? -vx * Math.sin(t) + vy * Math.cos(t) : 0) - u.fz) * k;
  // Only a little: they lean a few degrees behind the hand and settle at once, without swinging to and fro.
  const lean = (v) => Math.max(-0.2, Math.min(0.2, v * 0.07)), w = up ? 6 : 12, damp = up ? 0.75 : 0.9;
  u.wz += ((lean(-u.fx) - u.sz) * w * w - 2 * damp * w * u.wz) * dt; u.sz += u.wz * dt;
  u.wx += ((lean(u.fz) - u.sx) * w * w - 2 * damp * w * u.wx) * dt; u.sx += u.wx * dt;
  if (!up && near0(u.lift) && near0(u.sx, 0.01) && near0(u.sz, 0.01) && near0(u.wx, 0.05) && near0(u.wz, 0.05)) u.sx = u.sz = u.wx = u.wz = 0;
  // They hang from the top of the head, so the feet do the swinging.
  const body = u.body, tall = p.h;
  body.rotation.set(u.sx, 0, u.sz);
  pivot.set(0, tall, 0).applyEuler(body.rotation);
  body.position.set(-pivot.x, tall - pivot.y, -pivot.z);
  // Knocked over, they tip about their feet, away from what hit them, and end up flat on the floor.
  u.fall = ease(u.fall, p.down && !up ? 1 : 0, p.down ? 9 : 7);
  if (u.fall > 0.002) {
    const f = rad(p.fall), dx = Math.cos(f), dz = Math.sin(f), lx = dx * Math.cos(t) + dz * Math.sin(t), lz = -dx * Math.sin(t) + dz * Math.cos(t);
    const over = Math.PI / 2 * (1 - (1 - u.fall) ** 2);
    body.quaternion.setFromAxisAngle(pivot.set(lz, 0, -lx).normalize(), over);
    body.position.set(0, 0.08 * tall * Math.sin(over), 0);
  }
  stand(g, p);
  if (a) {
    const mode = up ? "held" : sitting(p) ? (p.sat ? "chair" : "floor") : "stand", was = u.mode;
    if (was !== mode) {
      u.mode = mode;
      if (mode === "held") play(a, "Idle_A", 0.2, "", 0.6);
      else if (mode === "chair") { if (was === "stand") play(a, "Sit_Chair_Down", 0.15, "Sit_Chair_Idle"); else play(a, "Sit_Chair_Idle", 0.22); }
      else if (mode === "floor") { if (was === "stand") play(a, "Sit_Floor_Down", 0.15, "Sit_Floor_Idle"); else play(a, "Sit_Floor_Idle", 0.25); }
      else if (was === "held") play(a, "Idle_A", 0.2);
      else if (was === "chair") play(a, "Sit_Chair_StandUp", 0.12, "Idle_A");
      else if (was === "floor") play(a, "Sit_Floor_StandUp", 0.12, "Idle_A");
      else play(a, "Idle_A", 0.2);
    }
    a.mixer.update(dt);
    u.knees = ease(u.knees || 0, chair ? 1 : 0, 5);
    u.hung = ease(u.hung || 0, up ? 1 : 0, 6);
    bend(body, u.knees, u.hung);
    // Its outline for picking and for the box round it follows the pose.
    u.tick = (u.tick || 0) + 1;
    if (!still || a.busy || u.tick % 12 === 0) for (const m of body.userData.skinned) { m.computeBoundingBox(); m.computeBoundingSphere(); }
    if (!still || a.busy) shade = true;
  } else {
    if (near0(u.lift) && u.sx === 0 && u.sz === 0) {
      setPose(u.rig, sitting(p) ? p.seat / (p.h / 1.7) : null);
      if (acts) {
        // Talking or listening, and looking at whoever it is: eased, so a change of speaker isn't a jump.
        // Somebody told to look at something looks at that, whoever is talking.
        const part = roles.get(p.id) || {}, mine = p.at ? byId(p.at) : null, to = mine ? face(mine) : part.look;
        let yaw = 0, pitch = 0;
        if (to) {
          const dx = to.x - p.x, dz = to.z - p.y, flatly = Math.hypot(dx, dz);
          yaw = Math.atan2(dx, dz) + rad(p.turn);
          yaw = Math.atan2(Math.sin(yaw), Math.cos(yaw));
          yaw = Math.abs(yaw) > 2 ? 0 : Math.max(-0.75, Math.min(0.75, yaw));
          pitch = Math.max(-0.3, Math.min(0.3, Math.atan2(to.y - (p.z + head(p) - 0.1 * p.h), Math.max(0.3, flatly))));
        }
        u.talk = ease(u.talk || 0, part.talk ? 1 : 0, 2.5);
        u.yaw = ease(u.yaw || 0, yaw, 3); u.pitch = ease(u.pitch || 0, pitch, 3);
        act(u.rig, now, u.talk, u.yaw, u.pitch, p.id);
        u.acted = true;
      }
    } else hang(u.rig, now, u.lift / LIFT, u.sx, u.sz);
    // Someone only talking moves a little, so the shadows keep up every third frame.
    u.tick = (u.tick || 0) + 1;
    if (!still || u.tick % 3 === 0) shade = true;
  }
}
// Who is talking and who is listening, worked out once a frame. People within three metres of each other are in
// one conversation: one of them talks for a few seconds and looks round the others, who look back. Somebody alone
// talks to the camera that is pointed at them.
const roles = new Map();
function cast(now) {
  roles.clear();
  if (!$("alive").checked) return;
  const people = state.pieces.filter((p) => p.kind === "person" && state.held !== p.id), group = new Map();
  for (const p of people) group.set(p, p);
  const top = (p) => { while (group.get(p) !== p) p = group.get(p); return p; };
  for (const p of people) for (const q of people) if (p.id < q.id && Math.hypot(p.x - q.x, p.y - q.y) < 3) group.set(top(q), top(p));
  const sets = new Map();
  for (const p of people) { const t = top(p); if (!sets.has(t)) sets.set(t, []); sets.get(t).push(p); }
  for (const all of sets.values()) {
    if (all.length === 1) {
      const p = all[0], live = onAir(), cam = live && live.at === p.id ? live : state.pieces.find((c) => c.kind === "camera" && c.at === p.id);
      roles.set(p.id, { talk: !!cam, look: cam ? lensAt(cam) : null });
      continue;
    }
    all.sort((x, y) => x.id - y.id);
    const who = all[Math.floor(now / 7000 + all[0].id) % all.length], rest = all.filter((p) => p !== who);
    roles.set(who.id, { talk: true, look: face(rest[Math.floor(now / 3200) % rest.length]) });
    for (const p of rest) roles.set(p.id, { talk: false, look: face(who) });
  }
}
// A click on somebody who is standing about gets a wave back.
function wave(p) {
  const a = three && three.nodes.get(p.id)?.userData.actor;
  if (a && !a.busy && a.name === "Idle_A") play(a, "Waving", 0.15, "Idle_A");
}

const POWER = 10;    // how strong a light at full is, in the 3D view's own terms
function lamp(p, head, shadows) {
  const [, , soft, strong] = LIGHTS[p.type], I = p.power / 100 * strong * POWER;
  let l;
  if (ROUND[p.type]) {
    l = new THREE.PointLight(p.colour, I * 0.8, 12, 1.5);
    l.position.set(0, 0, p.type === "lantern" ? 0.3 : 0);
  } else {
    l = new THREE.SpotLight(p.colour, I, 18, Math.min(rad(p.spread / 2), 1.45), soft * 0.7, 1.5);
    l.position.set(0, 0, { softbox: 0.4, cob: 0.17, panel: 0.07 }[p.type]);
    const aim = new THREE.Object3D();
    aim.position.set(0, 0, 1.5);
    head.add(aim);
    l.target = aim;
    if (shadows) {
      l.castShadow = true;
      l.shadow.mapSize.set(1024, 1024);
      l.shadow.camera.near = 0.25; l.shadow.camera.far = 18;
      l.shadow.bias = -0.0015; l.shadow.normalBias = 0.03;
      // A hard light throws a sharp shadow, a softbox a blurred one.
      l.shadow.radius = 1 + soft * 5;
    }
  }
  head.add(l);
}
const glow = (p) => p.on ? `#${new THREE.Color(p.colour).multiplyScalar(0.45 + 0.55 * p.power / 100).getHexString()}` : "#3a3848";

function shape(p) {
  if (p.kind === "person") return person(p);
  if (GEAR[p.kind]) return gearShape(p, state.room.h - p.z, p.kind === "light" ? glow(p) : "");
  if (p.kind === "shelving") return shelving(p);
  if (p.kind === "led strip") return glowing(new THREE.Mesh(new THREE.BoxGeometry(p.w, p.h, p.d), new THREE.MeshBasicMaterial({ color: p.on ? shine(p.colour, p.power) : "#3a3848" })), 0, p.h / 2, 0);
  const file = p.file || KINDS[p.kind][1];
  if (file && models[file]) {
    const m = models[file].clone(true);
    // The kit's rugs are the colour of its sofas, so a rug takes its own colour to stand apart from them.
    if (!p.file && p.kind.endsWith("rug")) m.traverse((o) => { if (o.isMesh) { o.material = o.material.clone(); o.material.color.lerp(new THREE.Color(p.colour), 0.75); } });
    const box = new THREE.Box3().setFromObject(m), s = box.getSize(new THREE.Vector3()), c = box.getCenter(new THREE.Vector3());
    m.position.set(-c.x, -box.min.y, -c.z);
    const fit = new THREE.Group();
    fit.add(m);
    fit.scale.set(p.w / (s.x || 1), p.h / (s.y || 1), p.d / (s.z || 1));
    return fit;
  }
  const glass = p.kind === "window";
  const b = new THREE.Mesh(new THREE.BoxGeometry(p.w, p.h, p.d), flat(p.colour, glass ? { transparent: true, opacity: 0.55 } : {}));
  b.position.y = p.h / 2;
  return b;
}
function glowing(b, x, y, z) { b.position.set(x, y, z); b.userData.glow = true; return b; }
// Shelves built to size. The front is the open side.
function shelving(p) {
  const g = new THREE.Group(), t = boardOf(p), wood = flat(p.colour), dark = flat(`#${new THREE.Color(p.colour).multiplyScalar(0.7).getHexString()}`);
  const board = (w, h, d, x, y, z, m = wood) => { const b = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), m); b.position.set(x, y, z); g.add(b); };
  const inner = Math.max(0.02, p.w - 2 * t), tops = levelsOf(p), foot = tops[0] - t, lit = p.led !== "none" && new THREE.MeshBasicMaterial({ color: shine(p.glow, p.power) });
  board(t, p.h, p.d, -p.w / 2 + t / 2, p.h / 2, 0); board(t, p.h, p.d, p.w / 2 - t / 2, p.h / 2, 0);
  for (const top of tops) board(inner, t, p.d, 0, top - t / 2, 0);
  for (let c = 1; c < p.cols; c++) board(t, p.h - foot - 2 * t, p.d - 0.01, -inner / 2 + inner * c / p.cols, foot + (p.h - foot) / 2, 0.005);
  if (foot > 0.01) board(inner, foot, 0.012, 0, foot / 2, p.d / 2 - 0.03, dark);
  if (p.back) board(inner, p.h - foot, 0.008, 0, foot + (p.h - foot) / 2, -p.d / 2 + 0.004, dark);
  if (lit && p.led === "shelves") for (const top of tops.slice(1)) g.add(glowing(new THREE.Mesh(new THREE.BoxGeometry(inner, 0.012, 0.012), lit), 0, top - t - 0.006, p.d / 2 - 0.03));
  if (lit && p.led === "back") {
    const z = -p.d / 2 - 0.008, up = p.h - foot - 0.06;
    for (const x of [-p.w / 2 + 0.03, p.w / 2 - 0.03]) g.add(glowing(new THREE.Mesh(new THREE.BoxGeometry(0.012, up, 0.012), lit), x, foot + 0.03 + up / 2, z));
    g.add(glowing(new THREE.Mesh(new THREE.BoxGeometry(p.w - 0.06, 0.012, 0.012), lit), 0, p.h - 0.03, z));
  }
  return g;
}
// The light LEDs throw: soft, all round, and never a shadow of its own.
function ledLight(p, g) {
  const add = (colour, power, x, y, z, share = 1) => { const l = new THREE.PointLight(colour, power / 100 * 0.3 * POWER * share, 5, 1.6); l.position.set(x, y, z); g.add(l); };
  if (p.kind === "shelving") add(p.glow, p.power, 0, p.h * 0.6, p.led === "back" ? -p.d / 2 - 0.12 : p.d / 2 + 0.15);
  else {
    const n = Math.min(3, Math.max(1, Math.round(p.w / 1.2))), z = !p.fixed ? 0 : p.side === "back" ? -0.1 : 0.1;
    for (let i = 0; i < n; i++) add(p.colour, p.power, p.w * ((i + 0.5) / n - 0.5), p.h / 2, z, 1 / n);
  }
}
const kit = (p) => !free(p) && !!(p.file ? models[p.file] : models[KINDS[p.kind][1]]);
// Whether a piece's colour shows: a model from the kit keeps its own colours.
const tinted = (p) => p.kind === "light" || p.kind.endsWith("rug") || (p.kind === "person" && $("person").value !== "wooden") || (!free(p) && !kit(p));

// Each piece gets materials of its own, so one piece can fade without the others.
function own(g) {
  const mats = new Map(), lines = [];
  const one = (m) => { if (!mats.has(m)) mats.set(m, { m: m.clone(), opacity: m.opacity, transparent: m.transparent }); return mats.get(m).m; };
  g.traverse((o) => {
    if (o.isLineSegments) lines.push(o);
    else if (o.isMesh) o.material = Array.isArray(o.material) ? o.material.map(one) : one(o.material);
  });
  g.userData.mats = [...mats.values()];
  g.userData.lines = lines;
}
// Everything about a piece that changes its shape. Where it stands and which way it faces are not part of it.
function shapeKey(p) {
  const a = [p.kind, p.w, p.d, p.h, p.file || "", p.colour, kit(p)];
  if (p.kind === "person") a.push(...(model() ? ["dummy"] : [$("person").value, p.pose, p.seat]));
  if (p.kind === "shelving") a.push(p.shelves, p.cols, p.back, p.led, p.glow, p.power, ledShines(p));
  if (p.kind === "led strip") a.push(p.on, p.power, p.fixed ? p.side : "", ledShines(p));
  if (GEAR[p.kind]) a.push($("aims").checked, p.id === state.live, p.z, state.room.w, state.room.d);
  if (p.kind === "camera") a.push(p.lens, p.prompter);
  if (p.kind === "light") a.push(p.type, p.spread, p.power, p.on, p.stand, p.reach, state.room.h, $("shadows").checked);
  if (p.kind === "camera") a.push(p.mount, p.rail, p.reach, state.room.h);
  return a.join("|");
}
function build(p) {
  const g = new THREE.Group(), body = outlined(shape(p));
  g.add(body);
  g.userData.body = body;
  g.userData.mine = !kit(p) && !body.userData.actor;   // its shapes were made for it alone, so they go when it goes
  body.traverse((o) => { if (o.isMesh) { o.castShadow = p.kind !== "window" && !o.userData.glow; o.receiveShadow = !o.userData.glow; } });
  if (GEAR[p.kind]) {
    const head = g.userData.head = body.userData.head;
    g.userData.base = body.userData.base;
    g.userData.boom = body.userData.boom;
    if (p.kind === "light") {
      // A lamp mustn't cast the shadow of its own softbox.
      head.traverse((o) => { if (o.isMesh) o.castShadow = false; });
      if (p.on) lamp(p, head, $("shadows").checked && state.pieces.filter((q) => q.kind === "light" && q.on && !ROUND[q.type]).indexOf(p) < 6);
    }
    if ($("aims").checked && (p.kind === "camera" || p.on)) g.add(g.userData.reach = reach(p));
  } else if (p.kind === "person") { g.userData.rig = body.userData.rig; g.userData.actor = body.userData.actor; }
  else { own(g); if (ledShines(p)) ledLight(p, g); }
  return g;
}
function drop(g) {
  g.traverse((o) => {
    if (o.isLight) o.dispose?.();
    if (!g.userData.mine) return;
    if (o.isMesh || o.isLineSegments) { o.geometry.userData.edges?.dispose(); o.geometry.dispose(); }
    if (o.isMesh) for (const m of Array.isArray(o.material) ? o.material : [o.material]) m.dispose();
  });
  for (const k of g.userData.mats || []) k.m.dispose();
  if (g.userData.actor) g.userData.actor.mixer.stopAllAction();
  for (const m of g.userData.body.userData.own || []) m.dispose();
  three.group.remove(g);
}

// The walls between you and the room, for the way you are looking: [[x, y], [x, y]] each.
function nearWalls(dir) {
  const { w, d } = state.room, o = state.room.outline || [[0, 0], [w, 0], [w, d], [0, d]];
  let area = 0;
  o.forEach(([x, y], i) => { const [nx, ny] = o[(i + 1) % o.length]; area += x * ny - nx * y; });
  const out = [];
  o.forEach((a, i) => {
    const b = o[(i + 1) % o.length], ex = b[0] - a[0], ey = b[1] - a[1], len = Math.hypot(ex, ey) || 1, s = area > 0 ? 1 : -1;
    if ((ey * dir[0] - ex * dir[1]) * s / len > 0.2) out.push([a, b]);
  });
  return out;
}
function against(p, walls) {
  const t = rad(p.turn), c = Math.cos(t), s = Math.sin(t);
  for (const [lx, ly] of [[-1, -1], [0, -1], [1, -1], [1, 0], [1, 1], [0, 1], [-1, 1], [-1, 0]]) {
    const x = p.x + lx * p.w / 2 * c - ly * p.d / 2 * s, y = p.y + lx * p.w / 2 * s + ly * p.d / 2 * c;
    for (const [a, b] of walls) {
      const ex = b[0] - a[0], ey = b[1] - a[1], k = Math.min(1, Math.max(0, ((x - a[0]) * ex + (y - a[1]) * ey) / (ex * ex + ey * ey || 1)));
      if (Math.hypot(x - a[0] - k * ex, y - a[1] - k * ey) < 0.2) return true;
    }
  }
  return false;
}
// Whether a point on the floor is under a piece.
function over(q, x, y) {
  const t = rad(q.turn), dx = x - q.x, dy = y - q.y, lx = dx * Math.cos(t) + dy * Math.sin(t), ly = -dx * Math.sin(t) + dy * Math.cos(t);
  return Math.abs(lx) <= q.w / 2 && Math.abs(ly) <= q.d / 2;
}
// Tall furniture against a wall you are looking through turns see-through, and the pointer goes past it.
function fade() {
  if (!three) return;
  const dir = state.view === "angle" ? [Math.sin(state.angle), Math.cos(state.angle)] : state.view === "front" ? [Math.sin(state.side * Math.PI / 2), Math.cos(state.side * Math.PI / 2)] : null;
  const near = dir ? nearWalls(dir) : [];
  state.pieces.forEach((p, i) => {
    const g = three.nodes.get(p.id);
    if (!g || !g.userData.mats) return;
    const on = near.length > 0 && i !== state.sel && p.z + p.h > 0.6 && against(p, near);
    if (g.userData.faded === on) return;
    g.userData.faded = on;
    for (const k of g.userData.mats) { k.m.transparent = on || k.transparent; k.m.needsUpdate = true; }
    veil(g, on && !three.solid);
  });
}
function veil(g, on) {
  for (const k of g.userData.mats) { k.m.opacity = on ? 0.14 : k.opacity; k.m.depthWrite = !on; }
  for (const l of g.userData.lines) l.material = on ? FAINT : INK;
}
// A camera in the room sees everything solid, even what has faded out of your way.
function solidly(on) {
  if (three.solid === on) return;
  three.solid = on;
  for (const g of three.nodes.values()) if (g.userData.faded) veil(g, !on);
}

const square = () => Number($("grid").value) || 0;
// Doors and windows are part of the room, not furniture: they lie flat on the nearest wall and slide along it.
const onWall = (p) => p.kind === "door" || p.kind === "window";
function inRoom(x, y) {
  const { w, d } = state.room, o = state.room.outline;
  if (!o) return x > 0 && x < w && y > 0 && y < d;
  let inside = false;
  for (let i = 0, j = o.length - 1; i < o.length; j = i++) {
    const [xi, yi] = o[i], [xj, yj] = o[j];
    if ((yi > y) !== (yj > y) && x < (xj - xi) * (y - yi) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}
function toWall(p) {
  const { w, d } = state.room, o = state.room.outline || [[0, 0], [w, 0], [w, d], [0, d]];
  let best = null;
  o.forEach(([ax, ay], i) => {
    const [bx, by] = o[(i + 1) % o.length], len = Math.hypot(bx - ax, by - ay);
    if (len < 0.3) return;
    const ux = (bx - ax) / len, uy = (by - ay) / len, half = Math.min(p.w / 2, len / 2);
    const t = Math.min(Math.max((p.x - ax) * ux + (p.y - ay) * uy, half), len - half);
    const x = ax + ux * t, y = ay + uy * t, far = Math.hypot(p.x - x, p.y - y);
    if (!best || far < best.far - 0.001) best = { far, x, y, ux, uy };
  });
  if (!best) return;
  let nx = -best.uy, ny = best.ux;
  if (!inRoom(best.x + nx * 0.05, best.y + ny * 0.05)) { nx = -nx; ny = -ny; }
  p.x = round(best.x + nx * p.d / 2); p.y = round(best.y + ny * p.d / 2);
  p.turn = round((deg(Math.atan2(best.uy, best.ux)) + 360) % 360);
}
// Puts a piece's back left corner on a crossing of the squares, so furniture lines up with the walls and each other.
// Only when it is moved: turning a piece, or changing its size, leaves it where it stands.
// What a strip lights best from behind: the wall behind a desk or a screen.
const BACKED = { desk: 1, table: 1, tv: 1, monitor: 1, bed: 1, sofa: 1, "corner sofa": 1, "tv unit": 1 };
const hostFor = (p) => state.pieces.filter((q) => q !== p && !free(q) && !onWall(q) && !q.kind.endsWith("rug") && q.kind !== "led strip" && q.h > 0.15 && over(q, p.x, p.y)).sort((a, b) => a.w * a.d - b.w * b.d)[0];
function fixStrip(p) {
  const q = hostFor(p);
  if (q) {
    if (p.fixed === q.id) return;
    p.fixed = q.id;
    p.side = BACKED[q.kind] ? "back" : "front";
    const under = q.kind === "shelving" ? levelsOf(q).at(-1) - boardOf(q) : q.kind === "tv" || q.kind === "monitor" ? q.h / 2 : q.h - 0.04;
    p.z = round(Math.max(0, q.z + under - p.h));
    tell(`Fixed along the ${p.side} of the ${q.name.toLowerCase()}. It goes where that goes. Drag it off to free it.`, 4500);
    return;
  }
  p.fixed = 0;
  const was = { x: p.x, y: p.y, turn: p.turn };
  toWall(p);
  if (Math.hypot(p.x - was.x, p.y - was.y) > 0.3) Object.assign(p, was);
}
// Every fixed strip sits on its piece's edge, as long as that piece is wide. A strip whose piece has gone is free again.
function fixedStrips() {
  for (const p of state.pieces) {
    if (p.kind !== "led strip" || !p.fixed) continue;
    const q = byId(p.fixed);
    if (!q || q === p) { p.fixed = 0; continue; }
    const t = rad(q.turn), off = p.side === "back" ? -(q.d / 2 + 0.02) : q.d / 2 - 0.03;
    p.x = round(q.x - Math.sin(t) * off); p.y = round(q.y + Math.cos(t) * off);
    p.turn = q.turn; p.w = round(Math.max(0.1, q.w - 0.06));
  }
}
function snap(p) {
  if (p.kind === "led strip") { fixStrip(p); return; }
  if (onWall(p)) { toWall(p); return; }
  const sq = square();
  if (!sq || free(p)) return;
  const side = p.turn % 180 === 90, even = p.turn % 90 === 0, fw = even ? (side ? p.d : p.w) : 0, fd = even ? (side ? p.w : p.d) : 0;
  const to = (v, half, most) => num(Math.round((v - half) / sq) * sq + half, Math.min(half, most), Math.max(most - half, half), v);
  p.x = round(to(p.x, fw / 2, state.room.w));
  p.y = round(to(p.y, fd / 2, state.room.d));
}

function walls() {
  const { scene } = three, { w, d, h } = state.room, sq = square(), key = JSON.stringify([state.room, sq]);
  if (key === three.roomKey) return;
  three.roomKey = key;
  lights();   // the overhead light's shadow covers the whole room, whatever its size
  for (const m of three.room) { scene.remove(m); m.geometry.dispose(); }
  // Drawn from the inside only, so the walls nearest you never hide the room.
  const wall = flat("#3b3650", { side: THREE.BackSide }), none = new THREE.MeshBasicMaterial({ visible: false }), lid = flat("#2c283d");
  // A room that isn't a plain box has an outline: its corners in order, seen from above.
  const outline = state.room.outline, plan = outline ? new THREE.Shape(outline.map(([x, y]) => new THREE.Vector2(x, y))) : null;
  // The floor is the squares themselves, in two tones, counted from the back left corner.
  const tiles = new THREE.DataTexture(new Uint8Array([98, 90, 120, 255, 84, 77, 104, 255, 84, 77, 104, 255, 98, 90, 120, 255]), 2, 2);
  tiles.colorSpace = THREE.SRGBColorSpace;
  tiles.wrapS = tiles.wrapT = THREE.RepeatWrapping;
  tiles.magFilter = tiles.minFilter = THREE.NearestFilter;
  if (sq && plan) tiles.repeat.set(1 / (2 * sq), 1 / (2 * sq));
  else if (sq) { tiles.repeat.set(w / (2 * sq), d / (2 * sq)); tiles.offset.y = Math.ceil(tiles.repeat.y) - tiles.repeat.y; }
  tiles.needsUpdate = true;
  const ground = sq ? flat("#ffffff", { map: tiles, side: THREE.DoubleSide }) : flat("#57506b", { side: THREE.DoubleSide });
  let box, floor, ceiling;
  if (plan) {
    box = new THREE.Mesh(new THREE.ExtrudeGeometry(plan, { depth: h, bevelEnabled: false }), [none, wall]);
    box.rotation.x = Math.PI / 2; box.position.y = h;
    floor = new THREE.Mesh(new THREE.ShapeGeometry(plan), ground);
    floor.rotation.x = Math.PI / 2;
    // The ceiling faces down, so only a camera inside the room ever sees it.
    ceiling = new THREE.Mesh(new THREE.ShapeGeometry(plan), lid);
    ceiling.rotation.x = Math.PI / 2; ceiling.position.y = h;
  } else {
    box = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), [wall, wall, none, none, wall, wall]);
    box.position.set(w / 2, h / 2, d / 2);
    floor = new THREE.Mesh(new THREE.PlaneGeometry(w, d), ground);
    floor.rotation.x = -Math.PI / 2; floor.position.set(w / 2, 0, d / 2);
    ceiling = new THREE.Mesh(new THREE.PlaneGeometry(w, d), lid);
    ceiling.rotation.x = Math.PI / 2; ceiling.position.set(w / 2, h, d / 2);
  }
  for (const m of [box, floor, ceiling]) m.receiveShadow = true;
  three.room = [box, floor, ceiling];
  scene.add(box, floor, ceiling);
}
// Puts every piece's shape where the piece is, turned and tilted as it is.
function pose() {
  for (const p of state.pieces) {
    const g = three.nodes.get(p.id);
    if (!g) continue;
    stand(g, p);
    g.rotation.y = -rad(p.turn);
    const u = g.userData;
    if (u.head) u.head.rotation.x = -rad(p.tilt);
    if (u.base) {
      // The rail stays where it points while the camera turns on it, and the camera rides along it.
      const s = slid(p), t = rad(p.turn), a = rad(p.along), wx = Math.cos(a) * s, wz = Math.sin(a) * s;
      u.base.rotation.y = t - a;
      u.base.userData.carriage.position.x = s;
      u.head.position.x = wx * Math.cos(t) + wz * Math.sin(t);
      u.head.position.z = -wx * Math.sin(t) + wz * Math.cos(t);
      if (u.reach) { u.reach.position.x = u.head.position.x; u.reach.position.z = u.head.position.z; }
    }
    // A boom arm stays where it points while the lamp on its end turns.
    if (u.boom) u.boom.rotation.y = rad(p.turn) - rad(p.swing);
  }
  shade = true;
}
function sync() {
  const { group, nodes, scene } = three, seen = new Set();
  walls();
  for (const p of state.pieces) {
    seen.add(p.id);
    let g = nodes.get(p.id);
    const k = shapeKey(p);
    if (!g || g.userData.key !== k) {
      const lift = g?.userData.lift;
      if (g) drop(g);
      g = build(p);
      g.userData.key = k; g.userData.id = p.id; g.userData.lift = lift;
      g.userData.seen = performance.now();
      nodes.set(p.id, g);
      group.add(g);
    }
  }
  for (const [id, g] of nodes) if (!seen.has(id)) { drop(g); nodes.delete(id); }
  pose();
  if (three.box) { scene.remove(three.box); three.box.dispose(); three.box = null; }
  for (const b of three.boxes || []) { scene.remove(b); b.dispose(); }
  three.boxes = [];
  const ps = state.carry ? [chosen()] : picked(), c = ps[0], g = c && nodes.get(c.id);
  if (g && state.view !== "cam") { three.box = new THREE.BoxHelper(g.userData.body, "#d6c9ff"); three.box.layers.set(1); scene.add(three.box); }
  if (state.view !== "cam") for (const q of ps.slice(1)) {
    const n = nodes.get(q.id);
    if (!n) continue;
    const b = new THREE.BoxHelper(n.userData.body, "#9d8cf0"); b.layers.set(1); scene.add(b); three.boxes.push(b);
  }
}

function draw() {
  follow();
  list();
  strip();
  if (three) { sync(); frame(); }
  info();
}

// ---------- drawing a frame ----------

// The small picture in the corner, and the camera's shot when you look through it, in the canvas's own pixels.
function rects() {
  const c = three.renderer.domElement, W = c.width, H = c.height, v = $("view"), sx = (v.clientWidth || W) / W, sy = (v.clientHeight || H) / H;
  const iw = Math.round(num(v.clientWidth * 0.3, 150, 380, 240) / sx), ih = Math.round(iw * 9 / 16), m = Math.round(10 / sx);
  const sw = Math.min(W, Math.round(H * 16 / 9)), sh = Math.min(H, Math.round(sw * 9 / 16));
  return { W, H, sx, sy, inset: { x: W - m - iw, y: m, w: iw, h: ih }, shot: { x: (W - sw) >> 1, y: (H - sh) >> 1, w: sw, h: sh } };
}
function place(el, r, k) {
  const s = r ? `left:${r.x * k.sx}px;bottom:${r.y * k.sy}px;width:${r.w * k.sx}px;height:${r.h * k.sy}px` : "";
  if (el.hidden !== !r) el.hidden = !r;
  if (r && el.dataset.at !== s) { el.dataset.at = s; el.style.cssText = s; }
}
function look(p) {
  const e = three.eye;
  e.fov = deg(2 * Math.atan(10.125 / p.lens));   // a full-frame sensor, cropped to 16:9
  e.position.copy(lensAt(p));
  // By its turn and tilt, not by a point to look at: straight down has no "up" to go by, and the top of the
  // picture should stay the way the camera is turned.
  e.rotation.set(rad(p.tilt || 0), Math.PI - rad(p.turn), 0, "YXZ");
  e.updateProjectionMatrix();
}
function paint() {
  const { renderer, scene, camera, eye, mini } = three, k = rects(), cam = onAir();
  if (state.view === "cam" && !cam) setView(state.back);
  if (shade) { renderer.shadowMap.needsUpdate = true; shade = false; }
  const pass = (c, r, room) => {
    solidly(!room);
    renderer.setViewport(r.x, r.y, r.w, r.h); renderer.setScissor(r.x, r.y, r.w, r.h);
    // A camera doesn't see itself: its own body would fill the shot.
    const self = c === eye && cam ? three.nodes.get(cam.id) : null, was = self?.visible;
    if (self) self.visible = false;
    renderer.render(scene, c);
    if (self) self.visible = was;
  };
  renderer.setScissorTest(true);
  if (state.view === "cam" && cam) {
    renderer.setViewport(0, 0, k.W, k.H); renderer.setScissor(0, 0, k.W, k.H);
    renderer.setClearColor("#000000"); renderer.clear();
    look(cam); pass(eye, k.shot, false);
    pass(mini, k.inset, false);
    place($("shot"), k.shot, k); place($("finder"), k.inset, k);
  } else {
    pass(camera, { x: 0, y: 0, w: k.W, h: k.H }, true);
    if (cam) { look(cam); pass(eye, k.inset, false); }
    place($("shot"), null, k); place($("finder"), cam ? k.inset : null, k);
  }
}

// What the pictures say under them, and the line about the chosen camera or light.
function info() {
  const cam = onAir(), p = chosen();
  if (cam) {
    const n = cameras().indexOf(cam) + 1;
    $("finder-says").textContent = state.view === "cam" ? "The room. Click to go back." : `${n} · ${cam.name} · ${cam.lens} mm`;
    $("finder").title = state.view === "cam" ? "Back to the room" : `Click to look through ${cam.name}. Scroll here to zoom its lens.`;
    $("shot-says").textContent = `${n} · ${cam.name} · ${caption(cam)}`;
  }
  const says = $("p-says");
  if (!p || !GEAR[p.kind]) { says.textContent = ""; says.classList.remove("bad"); return; }
  const r = reads(p), way = r.block ? ` ${r.block} is in the way.` : "";
  says.classList.toggle("bad", !!r.block);
  if (p.kind === "camera") says.textContent = `${shot(p, r) ? `${shot(p, r)}. ` : ""}${metres(r.far)} to ${r.name}. The frame is ${metres(r.far * 36 / p.lens)} across there.${way}`;
  else if (!p.on) says.textContent = "Switched off.";
  else if (ROUND[p.type]) says.textContent = `Shines all round.${way}`;
  else says.textContent = `${metres(r.far)} to ${r.name}. Lights a patch about ${metres(2 * r.far * Math.tan(rad(p.spread / 2)))} wide there.${way}`;
}

function labels() {
  const el = $("labels"), c = state.carry || state.view === "cam" ? null : chosen(), tools = $("tools"), v = $("view");
  if (state.aiming && (!c || c.id !== state.aiming)) stopAiming();
  if (tools.hidden !== !c) tools.hidden = !c;
  if (c) {
    const g = three.nodes.get(c.id), at = new THREE.Vector3(c.x, c.z + top(c) + 0.12 + (g?.userData.lift || 0), c.y).project(three.camera);
    tools.style.left = `${Math.min(Math.max((at.x + 1) / 2 * v.clientWidth, 120), v.clientWidth - 120)}px`;
    tools.style.top = `${Math.min(Math.max((1 - at.y) / 2 * v.clientHeight, 40), v.clientHeight - 6)}px`;
    const many = picked(), several = many.length > 1;
    const stuck = fixed(c) || several, sit = c.down ? "Stand up" : sitting(c) ? "Stand" : "Sit";
    if ($("t-group").hidden !== !several) $("t-group").hidden = !several;
    if (several) { const says = sameGroup(many) ? "Ungroup" : "Group"; if ($("t-group").textContent !== says) $("t-group").textContent = says; }
    if ($("t-more").hidden !== fixed(c)) $("t-more").hidden = fixed(c);
    if ($("t-more").getAttribute("aria-pressed") !== String(state.adding)) $("t-more").setAttribute("aria-pressed", String(state.adding));
    if ($("t-edit").hidden !== several) $("t-edit").hidden = several;
    const noTurn = (fixed(c) || onWall(c)) && !several;
    if ($("t-left").hidden !== noTurn) $("t-left").hidden = $("t-right").hidden = noTurn;
    if ($("t-at").hidden !== (!canPoint(c) || stuck)) $("t-at").hidden = !canPoint(c) || stuck;
    if ($("t-sit").hidden !== (c.kind !== "person" || several)) $("t-sit").hidden = c.kind !== "person" || several;
    const frames = c.kind === "camera" && !!byId(c.at) && !stuck;
    if (state.adding && !c) state.adding = false;
    if ($("t-frame").hidden !== !frames) $("t-frame").hidden = !frames;
    if (frames && $("t-frame").getAttribute("aria-pressed") !== String(state.framing === c.id)) $("t-frame").setAttribute("aria-pressed", String(state.framing === c.id));
    if (canPoint(c)) {
      const q = byId(c.at), picking = state.aiming === c.id, says = picking ? "Click a target…" : q ? `→ ${q.name}` : c.kind === "person" ? "Look at…" : "Point at…";
      if ($("t-at").textContent !== says) $("t-at").textContent = says;
      if ($("t-at").getAttribute("aria-pressed") !== String(picking || !!q)) $("t-at").setAttribute("aria-pressed", String(picking || !!q));
    }
    if (c.kind === "person" && $("t-sit").textContent !== sit) $("t-sit").textContent = sit;
    const slides = c.kind === "camera" && c.mount === "slider" && !several, running = state.runs.has(c.id);
    if ($("t-part").hidden !== (!slides || stuck)) $("t-part").hidden = !slides || stuck;
    if ($("t-run").hidden !== !slides) $("t-run").hidden = !slides;
    if (slides) {
      const part = state.turns === "head" ? "Turns camera" : "Turns slider", go = running ? "■ Stop" : "▶ Slide";
      if ($("t-part").textContent !== part) $("t-part").textContent = part;
      if ($("t-run").textContent !== go) { $("t-run").textContent = go; $("t-run").setAttribute("aria-pressed", String(running)); }
    }
    const called = several ? `${many.length} pieces` : c.name;
    if (!state.naming && $("t-name").textContent !== called) $("t-name").textContent = called;
  }
  who(c && state.aiming === c.id ? c : null, tools);
  const boom = c && onBoom(c) && !fixed(c) && state.view !== "front" ? c : null, handle = $("foot");
  if (handle.hidden !== !boom) handle.hidden = !boom;
  if (boom) {
    const f = footOf(boom), at = new THREE.Vector3(f.x, boom.z + 0.04, f.y).project(three.camera);
    handle.style.left = `${(at.x + 1) / 2 * v.clientWidth}px`;
    handle.style.top = `${(1 - at.y) / 2 * v.clientHeight}px`;
  }
  const show = ($("names").checked || !!state.aiming) && state.view !== "cam", at = new THREE.Vector3();
  if (!show) { if (el.firstChild) el.replaceChildren(); return; }
  while (el.children.length > state.pieces.length) el.lastChild.remove();
  state.pieces.forEach((p, i) => {
    const s = el.children[i] || el.appendChild(document.createElement("span"));
    if (s.textContent !== p.name) s.textContent = p.name;
    at.set(p.x, p.z + top(p) + 0.1, p.y).project(three.camera);
    s.style.display = at.z < 1 && p !== c ? "" : "none";
    s.style.left = `${(at.x + 1) / 2 * v.clientWidth}px`;
    s.style.top = `${(1 - at.y) / 2 * v.clientHeight}px`;
  });
}

// "Point at…" brings up the people's names first: most of the time it is one of them. Anything else in the
// room can still be clicked.
function who(p, tools) {
  // The framing grid: under a chosen camera's buttons when asked for, and always in the corner of a camera's own shot.
  const box = $("who"), grid = $("framing"), through = state.view === "cam", c = through ? byId(state.live) : state.carry ? null : chosen();
  const f = !p && c && (through || c.id === state.framing) && c.kind === "camera" && byId(c.at) && !fixed(c) ? c : null;
  if (!f && state.framing && !p && !through) state.framing = 0;
  if (grid.hidden !== !f) grid.hidden = !f;
  if (f) {
    framed(grid, f);
    const top = parseFloat(tools.style.top) || 0, above = top > 200;
    grid.style.left = through ? `${$("view").clientWidth - 10}px` : tools.style.left;
    grid.style.top = through ? "40px" : `${above ? top - 46 : top + 6}px`;
    grid.style.transform = through ? "translate(-100%,0)" : above ? "translate(-50%,-100%)" : "translate(-50%,0)";
  }
  if (box.hidden !== !p) box.hidden = !p;
  if (!p) { box.dataset.key = ""; return; }
  // A camera or light is mostly for a person. A person mostly looks at a camera, or at somebody else.
  const people = state.pieces.filter((q) => q !== p && (q.kind === "person" || (p.kind === "person" && q.kind === "camera"))).sort((a, b) => (a.kind === "camera" ? 0 : 1) - (b.kind === "camera" ? 0 : 1));
  const key = JSON.stringify([p.id, p.at, people.map((q) => [q.id, q.name])]);
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    const kids = people.map((q) => {
      const b = document.createElement("button");
      b.type = "button"; b.textContent = q.name; b.dataset.id = q.id;
      b.setAttribute("aria-pressed", String(p.at === q.id));
      return b;
    });
    if (p.at) { const b = document.createElement("button"); b.type = "button"; b.className = "quiet"; b.dataset.id = 0; b.textContent = "Nobody"; kids.push(b); }
    const more = document.createElement("small");
    more.textContent = people.length ? "or click anything else in the room, or the floor" : "Click anything in the room, or the floor";
    box.replaceChildren(...kids, more);
  }
  // Above the buttons on the piece where there is room, under them otherwise.
  const top = parseFloat(tools.style.top) || 0, above = top > 150;
  box.style.left = tools.style.left;
  box.style.top = `${above ? top - 46 : top + 6}px`;
  box.style.transform = above ? "translate(-50%,-100%)" : "translate(-50%,0)";
}
// The little picture of the shot with its nine spots: click where the target should sit.
function framer(el) {
  const shot = document.createElement("div"), auto = document.createElement("button");
  shot.className = "shot";
  for (const f of FRAMES.slice(1)) {
    const b = document.createElement("button");
    b.type = "button"; b.dataset.frame = f; b.title = FRAME_SAYS[f]; b.setAttribute("aria-label", FRAME_SAYS[f]);
    b.style.left = `${[33.33, 50, 66.67]["lcr".indexOf(f[1])]}%`; b.style.top = `${[33.33, 50, 66.67]["tmb".indexOf(f[0])]}%`;
    shot.append(b);
  }
  auto.type = "button"; auto.dataset.frame = "thirds"; auto.className = "auto"; auto.textContent = "Auto";
  auto.title = "A person goes on a third, with room in front of them. A thing goes in the middle.";
  el.append(shot, auto);
  el.addEventListener("click", (e) => {
    const b = e.target.closest("button[data-frame]"), p = el.id !== "framing" ? chosen() : state.view === "cam" ? byId(state.live) : byId(state.framing);
    if (!b || !p || p.kind !== "camera" || fixed(p)) return;
    p.frame = b.dataset.frame;
    sfx("soft-keyboard-click", 0.6);
    tell(p.frame === "thirds" ? `${p.name} chooses the framing itself.` : `${p.name} keeps ${byId(p.at)?.name || "its target"} ${FRAME_SAYS[p.frame].toLowerCase()} in the shot.`, 2500);
    mark(); draw();
  });
}
function framed(el, p) {
  for (const b of el.querySelectorAll("button[data-frame]")) {
    const on = String(b.dataset.frame === p.frame);
    if (b.getAttribute("aria-pressed") !== on) b.setAttribute("aria-pressed", on);
  }
}
function pointed(p, q) {
  stopAiming();
  p.at = q ? q.id : 0;
  // A camera that has just been given a target brings up the grid, to say where in the shot it goes.
  state.framing = q && p.kind === "camera" ? p.id : 0;
  const does = p.kind === "person" ? "looking at" : "pointing at";
  tell(q ? `${p.name} keeps ${does} ${q.name}, wherever either of them goes.` : p.kind === "person" ? `${p.name} looks where they like again.` : `${p.name} stays as it is now.`, 3500);
  sfx("finger-snap", 0.8);
  mark(); draw();
}

// ---------- the pointer ----------

function drag(canvas) {
  const at = new THREE.Vector2(), hit = new THREE.Vector3(), floor = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0), pick = new THREE.Raycaster();
  let held = null;   // a piece being moved: { p, dx, dy, moved }
  let grab = null;   // the room being spun or slid, or a camera being worked: { x, y, moved, mode }
  let pinch = null;  // two fingers: { d, x, y }
  let wheeled = 0;
  const fingers = new Map();
  const aim = (e) => {
    const r = canvas.getBoundingClientRect();
    at.set((e.clientX - r.left) / r.width * 2 - 1, -(e.clientY - r.top) / r.height * 2 + 1);
    pick.setFromCamera(at, three.camera);
    return pick.ray.intersectPlane(floor, hit);
  };
  // The piece under the pointer that can be picked up: not one that has faded out of the way, nor locked furniture.
  const under = (e) => {
    aim(e);
    const can = state.pieces.filter((p) => !fixed(p)).map((p) => three.nodes.get(p.id)).filter((g) => g && g.visible && !g.userData.faded);
    const found = pick.intersectObjects(can, true).find((f) => f.object.isMesh);
    if (!found) return null;
    let o = found.object;
    while (o.parent !== three.group) o = o.parent;
    return byId(o.userData.id);
  };
  // Anything under the pointer that a camera or light could point at: locked furniture too, but not the rug you click the floor through.
  const target = (e, not) => {
    aim(e);
    const can = state.pieces.filter((p) => p !== not && !p.kind.endsWith("rug")).map((p) => three.nodes.get(p.id)).filter((g) => g && g.visible && !g.userData.faded);
    const found = pick.intersectObjects(can, true).find((f) => f.object.isMesh);
    if (!found) return null;
    let o = found.object;
    while (o.parent !== three.group) o = o.parent;
    return byId(o.userData.id);
  };
  // The click that answers "Point at…": a piece to keep pointing at, or a spot on the floor to turn towards.
  const choose = (e) => {
    const p = byId(state.aiming);
    stopAiming();
    canvas.style.cursor = "";
    if (!p) return;
    const q = target(e, p);
    if (q) { pointed(p, q); return; }
    if (aim(e)) {
      p.at = 0;
      const dx = hit.x - p.x, dy = hit.z - p.y;
      if (Math.hypot(dx, dy) > 0.05) p.turn = round((deg(Math.atan2(-dx, dy)) + 360) % 360);
      tell(p.kind === "person" ? `${p.name} faces that way now.` : `${p.name} points that way now, and stays there.`, 3000);
    }
    sfx("finger-snap", 0.8);
    mark(); draw();
  };
  const put = (p, x, y, others = []) => {
    const was = `${p.x},${p.y}`, { w, d } = state.room;
    // With others in tow, the one in hand stops where the first of them would meet a wall, so they keep their places.
    const lo = (k) => Math.max(0, ...others.map((o) => -o[k])), hi = (k, most) => Math.min(most, ...others.map((o) => most - o[k]));
    // A tripod or stand stops at the furniture and slides along it. One that is already in some is let out.
    const kit = !SHOOT && !!GEAR[p.kind] && grounded(p) && !others.length, ox = p.x, oy = p.y, inIt = kit ? blocker(p) : null;
    const stuck = () => { const b = kit && blocker(p); return !!b && b !== inIt; };
    p.x = round(num(x, Math.min(lo("ox"), hi("ox", w)), Math.max(lo("ox"), hi("ox", w)), p.x)); p.y = round(num(y, Math.min(lo("oy"), hi("oy", d)), Math.max(lo("oy"), hi("oy", d)), p.y));
    snap(p);
    if (stuck()) {
      const ny = p.y;
      p.y = oy;
      if (stuck()) { p.x = ox; p.y = ny; if (stuck()) p.y = oy; }
    }
    for (const o of others) { o.q.x = round(num(p.x + o.ox, 0, w, o.q.x)); o.q.y = round(num(p.y + o.oy, 0, d, o.q.y)); }
    if (was === `${p.x},${p.y}`) return false;
    if (!SHOOT) shove([p, ...others.map((o) => o.q)], [p, ...others.map((o) => o.q)]);
    if (!free(p)) sfx("soft-keyboard-click", 0.3);
    follow(); pose(); info();
    ring(p);
    return true;
  };
  const slide = (dx, dy) => {
    const k = (three.camera.right - three.camera.left) / canvas.getBoundingClientRect().width;
    state.pan.x -= dx * k; state.pan.y += dy * k;
    frame();
  };
  // Zooming keeps whatever is under the pointer where it is.
  const zoomAt = (e, by) => {
    const r = canvas.getBoundingClientRect(), c = three.camera, was = state.zoom;
    const nx = (e.clientX - r.left) / r.width * 2 - 1, ny = -(e.clientY - r.top) / r.height * 2 + 1;
    state.zoom = num(state.zoom * by, 0.6, 8, 1);
    state.pan.x += nx * (c.right - c.left) / 2 * (1 - was / state.zoom);
    state.pan.y += ny * (c.top - c.bottom) / 2 * (1 - was / state.zoom);
    frame();
  };
  // Looking through a camera, the same moves work the camera: drag pans and tilts, zooming changes the lens.
  const work = (dx, dy) => {
    const c = onAir(), per = deg(2 * Math.atan(18 / c.lens)) / ($("shot").clientWidth || 800);
    c.at = 0;
    c.turn = ((c.turn - dx * per) % 360 + 360) % 360;
    c.tilt = num(c.tilt + dy * per, -90, 60, c.tilt);
    pose(); info(); list();
  };
  // The lens keeps the part of a millimetre that a small scroll adds up to, so a trackpad zooms as gently as a wheel.
  let fine = { id: 0, mm: 0, at: 0 };
  const lens = (by) => {
    const c = onAir(), was = c.lens;
    if (fine.id !== c.id || Math.round(fine.mm) !== c.lens) fine = { id: c.id, mm: c.lens };
    fine.mm = num(fine.mm * by, 12, 200, c.lens);
    c.lens = Math.round(fine.mm);
    if (c.lens === was) return;
    draw();
    clearTimeout(wheeled); wheeled = setTimeout(mark, 500);
  };
  const two = () => { const [a, b] = [...fingers.values()]; return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; };
  const foot = $("foot");
  let footing = null;   // the stand of a boom being moved: { id, moved }
  foot.addEventListener("pointerdown", (e) => {
    const p = chosen();
    if (!p || !onBoom(p) || fixed(p)) return;
    e.preventDefault();
    foot.setPointerCapture(e.pointerId);
    foot.classList.add("held");
    footing = { id: p.id, moved: false };
  });
  foot.addEventListener("pointermove", (e) => {
    const p = footing && byId(footing.id);
    if (!p || !aim(e)) return;
    const fx = num(hit.x, 0, state.room.w, p.x), fy = num(hit.z, 0, state.room.d, p.y);
    let dx = p.x - fx, dy = p.y - fy, far = Math.hypot(dx, dy);
    if (far < 0.01) { dx = Math.cos(rad(p.swing)); dy = Math.sin(rad(p.swing)); far = 0; }
    const reach = round(num(far, 0.3, 2.5, p.reach)), swing = ((Math.round(deg(Math.atan2(dy, dx))) % 360) + 360) % 360;
    p.swing = swing; p.reach = reach;
    // The arm only slides out so far, and in so far: past that, what is on it comes along.
    if (Math.abs(far - reach) > 0.005) {
      p.x = round(num(fx + Math.cos(rad(swing)) * reach, 0, state.room.w, p.x)); p.y = round(num(fy + Math.sin(rad(swing)) * reach, 0, state.room.d, p.y));
    }
    if (!footing.moved) { footing.moved = true; sfx("soft-tap", 0.6); }
    follow(); pose(); info(); list();
  });
  const footDown = (e) => {
    if (!footing) return;
    const moved = footing.moved;
    footing = null;
    foot.classList.remove("held");
    if (moved) { sfx("book-put-down", 0.7); mark(); draw(); }
  };
  foot.addEventListener("pointerup", footDown);
  foot.addEventListener("pointercancel", footDown);
  canvas.addEventListener("pointerdown", (e) => {
    fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    canvas.setPointerCapture(e.pointerId);
    if (fingers.size === 2) { if (held) { held = null; state.held = state.hand = 0; ring(null); } grab = null; pinch = two(); return; }
    if (state.view === "cam") { grab = { x: e.clientX, y: e.clientY, moved: false, mode: "work" }; return; }
    if (e.button === 1 || e.button === 2) { grab = { x: e.clientX, y: e.clientY, moved: true, mode: "slide" }; return; }
    if (state.aiming) { choose(e); return; }
    if (state.carry) { land(chosen()); return; }
    const p = under(e);
    if (!p) { grab = { x: e.clientX, y: e.clientY, moved: false, mode: state.view === "angle" ? "spin" : "slide" }; return; }
    // With "Pick more" on, a click adds a piece. Pressing one that is already chosen ends that, and drags them all.
    const mod = e.shiftKey || e.ctrlKey || e.metaKey;
    if (state.adding && !mod && picked().includes(p)) state.adding = false;
    else if (mod || state.adding) { toggle(p); sfx("soft-keyboard-click", 0.5); draw(); return; }
    // One of several that are chosen: it takes the lead, and the rest come with it.
    const with_ = picked();
    if (!with_.includes(p)) state.more.clear();
    else if (with_.length > 1) state.more = new Set(with_.map((q) => q.id));
    state.sel = state.pieces.indexOf(p);
    if (p.kind === "camera") state.live = p.id;
    if (state.view !== "front" && aim(e)) {
      const others = picked().filter((q) => q !== p && !fixed(q) && !onWall(q)).map((q) => ({ q, ox: q.x - p.x, oy: q.y - p.y }));
      held = { p, dx: p.x - hit.x, dy: p.y - hit.z, moved: false, others: onWall(p) ? [] : others }; state.hand = p.id;
    }
    draw();
  });
  canvas.addEventListener("pointermove", (e) => {
    const f = fingers.get(e.pointerId);
    if (f) { f.x = e.clientX; f.y = e.clientY; }
    if (pinch && fingers.size === 2) {
      const now = two();
      if (state.view === "cam") { if (pinch.d > 0 && Math.abs(now.d / pinch.d - 1) > 0.02) lens(now.d / pinch.d); else return; }
      else {
        slide(now.x - pinch.x, now.y - pinch.y);
        if (pinch.d > 0) zoomAt({ clientX: now.x, clientY: now.y }, now.d / pinch.d);
      }
      pinch = now;
      return;
    }
    if (state.aiming && !grab) {
      // Choosing what to point at: show what the click would pick.
      if (!fingers.size) { canvas.style.cursor = "crosshair"; hover(target(e, byId(state.aiming))); }
      return;
    }
    if (grab) {
      const dx = e.clientX - grab.x, dy = e.clientY - grab.y;
      if (!grab.moved && Math.abs(dx) + Math.abs(dy) < 4) return;
      grab.moved = true; grab.x = e.clientX; grab.y = e.clientY;
      if (grab.mode === "work") work(dx, dy);
      else if (grab.mode === "spin") { EYE.glide = false; state.angle -= dx * 0.008; frame(); } else slide(dx, dy);
      return;
    }
    const p = held ? held.p : state.carry ? chosen() : null;
    if (!p) {
      // Nothing in hand: show which pieces can be picked up.
      if (!fingers.size && state.view !== "cam") canvas.style.cursor = state.view !== "front" && under(e) ? "grab" : "";
      return;
    }
    if (!aim(e)) return;
    if (put(p, hit.x + (held ? held.dx : 0), hit.z + (held ? held.dy : 0), held ? held.others : []) && held && !held.moved) {
      held.moved = true;
      state.held = p.id;
      canvas.style.cursor = "grabbing";
      if (p.kind === "person") { if (p.down) held.dx = held.dy = 0; p.down = false; sfx("slide-whistle-up", 0.35, 0, 1.25); award("lift"); }
    }
  });
  const letGo = (e) => {
    fingers.delete(e.pointerId);
    if (fingers.size < 2) pinch = null;
    if (grab) {
      // A click on the empty floor, with no drag, lets go of the chosen piece.
      if (grab.mode === "work") { if (grab.moved) mark(); }
      else if (!grab.moved && state.adding) { state.adding = false; draw(); }
      else if (!grab.moved && state.sel !== -1) { state.sel = -1; state.more.clear(); draw(); }
      grab = null;
    }
    if (held) {
      const { p, moved, others } = held;
      held = null; state.held = state.hand = 0;
      canvas.style.cursor = "";
      ring(null);
      if (SHOOT) { hook.letGo?.(p, moved); draw(); return; }
      if (moved) { for (const o of others) { settle(o.q, true); bump(o.q, true); } settle(p); bump(p); sfx(p.kind === "person" ? (sitting(p) ? "good-thunk" : "low-bubble-pop") : free(p) ? "soft-tap" : "book-put-down", 0.8); mark(); draw(); }
      else if (p.kind === "person") { if (p.down) getUp(p); else wave(p); }
    }
  };
  canvas.addEventListener("pointerup", letGo);
  canvas.addEventListener("pointercancel", letGo);
  canvas.addEventListener("dblclick", (e) => { if (!SHOOT && state.view !== "cam" && chosen() && under(e) === chosen()) rename(); });
  canvas.addEventListener("contextmenu", (e) => e.preventDefault());
  // How much one wheel event zooms: a notch of a mouse wheel is a full step, and a trackpad, which sends many small
  // events and goes on sending them after the fingers lift, adds up to the same for the same distance.
  const notches = (e) => {
    const px = e.deltaY * (e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 300 : 1);
    return -Math.max(-1, Math.min(1, e.ctrlKey ? px / 12 : px / 100));
  };
  canvas.addEventListener("wheel", (e) => {
    e.preventDefault();
    const n = notches(e);
    if (!n) return;
    if (state.view === "cam") lens(1.06 ** n); else zoomAt(e, 1.12 ** n);
  }, { passive: false });
  // Scrolling over the little picture of a camera's shot zooms that camera, without going into it.
  $("finder").addEventListener("wheel", (e) => {
    e.preventDefault();
    const n = notches(e);
    if (n && state.view !== "cam" && onAir()) lens(1.06 ** n);
  }, { passive: false });
}

// The sounds are from the sound effects built into Studio, which anyone may use (CC0). A beep stands in until they have loaded.
const SOUNDS = ["soft-tap", "good-thunk", "book-put-down", "clean-mouth-pop", "low-bubble-pop", "soft-keyboard-click", "light-switch-click", "quick-air-whoosh", "camera-shutter-snap",
  "plucked-strings-jingle", "glockenspiel-chime", "metal-latch", "padlock-opens", "vinyl-rewind", "slide-whistle-up", "bubble", "glass-ding", "finger-snap", "light-rope-whoosh"];
const files = {}, clips = {};
function loadSounds() {
  for (const n of SOUNDS) fetch(asset(`sounds/${n}.mp3`)).then((a) => (a.ok ? a.arrayBuffer() : null)).then((b) => { if (b) { files[n] = b; if (sound) decode(n); } }).catch(() => {});
}
function decode(n) {
  const b = files[n];
  delete files[n];
  sound.decodeAudioData(b).then((a) => { clips[n] = a; }, () => {});
}
let sound = null;
// Inside Studio (data-quiet names Studio's own state) the page must never be heard in a take: the laptop it is open on may be
// recording its own microphone. So there the radio starts switched off, and while anything reads or records, or Studio doesn't
// answer, nothing here makes a sound and the radio is switched off for good, until it is switched on again by hand.
let hush = Boolean(HAS.quiet);
function quiet(now) {
  if (now === hush) return;
  hush = now;
  try { if (sound) { if (now) sound.suspend(); else sound.resume(); } } catch (e) { /* no sound here */ }
  if (now && $("music").checked) { $("music").checked = false; tell("Studio is reading or recording, so the radio is off and the room is silent.", 5000); }
  music();
}
async function listen() {
  let busy = true;
  try {
    const answer = await fetch(HAS.quiet, { cache: "no-store" });
    if (answer.ok) busy = ((await answer.json()).apps || []).some((a) => (a.busy || []).length > 0);
  } catch (e) { /* no answer counts as busy */ }
  quiet(busy);
}
// The music from Gorilla Box, quietly: one tune after another, and round again. A page may only make a sound
// once it has been clicked or typed in, so it starts then if it couldn't start by itself.
// It is a little radio station: the Gorilla Box tunes where this copy has them, then chill tracks that are free for anybody
// to use (CC0, from Soundza's SoundKit and FreePD), in a new order each visit, with a jingle between them.
const RADIO = "Gorilla FM";
const FREE = [["a-place-i-call-home", "A Place I Call Home"], ["casual-afternoon", "Casual Afternoon"], ["city-sunshine", "City Sunshine", "Kevin MacLeod"], ["first-light-particles", "First Light Particles"],
  ["hot-spring-town", "Hot Spring Town"], ["magic-town", "Magic Town"], ["peaceful-days", "Peaceful Days"], ["prairie-nights", "Prairie Nights"], ["sand-castles", "Sand Castles"],
  ["screen-saver", "Screen Saver", "Kevin MacLeod"], ["study-and-relax", "Study and Relax", "Kevin MacLeod"], ["summer-memories", "Summer Memories"], ["where-time-stands-still", "Where Time Stands Still"], ["where-was-i", "Where Was I"]];
const TUNES = ((has) => [...[["waiting-music", "Elevator music"], ["whiskey-waltz", "Whiskey Waltz"], ["alley-catz", "Alley Catz"]].filter(([file]) => has.includes(file)),
  ...(has.includes("radio") ? FREE.map(([file, title, by]) => [`radio/${file}`, title, by]) : [])])((HAS.tunes || "").split(","));
// The first tune stays first. The rest come in a different order every time.
for (let i = TUNES.length - 1; i > 1; i--) { const j = 1 + Math.floor(Math.random() * i); [TUNES[i], TUNES[j]] = [TUNES[j], TUNES[i]]; }
const playing = () => `${TUNES[tuneAt][1]}${TUNES[tuneAt][2] ? `, by ${TUNES[tuneAt][2]}` : ""}`;
const tune = new Audio();
tune.preload = "auto";
let tuneAt = 0;
let tuneWeb = null;   // only if this page may not play a music file: the same music through the sound effects' way
const tuneFile = () => asset(`sounds/${TUNES[tuneAt][0]}.mp3`);
function music() {
  if (!TUNES.length) return;
  if (hush && $("music").checked) $("music").checked = false;
  const wanted = $("music").checked, on = wanted && !document.hidden, loud = num($("music-vol").value, 0, 100, 25) / 100 * 0.6;
  if ($("mute").getAttribute("aria-pressed") !== String(wanted)) $("mute").setAttribute("aria-pressed", String(wanted));
  const says = wanted ? `${RADIO}: ${TUNES[tuneAt][1]}` : "Radio off";
  if ($("mute-says").textContent !== says) $("mute-says").textContent = says;
  $("mute").title = wanted ? `${RADIO} is playing ${playing()}. Click to switch it off (M).` : `Switch ${RADIO} on (M)`;
  $("skip").hidden = !wanted;
  $("skip").title = `Now: ${playing()}. Play the next tune.`;
  if (tuneWeb) {
    try {
      if (!sound) { sound = new AudioContext(); for (const n of Object.keys(files)) decode(n); }
      if (!tuneWeb.gain) { tuneWeb.gain = sound.createGain(); tuneWeb.gain.connect(sound.destination); }
      tuneWeb.gain.gain.value = on ? loud : 0;
      const n = tuneAt;
      if (on && !tuneWeb.from && !tuneWeb.busy) {
        tuneWeb.busy = true;
        fetch(tuneFile()).then((r) => (r.ok ? r.arrayBuffer() : Promise.reject())).then((bytes) => sound.decodeAudioData(bytes)).then((clip) => {
          tuneWeb.busy = false;
          if (n !== tuneAt) { music(); return; }
          const from = tuneWeb.from = sound.createBufferSource();
          from.buffer = clip;
          from.onended = () => { if (tuneWeb.from === from) { tuneWeb.from = null; tuneEnded(); } };
          from.connect(tuneWeb.gain); from.start();
        }).catch(() => { tuneWeb.busy = false; });
      }
    } catch (e) { /* no sound here */ }
    return;
  }
  tune.volume = loud;
  if (on) tune.play().catch(() => {}); else tune.pause();
}
// A tune that plays to its end is followed by the station's jingle, then the next one.
let tuneGap = 0;
function tuneEnded() {
  if ($("music").checked && !document.hidden) sfx("plucked-strings-jingle", 0.45);
  clearTimeout(tuneGap);
  tuneGap = setTimeout(nextTune, 1600);
}
// On to the next tune, and back to the first after the last.
function nextTune() {
  clearTimeout(tuneGap);
  tuneAt = (tuneAt + 1) % TUNES.length;
  if (tuneWeb) { const was = tuneWeb.from; tuneWeb.from = null; if (was) { try { was.stop(); } catch (e) { /* it had ended */ } } }
  else tune.src = tuneFile();
  music();
}
function loadMusic() {
  if (HAS.quiet) { $("music").checked = false; listen(); setInterval(listen, 2000); }
  if (!TUNES.length) {
    // This copy has no music in it, so nothing offers any.
    for (const id of ["mute", "skip"]) $(id).hidden = true;
    for (const id of ["music", "music-vol"]) $(id).closest("label").hidden = true;
    return;
  }
  tune.addEventListener("error", () => { if (!tuneWeb) { tuneWeb = {}; if (sound || navigator.userActivation?.hasBeenActive) music(); } });
  tune.addEventListener("ended", tuneEnded);
  tune.src = tuneFile();
  music();
  for (const e of ["pointerdown", "keydown"]) addEventListener(e, music, { once: true });
  $("music").addEventListener("change", music);
  $("music-vol").addEventListener("input", music);
  $("mute").addEventListener("click", () => {
    if (hush) { tell("Studio is reading or recording, or isn't answering, so the radio stays off.", 4000); return; }
    $("music").checked = !$("music").checked; music(); tell($("music").checked ? `${RADIO} on: ${playing()}.` : `${RADIO} off.`, 2500); });
  $("skip").addEventListener("click", () => { nextTune(); tell(`Now playing on ${RADIO}: ${playing()}.`, 3000); });
  document.addEventListener("visibilitychange", music);
}
// Play one of them: how loud (1 is as recorded), after how many seconds, and how fast (which also lifts its pitch).
function sfx(name, loud = 1, then = 0, rate = 1) {
  if (SHOOT || !$("sound").checked || hush) return;
  try {
    if (!sound) { sound = new AudioContext(); for (const n of Object.keys(files)) decode(n); }
    const a = clips[name];
    if (!a) { blip(520 * rate, 0.04, then); return; }
    const from = sound.createBufferSource(), g = sound.createGain();
    from.buffer = a; from.playbackRate.value = rate;
    g.gain.value = 0.5 * loud;
    from.connect(g).connect(sound.destination);
    from.start(sound.currentTime + then);
  } catch (e) { /* no sound here */ }
}
function blip(pitch, long = 0.07, then = 0) {
  if (!$("sound").checked || hush) return;
  try {
    if (!sound) { sound = new AudioContext(); for (const n of Object.keys(files)) decode(n); }
    const o = sound.createOscillator(), g = sound.createGain(), t = sound.currentTime + then;
    o.type = "square"; o.frequency.value = pitch;
    g.gain.setValueAtTime(0.04, t); g.gain.exponentialRampToValueAtTime(0.001, t + long);
    o.connect(g).connect(sound.destination);
    o.start(t); o.stop(t + long);
  } catch (e) { /* no sound here */ }
}

let toast = 0;
// A short note over the room, where you are looking.
function tell(text, ms = 4500) {
  if (SHOOT) { hook.tell?.(text); return; }
  const t = $("toast");
  t.textContent = text;
  t.hidden = !text;
  clearTimeout(toast);
  if (text) toast = setTimeout(() => { t.hidden = true; }, ms);
}
// ---------- badges ----------

// Small things to find out you can do. Each is earned once, and kept for next time where the page can keep things.
const BADGES = [
  ["first", "Moving in", "Put something in the room."],
  ["crew", "Lights, camera", "Have a camera and a light in the room."],
  ["look", "Director's chair", "Look through a camera."],
  ["cut", "Vision mixer", "Cut from one camera to another while you look through one."],
  ["lift", "Puppet master", "Pick a person up."],
  ["sit", "Take a seat", "Sit someone on a sofa or chair."],
  ["aim", "On target", "Make a camera or light keep pointing at a person."],
  ["three", "Three-point", "Light one person with three lights at once."],
  ["mood", "Mood lighting", "Turn the room lights right down, with a coloured light on."],
  ["exact", "Dialled in", "Type an exact number for a camera or light."],
  ["slide", "Smooth operator", "Run a slider while you look through its camera."],
  ["saved", "In the can", "Save a set-up."],
  ["group", "Roadie", "Group some pieces, to move them as one."],
  ["tumble", "Stunt double", "Knock someone over with a piece of furniture."],
];
const won = new Set(), queue = [];
let showing = 0;
function award(id) {
  if (SHOOT || won.has(id) || !BADGES.some((b) => b[0] === id)) return;
  won.add(id);
  queue.push(id);
  badges();
  earn(BADGE_POINTS);
  if (!showing) nextBadge();
  saveGame();
}
// Badges, points and what has been added, kept together for next time.
function saveGame() {
  if (db && stored) db.doc("sandbox/badges").set({ json: JSON.stringify({ won: [...won], points, adds: [...timesAdded] }), at: Date.now() }).catch(() => {});
}
function loadGame(json) {
  const had = JSON.parse(json), ids = Array.isArray(had) ? had : Array.isArray(had.won) ? had.won : [];
  for (const id of ids) if (BADGES.some((b) => b[0] === id)) won.add(id);
  // Badges earned before there were points are worth their points now.
  points = Math.max(points, Array.isArray(had) ? won.size * BADGE_POINTS : num(had.points, 0, 1e6, 0));
  if (Array.isArray(had.adds)) for (const [k, n] of had.adds) if (typeof k === "string" && n > 0) timesAdded.set(k, Math.max(timesAdded.get(k) || 0, Math.round(n)));
  badges(); level();
}

// ---------- points and levels ----------

// Points for kit you put in the room, most the first time you add each kind of thing, and for each badge.
// A level is never lost: the points are for what you've done, not for what is in the room now.
const BADGE_POINTS = 20;
const LEVELS = [
  [0, "Empty room, big dreams."],
  [20, "A phone propped on some books still counts."],
  [50, "You own a tripod now. There's no going back."],
  [90, "You've started saying \"B-roll\" out loud."],
  [140, "Your friends have stopped asking what you're filming."],
  [200, "The courier knows you by name."],
  [280, "Welcome to the fold."],
  [380, "You say \"we'll fix it in post\" and mean it."],
  [500, "You have strong opinions about softboxes."],
  [650, "Someone called you a DP and you didn't correct them."],
  [820, "You've run out of plug sockets."],
  [1000, "Roll credits. That's the top level."],
];
let points = 0, newest = 0, popping = 0;
const timesAdded = new Map();
const levelOf = (n) => { let l = 0; while (l + 1 < LEVELS.length && n >= LEVELS[l + 1][0]) l++; return l; };
// What a piece is worth the first time, and the name its repeats are counted under.
function worth(p) {
  if (p.kind === "camera") return [`camera/${p.mount}/${p.hire}/${p.prompter ? 1 : 0}`, 25 + ({ gimbal: 10, slider: 15, boom: 10, ceiling: 10 }[p.mount] || 0) + (p.prompter ? 15 : 0)];
  if (p.kind === "light") return [`light/${p.type}/${p.stand}/${p.hire}`, 20 + ({ boom: 10, ceiling: 5 }[p.stand] || 0)];
  if (p.kind === "person") return ["person", 15];
  if (onWall(p)) return [p.kind, 5];
  if (p.kind === "shelving") return [`shelving/${p.led === "none" ? 0 : 1}`, p.led === "none" ? 15 : 25];
  if (p.kind === "led strip") return ["led strip", 15];
  return [p.kind, 10];
}
// A new piece put down: full points the first time, half the next, and so on down to 1.
function score(p) {
  const [key, base] = worth(p), n = timesAdded.get(key) || 0;
  timesAdded.set(key, n + 1);
  earn(Math.max(1, Math.round(base / 2 ** n)));
  saveGame();
}
function earn(n) {
  const was = levelOf(points);
  points += n;
  const now = levelOf(points);
  level();
  const pop = $("level-pop");
  pop.textContent = `+${n}`;
  pop.classList.remove("go"); void pop.offsetWidth; pop.classList.add("go");
  clearTimeout(popping); popping = setTimeout(() => pop.classList.remove("go"), 1400);
  if (now > was) { queue.push({ level: now }); if (!showing) nextBadge(); }
}
function level() {
  const l = levelOf(points), top = l + 1 >= LEVELS.length, from = LEVELS[l][0], to = top ? from : LEVELS[l + 1][0];
  const part = top ? 1 : (points - from) / (to - from);
  $("level-n").textContent = l + 1;
  $("level-title").textContent = `Level ${l + 1} filmmaker`;
  $("level-line").textContent = LEVELS[l][1];
  $("level-points").textContent = top ? `${points} points. There's no level after this one.` : `${points} points. ${to - points} more for level ${l + 2}.`;
  for (const id of ["level-bar", "level-bar-2"]) $(id).firstElementChild.style.width = `${Math.round(part * 100)}%`;
}
// One at a time, so that three earned at once don't land on top of each other.
function nextBadge() {
  const id = queue.shift(), b = $("badge");
  if (!id) { showing = 0; b.hidden = true; return; }
  const up = typeof id === "object";
  // Two levels at once show as the higher one.
  if (up && queue.some((q) => typeof q === "object")) return nextBadge();
  const [, title, how] = up ? [0, `Level ${id.level + 1} filmmaker`, LEVELS[id.level][1]] : BADGES.find((x) => x[0] === id);
  $("badge-kind").textContent = up ? "Level up" : "Badge";
  b.classList.toggle("up", up);
  $("badge-title").textContent = title;
  $("badge-how").textContent = !up && won.size === BADGES.length ? "That's all of them. Nice work." : how;
  b.hidden = false;
  b.classList.remove("pop"); void b.offsetWidth; b.classList.add("pop");
  if (up) { sfx("slide-whistle-up", 0.55); sfx("plucked-strings-jingle", 0.8, 0.3); }
  else if (won.size === BADGES.length) { sfx("plucked-strings-jingle", 0.8); sfx("glockenspiel-chime", 0.6, 0.45, 1.25); }
  else sfx("glockenspiel-chime", 0.6, 0, 1 + 0.03 * won.size);
  showing = setTimeout(nextBadge, 3200);
}
// The list in the menu: what you have, and how to get the rest.
function badges() {
  $("badges-count").textContent = `${won.size} of ${BADGES.length}`;
  const list = $("badges-list");
  list.textContent = "";
  for (const [id, title, how] of BADGES) {
    const row = document.createElement("p"), icon = document.createElement("span"), words = document.createElement("span"), name = document.createElement("b");
    row.className = won.has(id) ? "badge-row won" : "badge-row";
    icon.className = "px"; icon.style.setProperty("--x", won.has(id) ? 15 : 25);
    icon.setAttribute("aria-hidden", "true");
    name.textContent = title;
    words.append(name, document.createElement("br"), won.has(id) ? "Done" : how);
    row.append(icon, words);
    list.append(row);
  }
}
// The ones that depend on what is in the room, looked at after each change.
function check() {
  const ps = state.pieces;
  if (ps.length) award("first");
  if (ps.some((p) => p.kind === "camera") && ps.some((p) => p.kind === "light")) award("crew");
  const people = new Set(ps.filter((p) => p.kind === "person").map((p) => p.id));
  if (ps.some((p) => p.kind === "person" && p.sat)) award("sit");
  if (ps.some((p) => GEAR[p.kind] && people.has(p.at))) award("aim");
  const lit = {};
  for (const p of ps) if (p.kind === "light" && p.on && people.has(p.at)) lit[p.at] = (lit[p.at] || 0) + 1;
  if (Object.values(lit).some((n) => n >= 3)) award("three");
  const hsl = {};
  if (state.dim <= 15 && ps.some((p) => p.kind === "light" && p.on && new THREE.Color(p.colour).getHSL(hsl).s > 0.35)) award("mood");
}

const tips = {};
function tip(name, text) { if (!tips[name]) { tips[name] = true; tell(text, 7000); } }

// ---------- sitting ----------

const isSeat = (q) => !free(q) && (SEATS.test(q.kind) || SEATS.test(q.name));
// A person held a little above the floor looks nearer a seat than their feet are, so a seat counts from a step away.
const REACH = 0.25;
const seatUnder = (p) => state.pieces.filter((q) => isSeat(q) && over({ ...q, w: q.w + 2 * REACH, d: q.d + 2 * REACH }, p.x, p.y)).sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
const down = new THREE.Raycaster(), from = new THREE.Vector3(), DOWN = new THREE.Vector3(0, -1, 0);
// Reads a seat's own shape, whatever model it is: how high its cushion is, and which side its back is on.
// Measured in the seat's own directions, so it holds wherever the seat is moved or turned.
function seatOf(q) {
  const g = three && three.nodes.get(q.id);
  if (!g) return null;
  const u = g.userData;
  if (u.seat && u.seat.key === u.key) return u.seat;
  const meshes = [];
  u.body.traverse((o) => { if (o.isMesh) meshes.push(o); });
  const was = g.scale.x, t = rad(q.turn), c = Math.cos(t), s = Math.sin(t);
  g.scale.setScalar(1); stand(g, q); g.rotation.y = -t; g.updateMatrixWorld(true);
  const nx = Math.round(num(q.w / 0.05, 6, 40, 12)), ny = Math.round(num(q.d / 0.05, 6, 40, 12)), cells = [];
  let high = 0;
  for (let i = 0; i < nx; i++) for (let j = 0; j < ny; j++) {
    const lx = ((i + 0.5) / nx - 0.5) * q.w, ly = ((j + 0.5) / ny - 0.5) * q.d;
    down.set(from.set(q.x + lx * c - ly * s, q.z + q.h + 1, q.y + lx * s + ly * c), DOWN);
    const hit = down.intersectObjects(meshes, false)[0], h = hit ? hit.point.y - q.z : 0;
    if (h > 0.05) { cells.push([lx, ly, h]); high = Math.max(high, h); }
  }
  g.scale.setScalar(was); g.updateMatrixWorld(true);
  const seat = u.seat = { key: u.key, on: [], f: null, backed: false, level: 0, cell: Math.max(q.w / nx, q.d / ny) };
  if (!cells.length) return seat;
  // The cushion is the biggest level patch at a height you could sit on.
  const lows = cells.filter((k) => k[2] >= 0.15 && k[2] <= Math.min(0.75, high) + 0.001);
  let level = high, most = 0;
  for (const k of lows) { const n = lows.filter((o) => Math.abs(o[2] - k[2]) <= 0.03).length; if (n > most) { most = n; level = k[2]; } }
  if (most < cells.length * 0.06) level = high;
  seat.on = cells.filter((k) => Math.abs(k[2] - level) <= 0.05);
  const mid = (a, n) => a.reduce((sum, k) => sum + k[n], 0) / a.length;
  seat.level = mid(seat.on, 2);
  // Whatever stands taller than the cushion is the back (and the arms, which cancel out left and right).
  const tall = cells.filter((k) => k[2] >= seat.level + 0.15);
  if (tall.length >= cells.length * 0.04) {
    const dx = mid(seat.on, 0) - mid(tall, 0), dy = mid(seat.on, 1) - mid(tall, 1);
    seat.f = Math.abs(dx) > Math.abs(dy) ? [Math.sign(dx), 0] : [0, Math.sign(dy) || 1];
    seat.backed = true;
  } else if (!q.file) seat.f = [0, 1];
  return seat;
}
// The places to sit on a seat, for this person: where, how high, and which way they face.
function spotsOn(q, p) {
  const seat = seatOf(q);
  if (!seat || !seat.on.length) return null;
  const t = rad(q.turn), c = Math.cos(t), s = Math.sin(t);
  let f = seat.f;
  if (!f) {
    // No back to go by: face into the room, across the short way of a long bench.
    const tx = state.room.w / 2 - q.x, ty = state.room.d / 2 - q.y, lx = tx * c + ty * s, ly = -tx * s + ty * c;
    f = q.w > q.d * 1.4 || (q.d <= q.w * 1.4 && Math.abs(ly) >= Math.abs(lx)) ? [0, Math.sign(ly) || 1] : [Math.sign(lx) || 1, 0];
  }
  const side = [f[1], -f[0]], half = seat.cell / 2;
  const along = seat.on.map((k) => k[0] * f[0] + k[1] * f[1]), across = seat.on.map((k) => k[0] * side[0] + k[1] * side[1]);
  const a0 = Math.min(...along) - half, a1 = Math.max(...along) + half, b0 = Math.min(...across) - half, b1 = Math.max(...across) + half;
  // The little dummy is a good deal wider than a person, so fewer of them fit on a sofa.
  const k = p.h / 1.7, n = Math.max(1, model() && p.kind === "person" ? Math.floor((b1 - b0) / (DUMMY.wide * k)) : Math.round((b1 - b0) / 0.62));
  // How far forward of the back to sit: the dummy's big head needs room, the others sit with their knees at the edge.
  const a = !seat.backed ? (a0 + a1) / 2 : model() ? Math.max(a0 + 0.1, Math.min(a0 + DUMMY.deep * p.h, a1 - 0.05)) : Math.max(a0 + 0.14 * k, a1 - 0.33 * k);
  const spots = [];
  for (let i = 0; i < n; i++) {
    const b = b0 + (i + 0.5) * (b1 - b0) / n, lx = f[0] * a + side[0] * b, ly = f[1] * a + side[1] * b;
    const under = seat.on.filter((o) => Math.hypot(o[0] - lx, o[1] - ly) <= 0.15);
    if (!under.length) continue;   // no cushion here: the corner of a corner sofa, say
    spots.push({ i, x: q.x + lx * c - ly * s, y: q.y + lx * s + ly * c, h: under.reduce((sum, o) => sum + o[2], 0) / under.length });
  }
  if (!spots.length) {
    const lx = seat.on.reduce((sum, o) => sum + o[0], 0) / seat.on.length, ly = seat.on.reduce((sum, o) => sum + o[1], 0) / seat.on.length;
    spots.push({ i: 0, x: q.x + lx * c - ly * s, y: q.y + lx * s + ly * c, h: seat.level });
  }
  return { spots, turn: ((q.turn + deg(Math.atan2(-f[0], f[1]))) % 360 + 360) % 360, edge: Math.max(0.05, a1 - a) };
}
// The free place on this seat nearest to where the person is.
function spotFor(p, q) {
  const on = spotsOn(q, p);
  if (!on) return null;
  const taken = new Set(state.pieces.filter((o) => o !== p && o.kind === "person" && o.sat === q.id).map((o) => o.spot || 0));
  const open = on.spots.filter((sp) => !taken.has(sp.i));
  if (!open.length) return null;   // every place on it is taken
  const far = (sp) => Math.hypot(sp.x - p.x, sp.y - p.y);
  return { ...open.reduce((best, sp) => (far(sp) < far(best) ? sp : best)), turn: on.turn };
}
function sit(p, q, sp) {
  p.pose = "sit"; p.sat = q.id; p.spot = sp.i; p.down = false;
  p.x = round(sp.x); p.y = round(sp.y); p.turn = round(sp.turn);
  p.seat = round(num(q.z + sp.h, 0.1, 1.5, 0.45));
}
// Everybody sitting on a seat stays on it: they go where it goes, and stand up if it is taken away.
function seated() {
  for (const p of state.pieces) {
    if (p.kind !== "person" || !p.sat || p.id === state.hand || p.id === state.held) continue;
    const q = byId(p.sat);
    if (!q) { p.pose = "stand"; p.sat = 0; p.perch = false; continue; }
    const on = spotsOn(q, p);
    if (on) sit(p, q, { ...(on.spots.find((sp) => sp.i === (p.spot || 0)) || on.spots[0]), turn: on.turn });
  }
}
// A person put down on a seat sits on it, in a proper place and facing the right way. Moved off it again, they stand up.
function settle(p, quiet = false) {
  if (p.kind !== "person") return;
  const q = seatUnder(p), sp = q && spotFor(p, q);
  if (sp) {
    const news = p.sat !== q.id;
    sit(p, q, sp);
    if (news && !quiet) tell(`Sitting on the ${q.name.toLowerCase()}.`, 2500);
  } else if (q && spotsOn(q, p)) {
    // Somebody has every place on it: stand in front of it instead of inside it.
    const on = spotsOn(q, p), t = rad(on.turn), step = on.edge + 0.25;
    const sp = on.spots.reduce((best, o) => (Math.hypot(o.x - p.x, o.y - p.y) < Math.hypot(best.x - p.x, best.y - p.y) ? o : best));
    p.pose = "stand"; p.sat = 0;
    p.x = round(num(sp.x - Math.sin(t) * step, 0, state.room.w, p.x)); p.y = round(num(sp.y + Math.cos(t) * step, 0, state.room.d, p.y));
    if (!quiet) tell(`No room left on the ${q.name.toLowerCase()}.`, 2500);
  } else if (q) {
    // Its shape isn't there to read yet: sit in the middle of where they were put.
    const news = p.sat !== q.id;
    p.pose = "sit"; p.sat = q.id; p.spot = 0;
    p.seat = round(num(q.z + (q.file ? Math.min(q.h, 0.45) : q.h * 0.5), 0.2, 1.2, 0.45));
    if (!q.file) p.turn = q.turn;
    if (news && !quiet) tell(`Sitting on the ${q.name.toLowerCase()}.`, 2500);
  } else if (p.pose === "sit") { p.pose = "stand"; p.sat = 0; p.perch = false; }   // off a seat, they stand up
}
// While you carry a person over a seat, a ring shows the place they would sit.
function ring(p) {
  if (!three) return;
  const q = p && p.kind === "person" && seatUnder(p), sp = q && spotFor(p, q);
  if (!sp) { if (three.ring) three.ring.visible = false; return; }
  if (!three.ring) {
    three.ring = new THREE.Mesh(new THREE.RingGeometry(0.15, 0.21, 28), new THREE.MeshBasicMaterial({ color: "#d6c9ff", side: THREE.DoubleSide, depthTest: false, transparent: true, opacity: 0.95 }));
    three.ring.rotation.x = -Math.PI / 2;
    three.ring.renderOrder = 5;
    three.ring.layers.set(1);
    three.ring.raycast = () => {};
    three.scene.add(three.ring);
  }
  three.ring.position.set(sp.x, q.z + sp.h + 0.03, sp.y);
  three.ring.visible = true;
}
// The box round whatever a click would point the camera or light at.
function hover(q) {
  const id = q ? q.id : 0;
  if (!three || (three.overId || 0) === id) return;
  three.overId = id;
  if (three.over) { three.scene.remove(three.over); three.over.dispose(); three.over = null; }
  const g = q && three.nodes.get(q.id);
  if (g) { three.over = new THREE.BoxHelper(g.userData.body, "#ffffff"); three.over.layers.set(1); three.scene.add(three.over); }
}
function stopAiming() {
  if (!state.aiming) return;
  state.aiming = 0;
  hover(null);
  if (three) three.renderer.domElement.style.cursor = "";
}
// Putting down what came off the shelf.
function land(p) {
  state.carry = false; state.held = 0;
  ring(null);
  p.born = performance.now();
  sfx(p.kind === "person" ? "low-bubble-pop" : free(p) ? "soft-tap" : "book-put-down"); sfx("clean-mouth-pop", 0.5, 0.05);
  settle(p); bump(p);
  // A slider goes down square to where its camera looks, so the camera slides across the shot.
  if (p.kind === "camera" && p.mount === "slider") { follow(); p.along = Math.round(p.turn) % 360; }
  mark();
  draw();
  if (newest === p.id) { newest = 0; score(p); }
  const q = GEAR[p.kind] && byId(p.at);
  if (q) tip("follow", `${p.name} keeps pointing at ${q.name}. Press "→ ${q.name}" on it to pick someone or something else.`);
  else if (GEAR[p.kind] && !state.lock && state.pieces.filter((q) => !free(q)).length > 2) tip("lock", "Tip: lock the furniture, above the room, so only cameras, lights and people move.");
  else if (p.kind === "camera") tip("cam", "Its shot shows in the corner. Click that picture to look through the camera.");
}
function take(kind, label, more = {}) {
  if (state.carry) state.pieces.splice(state.sel, 1);
  const p = adopt(piece(kind, { ...more, name: fresh(kind, more.hire ? HIRE[more.hire][0] : "") }));
  state.pieces.push(p);
  state.sel = state.pieces.length - 1;
  state.carry = !!three;
  newest = p.id;
  p.born = performance.now();
  if (GEAR[kind]) p.at = nearest(p)?.id || 0;
  if (kind === "camera") state.live = p.id;
  state.held = kind === "person" && three ? p.id : 0;
  snap(p);
  if (state.view === "front" || state.view === "cam") setView("angle");
  sfx("clean-mouth-pop", 0.7);
  draw();
  if (three) tell(`Move over the room and click to put the ${label.toLowerCase()} down.`, 3000); else { mark(); newest = 0; score(p); }
}
function copy() {
  const ps = picked();
  if (!ps.length || state.carry) return;
  const can = ps.filter((p) => !fixed(p) && !onWall(p));
  if (!can.length) { tell(fixed(ps[0]) ? lockedSays(ps[0], "copy or move this one") : "A door or window is added from The room, on the left."); return; }
  const step = square() || 0.25, made = [], groups = new Map();
  let next = Math.max(0, ...state.pieces.map((q) => q.group || 0));
  for (const p of can) {
    const q = adopt(piece(p.kind, { ...bare(p), id: 0, sat: 0, group: 0, name: fresh(p.kind, GEAR[p.kind] ? "" : p.name.replace(/ \d+$/, "")) }));
    const far = can.length > 1 ? step * 2 : free(p) ? 0.5 : step;
    q.x = round(num(p.x + far, 0, state.room.w, p.x)); q.y = round(num(p.y + (can.length > 1 ? far : free(p) ? 0 : step), 0, state.room.d, p.y));
    // The copies of a group are a group of their own.
    if (p.group) { if (!groups.has(p.group)) groups.set(p.group, ++next); q.group = groups.get(p.group); }
    q.born = performance.now();
    state.pieces.push(q); made.push(q);
  }
  state.sel = state.pieces.indexOf(made[0]);
  state.more = made.length > 1 ? new Set(made.map((q) => q.id)) : new Set();
  sfx("clean-mouth-pop", 0.7); sfx("clean-mouth-pop", 0.7, 0.09, 1.3);
  mark(); draw();
}
function remove() {
  const ps = picked();
  if (!ps.length) return;
  const can = ps.filter((p) => !fixed(p));
  if (!can.length) { tell(lockedSays(ps[0], "remove this one")); return; }
  state.pieces = state.pieces.filter((p) => !can.includes(p));
  for (const p of can) state.runs.delete(p.id);
  state.sel = -1; state.more.clear(); state.carry = false; state.held = 0;
  sfx("quick-air-whoosh", 0.7); sfx("low-bubble-pop", 0.6, 0.12, 0.8);
  if (can.length > 1) tell(`${can.length} pieces removed. Undo brings them back.`, 3000);
  mark(); draw();
}
function turnBy(p, by) {
  const ps = picked().filter((q) => !fixed(q) && !onWall(q));
  if (picked().length > 1 && picked().includes(p)) {
    // Several at once turn about their middle, as if they stood on one board.
    if (!ps.length) return;
    const a = rad(by), cs = Math.cos(a), sn = Math.sin(a), { w, d } = state.room;
    const cx = (Math.min(...ps.map((q) => q.x)) + Math.max(...ps.map((q) => q.x))) / 2, cy = (Math.min(...ps.map((q) => q.y)) + Math.max(...ps.map((q) => q.y))) / 2;
    for (const q of ps) {
      const dx = q.x - cx, dy = q.y - cy;
      q.x = round(num(cx + dx * cs - dy * sn, 0, w, q.x)); q.y = round(num(cy + dx * sn + dy * cs, 0, d, q.y));
      q.turn = round(((q.turn + by) % 360 + 360) % 360);
      for (const k of ["along", "swing"]) if (Number.isFinite(q[k])) q[k] = ((Math.round(q[k] + by) % 360) + 360) % 360;
    }
    sfx("soft-keyboard-click", 0.5);
    mark(); draw();
    return;
  }
  if (onWall(p)) { tell(`A ${p.kind} stays flat on its wall. Drag it to another wall to turn it.`, 3500); return; }
  // A slider turns with the camera on it, unless the arrows were switched to the camera alone.
  // A camera that keeps pointing at someone goes on doing so while its rail turns under it.
  const rig = p.kind === "camera" && p.mount === "slider" && state.turns !== "head";
  if (rig) p.along = ((Math.round(p.along + by) % 360) + 360) % 360;
  if (!rig || !p.at) p.turn = round(((p.turn + by) % 360 + 360) % 360);
  if (canPoint(p) && !rig) p.at = 0;
  sfx("soft-keyboard-click", 0.5);
  shove([p], [p]);
  mark(); draw();
}
// Sit down or stand up, by the button or S. Told to sit, a person takes the nearest seat within reach;
// with none about, the dummy sits on the floor. Standing up, they step off the front of the seat.
function sitOrStand(p) {
  if (p.down) { getUp(p); return; }
  const g = three && three.nodes.get(p.id), was = g && g.position.clone();
  if (sitting(p)) {
    const q = byId(p.sat), on = q && spotsOn(q, p);
    p.pose = "stand"; p.sat = 0; p.perch = false;
    if (on) {
      const t = rad(p.turn), step = on.edge + 0.2;
      p.x = round(num(p.x - Math.sin(t) * step, 0, state.room.w, p.x)); p.y = round(num(p.y + Math.cos(t) * step, 0, state.room.d, p.y));
    }
  } else {
    const reach = (q) => Math.max(q.w, q.d) / 2 + 1;
    const best = state.pieces.filter((q) => isSeat(q) && Math.hypot(q.x - p.x, q.y - p.y) <= reach(q)).map((q) => ({ q, sp: spotFor(p, q) }))
      .filter((o) => o.sp).sort((a, b) => Math.hypot(a.sp.x - p.x, a.sp.y - p.y) - Math.hypot(b.sp.x - p.x, b.sp.y - p.y))[0];
    if (best) { sit(p, best.q, best.sp); tell(`Sitting on the ${best.q.name.toLowerCase()}.`, 2500); }
    else if (model()) { p.pose = "sit"; p.sat = 0; p.perch = true; tip("floor", "No seat within reach, so they sit on the floor. Drop them on a sofa or chair to sit there."); }
    else tell("No seat within reach. Drop them on a sofa or chair and they sit down.", 3500);
  }
  if (g && was) {
    // Slide to the new place from where they are.
    const u = g.userData, t = rad(p.turn), off = u.off || 0;
    u.slipX = was.x - (p.x - Math.sin(t) * off); u.slipY = was.z - (p.y + Math.cos(t) * off);
  }
  sfx(sitting(p) ? "good-thunk" : "light-rope-whoosh", 0.8);
  mark(); draw();
}
// "Point at…": the next click says who or what the camera or light keeps pointing at.
function pointAt(p) {
  if (state.aiming === p.id) { stopAiming(); tell(""); return; }
  state.aiming = p.id;
  const does = p.kind === "person" ? "look at" : "point at", names = state.pieces.some((q) => q !== p && (q.kind === "person" || (p.kind === "person" && q.kind === "camera")));
  tell(names ? `Pick who ${p.name} should ${does}, or click anything else in the room. Esc to leave it.` : `Click what ${p.name} should ${does}, or the floor to turn that way. Esc to leave it.`, 15000);
  sfx("soft-tap");
}
// Type a new name on the piece itself.
function rename() {
  const p = chosen(), box = $("t-type");
  if (!p || state.carry || state.view === "cam") return;
  state.naming = true;
  $("tools").classList.add("naming");
  box.value = p.name;
  box.focus(); box.select();
}
function named(yes) {
  if (!state.naming) return;
  const p = chosen(), v = $("t-type").value.trim().slice(0, 40);
  state.naming = false;
  $("tools").classList.remove("naming");
  if (yes && p && v && v !== p.name) { p.name = v; mark(); draw(); }
}

// The shelf: every kind of piece as a small picture, made by drawing its model tiny.
function shelf() {
  const box = $("shelf");
  let small = null;
  try { small = new THREE.WebGLRenderer({ antialias: false, alpha: true, preserveDrawingBuffer: true }); small.setSize(40, 40, false); } catch (e) { /* names only */ }
  const find = document.createElement("input"), none = document.createElement("span");
  find.type = "search"; find.id = "shelf-find"; find.className = "find"; find.placeholder = "Find a piece"; find.autocomplete = "off";
  find.setAttribute("aria-label", "Find a piece to add");
  none.className = "none"; none.textContent = "Nothing called that."; none.hidden = true;
  // Typing narrows the shelf to what matches, by its name or its group. Enter takes the first one.
  find.addEventListener("input", () => {
    const words = find.value.toLowerCase().split(/\s+/).filter(Boolean);
    let any = false, head = null;
    for (const el of box.children) {
      if (el.classList.contains("group")) { head = el; el.hidden = true; continue; }
      if (el.tagName !== "BUTTON") continue;
      const on = words.every((w) => el.dataset.find.includes(w));
      el.hidden = !on;
      if (on) { any = true; if (head) head.hidden = false; }
    }
    none.hidden = any;
    box.scrollLeft = 0;
  });
  find.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { const b = box.querySelector("button:not([hidden])"); if (b) { b.click(); find.blur(); } }
    else if (e.key === "Escape") { find.value = ""; find.dispatchEvent(new Event("input")); find.blur(); }
    else return;
    e.preventDefault(); e.stopPropagation();
  });
  const out = [find, none];
  for (const [heading, items] of SHELF) {
    if (HAS.hire === "off" && heading === "GORILLAGEAR kit") continue;
    const h = document.createElement("span");
    h.className = heading.startsWith("GORILLAGEAR") ? "group real" : "group"; h.textContent = heading;
    out.push(h);
    for (const [kind, label = KINDS[kind][0], more] of items) {
      const b = document.createElement("button"), name = document.createElement("span");
      b.type = "button";
      name.textContent = label;
      if (small) {
        const scene = new THREE.Scene(), one = outlined(shape(piece(kind, more))), cam = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.1, 100);
        lit(scene); scene.add(one);
        const size = new THREE.Box3().setFromObject(one), mid = size.getCenter(new THREE.Vector3()), r = size.getSize(new THREE.Vector3()).length() / 2 || 1;
        cam.left = cam.bottom = -r; cam.right = cam.top = r;
        cam.position.set(mid.x + 20, mid.y + 14.1, mid.z + 20); cam.lookAt(mid); cam.updateProjectionMatrix();
        small.render(scene, cam);
        // Copied onto a little canvas of its own, which every page's rules allow (a data: picture is refused in Studio).
        const pic = document.createElement("canvas");
        pic.width = small.domElement.width; pic.height = small.domElement.height; pic.className = "thumb";
        pic.getContext("2d").drawImage(small.domElement, 0, 0);
        b.append(pic);
      }
      b.append(name);
      const real = hireOf(piece(kind, more));
      if (real.length) {
        const cost = document.createElement("small");
        cost.textContent = `${pounds(hireSum(real))} a day`;
        b.append(cost); b.classList.add("real");
        b.title = `To hire from GORILLAGEAR: ${real.map((k) => HIRE[k][0]).join(", ")}`;
      }
      b.dataset.find = `${label} ${kind} ${heading} ${real.length ? "hire gorilla gear real" : ""}`.toLowerCase();
      b.addEventListener("click", () => take(kind, label, more));
      out.push(b);
    }
  }
  box.replaceChildren(...out);
  if (small) { small.dispose(); small.forceContextLoss(); }
}

// ---------- a game controller ----------
// An Xbox controller, or any with the usual layout, does what the keys and the mouse do. The page looks at it once for
// each picture drawn, and only while this window is the one in use.
// data-pad="none" on the page leaves a controller alone: where the page lives beside a prompter, the controller is the presenter's.
const PAD = { was: [], next: 0, at: 0, seen: -1, off: HAS.pad === "none" };
const padKey = (key, more = {}) => keys({ key, target: document.body, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, preventDefault() {}, ...more });
function rumble(strong = 0.3, ms = 60) {
  try { navigator.getGamepads?.()[PAD.seen]?.vibrationActuator?.playEffect?.("dual-rumble", { duration: ms, weakMagnitude: strong, strongMagnitude: strong / 2 }); } catch (e) { /* no rumble here */ }
}
function padSays(on, name = "") {
  const chip = $("pad");
  if (!chip) return;
  chip.hidden = !on;
  chip.title = on ? `${name || "A controller"} is connected. Open Keys for what each button does.` : "";
}
// A push of the stick is one step of the arrow key that goes most nearly that way on the screen, however the room is turned.
function padMove(x, y) {
  const cam = three.camera, o = new THREE.Vector3(0, 0, 0).project(cam);
  let best = "", most = 0.3;
  for (const [key, wx, wz] of [["ArrowRight", 1, 0], ["ArrowLeft", -1, 0], ["ArrowDown", 0, 1], ["ArrowUp", 0, -1]]) {
    const v = new THREE.Vector3(wx, 0, wz).project(cam), dx = v.x - o.x, dy = v.y - o.y, len = Math.hypot(dx, dy) || 1, dot = (dx * x - dy * y) / len;
    if (dot > most) { most = dot; best = key; }
  }
  if (best) padKey(best);
}
function pad(now) {
  if (PAD.off || !three || !document.hasFocus()) return;
  let gp = null;
  try { gp = [...(navigator.getGamepads?.() || [])].find((g) => g && g.connected && g.buttons.length >= 16) || null; }
  catch (e) { PAD.off = true; document.documentElement.dataset.pad = "off"; padSays(false); return; }   // the page it is shown in doesn't let it see controllers
  if (!gp) { if (PAD.seen >= 0) { PAD.seen = -1; PAD.was = []; padSays(false); tell("Controller gone. The mouse and keys still work.", 3000); } return; }
  if (PAD.seen !== gp.index) { PAD.seen = gp.index; padSays(true, gp.id.replace(/\s*\(.*$/, "")); tell("Controller connected. Left stick moves the chosen piece, right stick turns the room. Open Keys for the rest.", 6000); rumble(0.5, 120); }
  const dt = Math.min(now - (PAD.at || now), 50) / 1000; PAD.at = now;
  const dead = (v) => (Math.abs(v) < 0.22 ? 0 : (v - Math.sign(v) * 0.22) / 0.78), down = gp.buttons.map((b) => b.pressed || b.value > 0.5), hit = (i) => down[i] && !PAD.was[i];
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "") && document.activeElement.type !== "range";
  if (typing || document.querySelector("dialog[open]")) { PAD.was = down; return; }
  const p = chosen(), rx = dead(gp.axes[2] || 0), ry = dead(gp.axes[3] || 0), lx = dead(gp.axes[0] || 0), ly = dead(gp.axes[1] || 0), zoom = (gp.buttons[7]?.value || 0) - (gp.buttons[6]?.value || 0);
  // The right stick turns and tips the room, the triggers zoom. Looking through a camera they are left alone.
  if (state.view !== "cam" && (rx || ry || Math.abs(zoom) > 0.05)) {
    if (state.view !== "angle") { if (state.view === "front") state.angle = state.side * Math.PI / 2; else if (state.view === "top") state.tilt = 1.2; setView("angle"); }
    EYE.glide = false;
    state.angle -= rx * dt * 1.9;
    state.tilt = num(state.tilt - ry * dt * 1.1, 0.2, 1.45, state.tilt);
    if (Math.abs(zoom) > 0.05) state.zoom = num(state.zoom * (1 + zoom * dt * 1.0), 0.6, 8, 1);
    frame();
  }
  // The left stick or the cross moves the chosen piece, a step at a time and faster the harder it is pushed.
  const cross = [(down[15] ? 1 : 0) - (down[14] ? 1 : 0), (down[13] ? 1 : 0) - (down[12] ? 1 : 0)], push = Math.hypot(lx, ly);
  if (p && !state.carry && push && now >= PAD.next) { PAD.next = now + 260 - 200 * Math.min(1, push); padMove(lx, ly); }
  if (!push) PAD.next = Math.min(PAD.next, now);
  const n = state.pieces.length;
  if (n && (hit(4) || hit(5))) { state.sel = ((state.sel < 0 ? (hit(5) ? -1 : 0) : state.sel) + (hit(5) ? 1 : -1) + n) % n; state.more = new Set(); sfx("soft-tap", 0.6); draw(); }
  if (hit(0)) {            // A: what the piece does. With nothing chosen, the first piece.
    if (!p) { if (n) { state.sel = 0; draw(); } }
    else if (p.kind === "person") padKey("s");
    else if (p.kind === "camera") { if (state.view !== "cam") cut(cameras().indexOf(p)); through(); }
    else if (p.kind === "light" || p.kind === "led strip") { p.on = !p.on; sfx("light-switch-click"); mark(); draw(); }
    else padKey("r");
  }
  if (hit(1)) padKey("Escape");                                // B: let go, or back out
  if (hit(2) && p) padKey("r", { shiftKey: !GEAR[p.kind] });   // X: turn it a little
  if (hit(3) && p) copy();                                     // Y: another one the same
  if (p && !fixed(p) && (hit(12) || hit(13)) && !push) {       // up and down on the cross: higher and lower
    const by = hit(12) ? 0.05 : -0.05;
    if (GEAR[p.kind]) p.h = round(num(p.h + by, 0.15, Math.max(0.15, state.room.h - p.z - 0.1), p.h)); else if (p.kind !== "person") p.z = round(num(p.z + by, 0, 6, p.z));
    mark(); draw();
  }
  if (hit(8)) travel(-1);                                      // View: undo
  if (hit(9)) $("cube-home").click();                          // Menu: the view back to how it opens
  if (hit(11) && state.view !== "cam") setView(state.view === "top" ? "angle" : "top");
  if (hit(10)) through();
  PAD.was = down;
}

// Alt+Enter is full screen, as on Studio's other pages (../alt-enter.js), but written out here: this page is also one file by itself.
function fullKey(e) {
  if (e.key !== "Enter" || !e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  if (e.repeat) return;
  const page = document.documentElement;
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  // Full screen by F11 it is the window that is, and only asking for a size brings it back
  else if (matchMedia("(display-mode: fullscreen)").matches) resizeTo(Math.round(screen.availWidth * 0.8), Math.round(screen.availHeight * 0.8));
  else page.requestFullscreen?.().catch(() => {});
}

function keys(e) {
  const f = e.target, typing = f.tagName === "TEXTAREA" || f.tagName === "SELECT" || (f.tagName === "INPUT" && !/^(checkbox|button|file|range)$/.test(f.type));
  if (e.ctrlKey || e.metaKey) {
    const k = e.key.toLowerCase();
    if (e.altKey || typing) return;   // a box you type in keeps its own undo
    if (k === "z") travel(e.shiftKey ? 1 : -1);
    else if (k === "y") travel(1);
    else if (k === "d") copy();
    else if (k === "a") {
      const all = state.pieces.filter((q) => !fixed(q) && !onWall(q));
      if (!all.length || state.carry || state.view === "cam") return;
      state.sel = state.pieces.indexOf(all[0]); state.more = all.length > 1 ? new Set(all.map((q) => q.id)) : new Set();
      tell(`${all.length} pieces chosen. Drag one and they all move.`, 3000);
      draw();
    }
    else return;
    e.preventDefault();
    return;
  }
  if (typing || e.altKey) return;
  const p = chosen(), k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
  // A slider you are on keeps its arrow keys.
  if (f.tagName === "INPUT" && f.type === "range" && k.startsWith("Arrow")) return;
  if (/^[1-9]$/.test(k)) cut(Number(k) - 1);
  else if (k === "c") through();
  else if (k === "l") { $("lock").checked = !state.lock; locked(); }
  else if (k === "m") $("mute").click();
  else if (k === "/") { $("shelf-find")?.focus(); e.preventDefault(); }
  else if (k === "Escape") {
    if (state.aiming) { stopAiming(); tell(""); }
    else if (state.framing) { state.framing = 0; draw(); }
    else if (state.carry) { state.pieces.splice(state.sel, 1); state.sel = -1; state.carry = false; state.held = 0; draw(); }
    else if (state.view === "cam") setView(state.back);
    else if (p) { state.sel = -1; draw(); }
    else return;
  } else if (!p || state.carry) return;
  else if (k === "F2") rename();
  else if (k === "Delete" || k === "Backspace") remove();
  else if (k === "g" && picked().length > 1) group();
  else if (picked().length > 1) {
    const ps = picked().filter((q) => !fixed(q) && !onWall(q)), sq = e.shiftKey ? 0.01 : square() || 0.05, move = { ArrowLeft: [-sq, 0], ArrowRight: [sq, 0], ArrowUp: [0, -sq], ArrowDown: [0, sq] }[k];
    if (k === "r") turnBy(p, e.shiftKey ? 15 : 90);
    else if (move && ps.length) {
      // All of them or none: nobody is left behind at a wall.
      const { w, d } = state.room;
      if (ps.every((q) => q.x + move[0] >= 0 && q.x + move[0] <= w && q.y + move[1] >= 0 && q.y + move[1] <= d)) { for (const q of ps) { q.x = round(q.x + move[0]); q.y = round(q.y + move[1]); } sfx("soft-keyboard-click", 0.3); shove(ps, ps); mark(); draw(); }
    } else return;
  }
  else if (fixed(p)) { if (k === "r" || k.startsWith("Arrow")) tell(lockedSays(p, "move this one")); return; }
  else if (k === "r") turnBy(p, GEAR[p.kind] ? (e.shiftKey ? 1 : 5) : e.shiftKey || free(p) ? 15 : 90);
  else if (k === "s" && p.kind === "person") sitOrStand(p);
  else if (k === "p" && canPoint(p)) pointAt(p);
  else {
    const sq = free(p) ? (e.shiftKey ? 0.01 : 0.05) : square() || 0.05, move = { ArrowLeft: [-sq, 0], ArrowRight: [sq, 0], ArrowUp: [0, -sq], ArrowDown: [0, sq] }[k];
    if (!move) return;
    const ox = p.x, oy = p.y, minds = free(p) && grounded(p) && !(p.kind === "person" && p.sat), inIt = minds ? blocker(p) : null;
    p.x = round(num(p.x + move[0], 0, state.room.w, p.x)); p.y = round(num(p.y + move[1], 0, state.room.d, p.y));
    // The arrows don't walk a tripod or a person into the furniture.
    const hits = minds && blocker(p);
    if (hits && hits !== inIt) { p.x = ox; p.y = oy; blip(160, 0.05); return; }
    sfx("soft-keyboard-click", 0.3);
    settle(p);
    shove([p], [p]);
    mark(); draw();
  }
  e.preventDefault();
}

// ---------- undo, and keeping the room ----------

const bare = (p) => { const { born, ...rest } = p; return rest; };
const whole = () => JSON.stringify({ room: state.room, pieces: state.pieces.map(bare), live: state.live, dim: state.dim });
const past = [];
let step = -1;
// Call after anything the person did that changed the room: it becomes one step that Undo takes back.
function mark() {
  if (state.carry) return;
  if (SHOOT) { hook.changed?.(); return; }   // nothing is kept here: Multicam is told what moved
  const s = whole();
  if (s === past[step]) return;
  past.length = step + 1;
  past.push(s);
  if (past.length > 200) past.shift();
  step = past.length - 1;
  arrows();
  keep();
  check();
}
function arrows() { $("undo").disabled = step <= 0; $("redo").disabled = step >= past.length - 1; }
function travel(by) {
  if (state.carry) { state.pieces.splice(state.sel, 1); state.sel = -1; state.carry = false; state.held = 0; }
  named(false);
  const s = past[step + by];
  if (!s) { blip(160, 0.05); draw(); tell(by < 0 ? "Nothing more to undo." : "Nothing to redo.", 1500); return; }
  step += by;
  const was = chosen()?.id;
  load(JSON.parse(s));
  state.sel = state.pieces.findIndex((p) => p.id === was);
  arrows(); keep();
  sfx(by < 0 ? "vinyl-rewind" : "light-rope-whoosh", 0.5);
  draw();
  tell(by < 0 ? "Undone" : "Redone", 900);
}
function roomOf(o) {
  const r = { w: num(o?.w, 1.5, 20, 10), d: num(o?.d, 1.5, 20, 5), h: num(o?.h, 1.8, 6, 4) };
  const line = o?.outline;
  if (Array.isArray(line) && line.length >= 3 && line.length <= 64 && line.every((c) => Array.isArray(c) && c.length === 2 && c.every(Number.isFinite))) r.outline = line.map(([x, y]) => [x, y]);
  return r;
}
// Puts a saved room back. Any model files it names must be loaded already.
function load(o) {
  state.room = roomOf(o.room);
  $("room-w").value = state.room.w; $("room-d").value = state.room.d; $("room-h").value = state.room.h;
  state.pieces = [];
  for (const q of Array.isArray(o.pieces) ? o.pieces.slice(0, 80) : []) if (q && typeof q === "object") state.pieces.push(adopt(piece(q.kind, q)));
  state.live = Number.isInteger(o.live) ? o.live : 0;
  state.dim = Math.round(num(o.dim, 0, 100, 60));
  state.sel = -1; state.carry = false; state.held = 0;
  lights();
}

let db = null, stored = false, saving = false, again = false, later = 0;
const sets = [];   // saved set-ups: { id, name, pieces, dim }
// The room is kept for next time, a moment after each change.
function keep() {
  if (!db || !stored) return;
  clearTimeout(later);
  later = setTimeout(async () => {
    if (saving) { again = true; return; }
    saving = true;
    try { await db.doc("sandbox/room").set({ json: JSON.stringify({ ...JSON.parse(whole()), lock: state.lock, lockLights: state.lockLights, lockCams: state.lockCams }), at: Date.now() }); }
    catch (e) { /* it will try again at the next change */ }
    saving = false;
    if (again) { again = false; keep(); }
  }, 1500);
}
// Outside Claude the page has no store of its own, so the room, set-ups and level are kept in this browser.
function ownStore() {
  const key = (path) => `room-builder/${path}`;
  try { localStorage.setItem(key("try"), "1"); localStorage.removeItem(key("try")); } catch (e) { return null; }
  const read = (k) => { try { return JSON.parse(localStorage.getItem(k)); } catch (e) { return null; } };
  return {
    doc: (path) => ({
      get: async () => { const data = read(key(path)); return { exists: data !== null, data: () => data }; },
      set: async (data) => { localStorage.setItem(key(path), JSON.stringify(data)); },
      delete: async () => { localStorage.removeItem(key(path)); },
    }),
    collection: (name) => ({
      get: async () => ({ docs: Object.keys(localStorage).filter((k) => k.startsWith(key(name) + "/")).map((k) => ({ data: () => read(k) || {} })) }),
    }),
  };
}
async function storage() {
  db = window.claude?.use ? await window.claude.use("db").catch(() => null) : window.ROOM_STORE ? window.ROOM_STORE(ownStore()) : ownStore();
  setups();
  if (!db) { $("keep-says").textContent = "This screen can't keep things for next time, so set-ups last until you close the page."; return; }
  $("keep-says").textContent = "Looking for your room from last time.";
  // Give up after a while, and then save nothing: a slow answer doesn't mean that nothing is stored.
  const soon = (promise) => Promise.race([promise, new Promise((_, no) => setTimeout(() => no(new Error("slow")), 12000))]);
  try {
    try {
      const had = await soon(db.doc("sandbox/badges").get());
      if (had.exists) loadGame(had.data().json);
    } catch (e) { /* they start again, and the room still loads */ }
    let room = await soon(db.doc("sandbox/room").get());
    if (!room.exists && room.metadata?.fromCache) { await new Promise((r) => setTimeout(r, 3000)); room = await soon(db.doc("sandbox/room").get()); }
    const all = await soon(db.collection("setups").get());
    for (const d of all.docs) {
      try {
        const o = JSON.parse(d.data().json);
        if (typeof o.id === "string" && typeof o.name === "string" && Array.isArray(o.pieces)) sets.push({ id: o.id, name: o.name.slice(0, 40), pieces: o.pieces.slice(0, 80), dim: Math.round(num(o.dim, 0, 100, 60)), room: o.room && typeof o.room === "object" ? o.room : null });
      } catch (e) { /* skip one that can't be read */ }
    }
    sets.sort((a, b) => a.name.localeCompare(b.name));
    setups();
    // Only if nothing has been done here yet: never put an old room over new work.
    if (room.exists && step <= 0 && !state.pieces.length) {
      const o = JSON.parse(room.data().json);
      if (Array.isArray(o.pieces) && o.pieces.length) {
        await need(o.pieces);
        if (step <= 0 && !state.pieces.length) {
          load(o);
          for (const k in LOCKS) { state[k] = o[k] === true; $(LOCKS[k][0]).checked = state[k]; }
          past.length = 0; step = -1;
          mark();
          setView("angle");
          tell("Your room from last time is back.");
        }
      }
    }
    stored = true;
    $("keep-says").textContent = db.says || "Your room and your set-ups are kept for next time.";
  } catch (e) {
    $("keep-says").textContent = "Your saved room couldn't be reached just now, so this visit isn't being kept.";
  }
}

// ---------- set-ups ----------

// A set-up is the whole room: its size, the furniture, the cameras, lights and people, and how bright it is.
// One saved before set-ups kept the furniture has only the cameras, lights and people, and leaves the furniture alone.
async function useSetup(s) {
  if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.held = 0; }
  const all = !!s.room;
  if (all) {
    try { await need(s.pieces); } catch (e) { tell("Some of that set-up's furniture couldn't be loaded, so it wasn't switched."); return; }
    state.room = roomOf(s.room);
    $("room-w").value = state.room.w; $("room-d").value = state.room.d; $("room-h").value = state.room.h;
    state.pieces = [];
    state.runs.clear();
  } else state.pieces = state.pieces.filter((p) => !free(p));
  const ids = new Map(), added = [];
  for (const q of s.pieces) {
    if (!q || typeof q !== "object" || (!all && !free({ kind: q.kind }))) continue;
    const p = adopt(piece(q.kind, { ...q, id: 0, sat: 0 }));
    ids.set(q.id, p.id);
    if (free(p)) p.born = performance.now() + added.filter(([x]) => free(x)).length * 90;
    state.pieces.push(p);
    added.push([p, q]);
  }
  // What each one keeps pointing at, and where each person sat: its partner in the set-up, or furniture still in the room.
  for (const [p, q] of added) {
    if (canPoint(p)) p.at = ids.get(q.at) || (!all && byId(q.at) && !free(byId(q.at)) ? q.at : 0);
    if (p.kind === "person" && q.sat && ids.get(q.sat)) { p.sat = ids.get(q.sat); p.spot = q.spot || 0; p.pose = "sit"; }
  }
  for (const [p] of added) if (p.kind === "person" && !p.sat) settle(p, true);
  state.dim = s.dim; lights();
  state.sel = -1; state.live = 0;
  if (all) walls();
  sfx("plucked-strings-jingle", 0.7);
  mark(); draw();
  const gear = added.filter(([p]) => free(p)).length;
  tell(all ? `${s.name}: the whole room is back, ${added.length} piece${added.length === 1 ? "" : "s"}.` : `${s.name}: ${gear} piece${gear === 1 ? "" : "s"} set up. It was saved before set-ups kept the furniture, so the furniture stays as it is.`, 4000);
}
function setups() {
  $("sets").replaceChildren(...sets.map((s) => {
    const li = document.createElement("li"), use = document.createElement("button"), del = document.createElement("button");
    use.type = del.type = "button";
    use.textContent = s.name;
    use.title = `Switch to ${s.name}`;
    use.addEventListener("click", () => useSetup(s));
    del.textContent = "×";
    del.className = "x";
    del.setAttribute("aria-label", `Delete the set-up ${s.name}`);
    del.title = "Delete this set-up";
    del.addEventListener("click", async () => {
      sets.splice(sets.indexOf(s), 1);
      setups();
      if (db && stored) try { await db.doc(`setups/${s.id}`).delete(); } catch (e) { /* gone from this visit at least */ }
    });
    li.append(use, del);
    return li;
  }));
  $("sets-none").hidden = sets.length > 0;
}
// Keep the room as it stands under a name. One with that name already is replaced.
async function store(name) {
  const pieces = state.pieces.filter((p) => !(state.carry && p === chosen())).map(bare);
  let s = sets.find((s) => s.name.toLowerCase() === name.toLowerCase());
  if (!s) { s = { id: `s${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}` }; sets.push(s); }
  Object.assign(s, { name, pieces, dim: state.dim, room: { ...state.room } });
  sets.sort((a, b) => a.name.localeCompare(b.name));
  setups();
  if (db && stored) try { await db.doc(`setups/${s.id}`).set({ json: JSON.stringify({ id: s.id, name, pieces, dim: state.dim, room: s.room }), at: Date.now() }); } catch (e) { return false; }
  return true;
}
async function saveSetup() {
  const name = $("set-name").value.trim().slice(0, 40);
  if (!name) { $("set-name").focus(); tell("Give the set-up a name first, such as Podcast.", 2500); return; }
  if (!state.pieces.length) { tell("Put something in the room first."); return; }
  $("set-name").value = "";
  sfx("glass-ding", 0.7); award("saved");
  tell(`Saved the set-up ${name}, with the whole room.`, 2500);
  if (!await store(name)) tell("That set-up is saved for this visit, but couldn't be kept for next time.");
}
// Somebody to light and film: the first person in the room, or a new one in the middle of it.
function subject() {
  let p = state.pieces.find((p) => p.kind === "person");
  if (!p) {
    // The nearest spot to the middle of the room with no furniture on it.
    const { w, d } = state.room, taken = (x, y) => state.pieces.some((q) => !free(q) && q.z + q.h > 0.1 && over(q, x, y));
    let x = w / 2, y = d * 0.4;
    search: for (let far = 0; far < Math.max(w, d); far += 0.25) {
      for (let a = 0; a < 16; a++) {
        const tx = w / 2 + Math.sin(a * Math.PI / 8) * far, ty = d * 0.4 + Math.cos(a * Math.PI / 8) * far;
        if (tx > 0.4 && tx < w - 0.4 && ty > 0.4 && ty < d - 0.4 && !taken(tx, ty)) { x = tx; y = ty; break search; }
      }
    }
    p = adopt(piece("person", { name: "You", x, y }));
    p.born = performance.now();
    state.pieces.push(p);
    settle(p, true);
  }
  return p;
}
// A spot this far from a person, this many degrees round from the way they face, kept inside the room.
function around(p, far, degrees) {
  const t = rad(p.turn + degrees);
  return { x: num(p.x - Math.sin(t) * far, 0.4, state.room.w - 0.4, p.x), y: num(p.y + Math.cos(t) * far, 0.4, state.room.d - 0.4, p.y) };
}
function quick(says, items, dim) {
  if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.held = 0; }
  const who = subject(), now = performance.now();
  items.forEach(([kind, label, far, degrees, more], i) => {
    const p = adopt(piece(kind, { ...more, ...around(who, far, degrees), name: fresh(kind, label), at: who.id }));
    p.born = now + i * 140;
    state.pieces.push(p);
    sfx("clean-mouth-pop", 0.7, i * 0.14, 1 + i * 0.12);
  });
  if (dim !== undefined && state.dim > dim) { state.dim = dim; lights(); }
  state.sel = -1;
  mark(); draw();
  tell(says, 6000);
}
const QUICK = {
  three: () => quick("Three-point lighting: a key light, a softer fill and a light from behind. Each keeps pointing at the person.", [
    ["light", "Key light", 2.2, -40, { type: "softbox", h: 2.0, power: 85, colour: "#ffe2b0" }],
    ["light", "Fill light", 2.4, 50, { type: "softbox", h: 1.6, power: 35, colour: "#fff4e0" }],
    ["light", "Back light", 2.0, 155, { type: "cob", h: 2.3, power: 60, spread: 40, colour: "#cfe0ff" }],
  ], 50),
  two: () => quick("Two cameras: a wide one straight on and a close one from the side. Press 1 and 2 to cut between them.", [
    ["camera", "Wide camera", 3.2, 0, { lens: 35, h: 1.4 }],
    ["camera", "Close camera", 2.8, 28, { lens: 85, h: 1.5 }],
  ]),
};

// ---------- the list and the fields ----------

// The fields that move a camera or light: these are what its lock switches off.
const MOVERS = ["p-turn", "p-turn-n", "p-up", "p-up-n", "p-tilt", "p-tilt-n", "p-x", "p-y", "p-at", "p-mount", "p-along", "p-rail", "p-stand", "p-swing", "p-reach"];

function locked(key = "lock") {
  for (const k in LOCKS) state[k] = $(LOCKS[k][0]).checked;
  // Locked furniture can't be chosen. A locked camera or light can, for the settings that don't move it.
  if (chosen() && fixed(chosen()) && !GEAR[chosen().kind]) state.sel = -1;
  const [, what, be] = LOCKS[key], on = state[key], Name = what[0].toUpperCase() + what.slice(1);
  const still = [!state.lock && "furniture", !state.lockCams && "cameras", !state.lockLights && "lights", "people"].filter(Boolean);
  const rest = still.length > 1 ? `${still.slice(0, -1).join(", ")} and ${still.at(-1)}` : still[0];
  sfx(on ? "metal-latch" : "padlock-opens");
  tell(on ? `${Name} ${be} locked. ${rest[0].toUpperCase() + rest.slice(1)} still move.` : `${Name} can move again.`, 2500);
  keep();
  draw();
}

let stripKey = "", atKey = "";
// The row of cameras in the corner of the room: click one to see its shot, as on a vision mixer.
function strip() {
  const cams = cameras(), live = onAir(), box = $("cams"), key = JSON.stringify([cams.map((c) => [c.id, c.name]), live?.id, state.view]);
  if (key === stripKey) return;
  stripKey = key;
  box.hidden = !cams.length;
  const out = cams.slice(0, 9).map((c, i) => {
    const b = document.createElement("button"), n = document.createElement("b");
    b.type = "button";
    n.textContent = i + 1;
    b.append(n, ` ${c.name}`);
    b.setAttribute("aria-pressed", String(c === live));
    b.title = `Show ${c.name}'s shot (key ${i + 1})`;
    b.addEventListener("click", () => cut(i));
    return b;
  });
  const go = document.createElement("button");
  go.type = "button"; go.className = "go";
  go.textContent = state.view === "cam" ? "Back to the room" : "Look through";
  go.title = "Key C";
  go.addEventListener("click", through);
  box.replaceChildren(...out, go);
}

// One line of a kit list: how many, what, the day price, and its page on gorillagear.uk.
function hireLine(k, n) {
  const li = document.createElement("li"), a = document.createElement("a"), cost = document.createElement("span");
  a.href = `${HIRE_SITE}product/${HIRE[k][2]}/`; a.target = "_blank"; a.rel = "noopener";
  a.textContent = `${n > 1 ? `${n} × ` : ""}${HIRE[k][0]}`;
  cost.textContent = `${pounds(HIRE[k][1] * n)} a day`;
  li.append(a, cost);
  return li;
}
// Everything in the room that GORILLAGEAR hires out, counted.
function hireList() {
  const count = new Map();
  for (const p of state.pieces) { if (state.carry && p === chosen()) continue; for (const k of hireOf(p)) count.set(k, (count.get(k) || 0) + 1); }
  return [...count].sort((a, b) => Object.keys(HIRE).indexOf(a[0]) - Object.keys(HIRE).indexOf(b[0]));
}
function hireBar() {
  const all = hireList(), sum = all.reduce((t, [k, n]) => t + HIRE[k][1] * n, 0), says = all.length ? `Hire this set-up · ${pounds(sum)} a day` : "Hire this set-up";
  if ($("hire-open").textContent !== says) $("hire-open").textContent = says;
  if ($("hire").open) hireShow();
}
function hireShow() {
  const all = hireList(), sum = all.reduce((t, [k, n]) => t + HIRE[k][1] * n, 0), plain = state.pieces.filter((p) => GEAR[p.kind] && !p.hire).length;
  $("hire-list").replaceChildren(...all.map(([k, n]) => hireLine(k, n)));
  $("hire-total").textContent = all.length ? `${pounds(sum)} a day for all of it.` : "";
  $("hire-none").hidden = all.length > 0;
  $("hire-swap").hidden = !plain;
  $("hire-swap").textContent = plain === 1 ? "Use GORILLAGEAR's kit for the 1 camera or light that isn't" : `Use GORILLAGEAR's kit for the ${plain} cameras and lights that aren't`;
  $("hire-text").value = all.length ? `Kit list from the room builder\n${all.map(([k, n]) => `${n} × ${HIRE[k][0]}, ${pounds(HIRE[k][1] * n)} a day`).join("\n")}\nTotal ${pounds(sum)} a day` : "";
  $("hire-copy").hidden = !all.length;
}
// The nearest real thing to each camera and light that isn't one yet.
function hireSwap() {
  for (const p of state.pieces) {
    if (!GEAR[p.kind] || p.hire || fixed(p)) continue;
    p.hire = p.kind === "camera" ? "a7iv" : p.type === "tube" ? "mtpro" : "rc100c";
    if (/^(camera|light) \d+$/i.test(p.name)) p.name = fresh(p.kind, HIRE[p.hire][0]);
  }
  sfx("glockenspiel-chime", 0.7);
  mark(); draw();
}
function hired(p, v, list) {
  const was = p.hire ? HIRE[p.hire][0] : "";
  p.hire = list.includes(v) ? v : "";
  if (p.hire === "mtpro") { p.type = "tube"; p.spread = Math.min(LIGHTS.tube[1], 120); }
  else if (p.kind === "light" && p.hire && p.type === "tube") { p.type = "softbox"; p.spread = Math.min(LIGHTS.softbox[1], 120); }
  // A name nobody chose follows the kit: "Camera 2" becomes "Sony A7 IV", and back.
  const auto = new RegExp(`^(${p.kind}|${was.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") || "-"})( \\d+)?$`, "i");
  if (auto.test(p.name)) { p.name = ""; p.name = fresh(p.kind, p.hire ? HIRE[p.hire][0] : ""); }
}

function list() {
  const several = state.carry ? [] : picked();
  $("pieces").replaceChildren(...state.pieces.map((p, i) => {
    const li = document.createElement("li"), b = document.createElement("button");
    const name = document.createElement("span"), what = document.createElement("small");
    b.type = "button";
    name.textContent = p.name;
    // What it is, at the end of its line, when the name doesn't already say.
    const kind = fixed(p) ? "Locked" : hireOf(p).length ? "To hire" : p.kind === "camera" ? "Camera" : p.kind === "light" ? "Light" : p.kind === "person" ? "Person" : "";
    what.textContent = kind && !p.name.toLowerCase().includes(kind.toLowerCase()) ? kind : "";
    b.append(name, what);
    b.className = fixed(p) ? "stuck" : "";
    b.setAttribute("aria-pressed", String(i === state.sel || several.includes(p)));
    b.addEventListener("click", (e) => {
      if (state.carry) return;
      if ((e.shiftKey || e.ctrlKey || e.metaKey) && !fixed(p)) { toggle(p); draw(); return; }
      state.more.clear();
      state.sel = i === state.sel ? -1 : i;
      if (p.kind === "camera" && state.sel === i) state.live = p.id;
      draw();
      if (state.sel === i) $("aside").scrollTop = 0;   // its settings are at the top
    });
    li.append(b);
    return li;
  }));
  $("count").textContent = state.pieces.length || "";
  $("empty").hidden = state.pieces.length > 0;
  hireBar();
  const p = chosen(), form = $("one");
  if (form.hidden !== !p) { form.hidden = !p; if (p) $("aside").scrollTop = 0; }
  if (!p) return;
  const real = hireOf(p);
  if ($("f-hire").hidden !== !real.length) $("f-hire").hidden = !real.length;
  if (real.length && $("f-hire").dataset.key !== real.join()) {
    $("f-hire").dataset.key = real.join();
    $("hire-items").replaceChildren(...real.map((k) => hireLine(k, 1)));
    $("hire-sum").textContent = real.length > 1 ? `${pounds(hireSum(real))} a day for the lot.` : "";
  }
  const set = (id, v) => { const el = $(id); if (document.activeElement !== el) { if (el.type === "checkbox") el.checked = v; else el.value = v; } };
  const show = (id, on) => { if ($(id).hidden !== !on) $(id).hidden = !on; };
  // The boom's two sliders serve a light and a camera: they sit under whichever "Stands on" is showing.
  const boomFields = (p, on, under) => {
    const box = $("f-boom"), label = under.closest("label");
    if (label.nextElementSibling !== box) label.after(box);
    show("f-boom", on);
    if (!on) return;
    set("p-swing", p.swing); $("p-swing-says").textContent = `${p.swing}°`;
    set("p-reach", p.reach); $("p-reach-says").textContent = `${p.reach.toFixed(2)} m`;
  };
  const gear = !!GEAR[p.kind], cam = p.kind === "camera", light = p.kind === "light", who = p.kind === "person";
  $("one-title").textContent = cam ? MOUNTS[p.mount] : light ? LIGHTS[p.type][0] : who ? "Person" : p.file ? "From your model" : KINDS[p.kind][0];
  // Locked furniture can't be changed at all. A locked camera or light only stays where it is.
  const stays = fixed(p);
  $("p-move").disabled = stays && !gear;
  for (const id of MOVERS) $(id).disabled = stays && gear;
  for (const b of document.querySelectorAll("[data-dial]")) b.disabled = stays && gear;
  show("p-locked", stays);
  if (stays) $("p-locked").textContent = gear ? `The ${lockOf(p)[1]} are locked, so this one stays where it is. Its other settings still work.` : "The furniture is locked. Unlock it above the room to change this.";
  set("p-name", p.name);
  show("f-kind", !free(p) && !p.file); set("p-kind", p.kind);
  show("f-size", !gear); set("p-w", p.w); set("p-d", p.d); set("p-h", p.h);
  set("p-z", p.z);
  $("p-turn").step = $("p-turn-n").step = free(p) ? 1 : 15; $("p-turn").max = free(p) ? 359 : 345;
  set("p-turn", Math.round(p.turn)); set("p-turn-n", Math.round(p.turn));
  $("p-x").max = state.room.w; $("p-y").max = state.room.d;
  $("p-x").step = $("p-y").step = free(p) ? 0.01 : square() || 0.05;
  set("p-x", p.x.toFixed(2)); set("p-y", p.y.toFixed(2));
  show("f-gear", gear); show("f-up", gear); show("f-tilt", gear);
  if (gear) {
    $("p-up").max = $("p-up-n").max = Math.max(0.5, round(state.room.h - p.z - 0.1));
    set("p-up", p.h); set("p-up-n", p.h.toFixed(2));
    $("p-tilt").min = $("p-tilt-n").min = -90;
    set("p-tilt", Math.round(p.tilt)); set("p-tilt-n", Math.round(p.tilt));
    $("p-tilt-says").textContent = p.tilt > 0.5 ? "° up" : p.tilt < -0.5 ? "° down" : "° level";
    const others = state.pieces.filter((q) => q !== p), key = JSON.stringify([p.id, others.map((q) => [q.id, q.name])]);
    if (key !== atKey && document.activeElement !== $("p-at")) {
      atKey = key;
      const people = others.filter((q) => q.kind === "person"), rest = others.filter((q) => q.kind !== "person");
      $("p-at").replaceChildren(new Option("Nothing. I'll aim it myself", 0), ...people.map((q) => new Option(q.name, q.id)), ...rest.map((q) => new Option(q.name, q.id)));
    }
    set("p-at", p.at || 0);
    show("f-frame", cam && !!byId(p.at));
    if (cam) framed($("p-grid"), p);
  }
  show("f-cam", cam);
  if (cam) { set("p-hire-cam", p.hire); set("p-prompter", p.prompter); }
  if (p.kind === "light") set("p-hire-light", p.hire);
  if (cam) {
    set("p-lens", p.lens); $("p-lens-says").textContent = `${p.lens} mm`;
    for (const b of document.querySelectorAll("#lenses button")) b.setAttribute("aria-pressed", String(Number(b.dataset.mm) === p.lens));
    $("p-look").textContent = state.view === "cam" ? "Back to the room" : "Look through it";
    set("p-mount", p.mount);
    boomFields(p, p.mount === "boom", $("p-mount"));
    show("f-slider", p.mount === "slider");
    if (p.mount === "slider") {
      set("p-slide", p.slide); $("p-slide-says").textContent = along(p);
      set("p-along", p.along); set("p-rail", p.rail.toFixed(2));
      $("p-run").textContent = state.runs.has(p.id) ? "Stop the slider" : "Run the slider";
      $("p-run").setAttribute("aria-pressed", String(state.runs.has(p.id)));
    }
  }
  show("f-light", light);
  if (light) {
    set("p-type", p.type); set("p-on", p.on); set("p-stand", p.stand);
    boomFields(p, p.stand === "boom", $("p-stand"));
    set("p-power", p.power); $("p-power-says").textContent = `${p.power}%`;
    show("f-spread", !ROUND[p.type]);
    set("p-spread", p.spread); $("p-spread-says").textContent = `${p.spread}°`;
    for (const b of document.querySelectorAll("#swatches button")) b.setAttribute("aria-pressed", String(b.dataset.colour === p.colour));
  }
  show("f-who", who);
  if (who) {
    for (const b of document.querySelectorAll("#poses button")) b.setAttribute("aria-pressed", String(b.dataset.pose === p.pose));
    show("f-seat", sitting(p)); set("p-seat", p.seat);
  }
  const shelves = p.kind === "shelving", led = p.kind === "led strip";
  show("f-built", shelves);
  if (shelves) { set("p-shelves", p.shelves); set("p-cols", p.cols); set("p-back", p.back); set("p-led", p.led); }
  show("f-led", led || (shelves && p.led !== "none"));
  if (led || shelves) {
    show("f-led-on", led); show("f-glow", shelves); show("f-side", led && !!byId(p.fixed));
    if (led) { set("p-led-on", p.on); set("p-side", p.side); }
    set("p-led-power", p.power); $("p-led-power-says").textContent = `${p.power}%`;
    for (const b of document.querySelectorAll("#glows button")) b.setAttribute("aria-pressed", String(b.dataset.colour === p.glow));
    const host = led && byId(p.fixed);
    $("led-hint").textContent = shelves ? "The LED strips are part of these shelves and go where they go."
      : host ? `Fixed to the ${host.name.toLowerCase()}, and as long as it is wide. "Stands this far off the floor" below moves it up or down, to another shelf. Drag it off to free it.`
      : "Drop it on shelves, a desk, a TV or a cabinet and it fixes along the edge. Near a wall it lies flat on the wall. Its width is its length.";
  }
  show("f-colour", tinted(p)); set("p-colour", p.colour);
  let boxed = false;
  for (const b of document.querySelectorAll("#boxes button")) { const on = b.dataset.colour === p.colour; boxed = boxed || on; b.setAttribute("aria-pressed", String(on)); }
  const other = document.querySelector("#f-colour .other");
  other.classList.toggle("on", !boxed);
  other.style.background = boxed ? "" : p.colour;
}

function fields() {
  for (const [kind, k] of Object.entries(KINDS)) if (!free({ kind })) $("p-kind").append(new Option(k[0], kind));
  for (const [type, t] of Object.entries(LIGHTS)) $("p-type").append(new Option(t[0], type));
  const change = (id, fn) => $(id).addEventListener("input", () => { const p = chosen(); if (p) { fn(p, $(id).type === "checkbox" ? $(id).checked : $(id).value); draw(); } });
  change("p-name", (p, v) => { p.name = v.slice(0, 40).trim() || p.name; });
  change("p-kind", (p, v) => {
    const was = KINDS[p.kind], k = KINDS[v];
    if (!k || free({ kind: v })) return;
    if (p.name === was[0]) p.name = k[0];
    Object.assign(p, { kind: v, w: k[2], d: k[3], h: k[4], z: k[5], colour: k[6] });
    delete p.file;
    if (v === "shelving") built(p, p); else if (v === "led strip") stripped(p, p);
  });
  $("p-hire-cam").replaceChildren(new Option("Any camera", ""), ...HIRE_CAMS.map((k) => new Option(`${HIRE[k][0]}, to hire`, k)));
  $("p-hire-light").replaceChildren(new Option("Any light", ""), ...HIRE_LIGHTS.map((k) => new Option(`${HIRE[k][0]}, to hire`, k)));
  change("p-hire-cam", (p, v) => { hired(p, v, HIRE_CAMS); mark(); });
  change("p-hire-light", (p, v) => { hired(p, v, HIRE_LIGHTS); mark(); });
  change("p-prompter", (p, v) => { p.prompter = v; mark(); });
  $("hire-open").addEventListener("click", () => { hireShow(); $("hire").showModal(); });
  $("hire-close").addEventListener("click", () => $("hire").close());
  $("hire").addEventListener("click", (e) => { if (e.target === $("hire")) $("hire").close(); });
  $("hire-swap").addEventListener("click", hireSwap);
  $("hire-copy").addEventListener("click", async () => {
    const t = $("hire-text");
    try { await navigator.clipboard.writeText(t.value); $("hire-copy").textContent = "Copied"; }
    catch (e) { t.hidden = false; t.focus(); t.select(); $("hire-copy").textContent = "Press Ctrl+C to copy it"; }
    setTimeout(() => { $("hire-copy").textContent = "Copy the list"; }, 3000);
  });
  change("p-shelves", (p, v) => { p.shelves = Math.round(num(v, 1, 10, p.shelves)); });
  change("p-cols", (p, v) => { p.cols = Math.round(num(v, 1, 6, p.cols)); });
  change("p-back", (p, v) => { p.back = v; mark(); });
  $("p-led").replaceChildren(...Object.entries(LEDS).map(([k, name]) => new Option(name, k)));
  change("p-led", (p, v) => { if (LEDS[v]) { p.led = v; sfx("light-switch-click"); mark(); } });
  change("p-led-on", (p, v) => { p.on = v; sfx("light-switch-click"); mark(); });
  change("p-led-power", (p, v) => { p.power = Math.round(num(v, 5, 100, p.power)); });
  change("p-side", (p, v) => { p.side = v === "back" ? "back" : "front"; mark(); });
  $("glows").replaceChildren(...GLOWS.map(([colour, name]) => {
    const b = document.createElement("button");
    b.type = "button"; b.dataset.colour = colour; b.title = name; b.setAttribute("aria-label", name); b.style.background = colour;
    return b;
  }));
  change("p-w", (p, v) => { p.w = num(v, 0.02, 20, p.w); });
  change("p-d", (p, v) => { p.d = num(v, 0.02, 20, p.d); });
  change("p-h", (p, v) => { p.h = num(v, 0.01, 6, p.h); });
  change("p-z", (p, v) => { p.z = num(v, 0, 6, p.z); });
  // Each of turn, height and tilt has a slider for the rough setting and a number for the exact one.
  const turned = (p, v) => { p.turn = ((Math.round(num(v, -3600, 3600, p.turn)) % 360) + 360) % 360; if (canPoint(p)) p.at = 0; };
  const raised = (p, v) => { p.h = round(num(v, 0.15, Math.max(0.5, state.room.h - p.z - 0.1), p.h)); };
  const tilted = (p, v) => { p.tilt = Math.round(num(v, -90, 60, p.tilt)); p.at = 0; };
  for (const [id, fn] of [["p-turn", turned], ["p-up", raised], ["p-tilt", tilted]]) { change(id, fn); change(`${id}-n`, (p, v) => { fn(p, v); if (GEAR[p.kind]) award("exact"); }); }
  // The small steps: one degree or one centimetre, five with Shift. Furniture turns in the steps its squares allow.
  for (const b of document.querySelectorAll("[data-dial]")) b.addEventListener("click", (e) => {
    const p = chosen(), by = Number(b.dataset.by) * (e.shiftKey ? 5 : 1);
    if (!p || fixed(p)) return;
    if (b.dataset.dial === "p-turn") turned(p, p.turn + by * (free(p) ? 1 : 15));
    else if (b.dataset.dial === "p-up") raised(p, p.h + by * 0.01);
    else tilted(p, p.tilt + by);
    sfx("soft-keyboard-click", 0.3);
    mark(); draw();
  });
  // Typed in, a place is taken as it is: no squares to snap to.
  const placed = (p) => { if (p.kind === "person") { p.sat = 0; settle(p, true); } };
  change("p-x", (p, v) => { p.x = round(num(v, 0, state.room.w, p.x)); placed(p); if (GEAR[p.kind]) award("exact"); });
  change("p-y", (p, v) => { p.y = round(num(v, 0, state.room.d, p.y)); placed(p); if (GEAR[p.kind]) award("exact"); });
  change("p-at", (p, v) => { p.at = Number(v) || 0; });
  change("p-lens", (p, v) => { p.lens = Math.round(num(v, 12, 200, p.lens)); });
  change("p-mount", (p, v) => {
    if (!MOUNTS[v] || p.kind !== "camera") return;
    p.mount = v;
    state.runs.delete(p.id);
    // A new slider starts square to where its camera points, with the camera in the middle.
    if (v === "slider") { p.along = Math.round(p.turn) % 360; p.slide = 50; }
    // On a boom the camera stays where it is and the stand goes behind it, out of its shot.
    if (v === "boom") { p.swing = Math.round(p.turn) % 360; if (p.h < 1) p.h = 1.8; }
    // Hung from the ceiling it goes up near it, and looks down unless it is pointed at something.
    if (v === "ceiling") { p.h = round(Math.max(p.h, state.room.h - p.z - 0.5)); if (!p.at) p.tilt = Math.min(p.tilt, -30); }
  });
  change("p-slide", (p, v) => { state.runs.delete(p.id); p.slide = Math.round(num(v, 0, 100, p.slide)); });
  change("p-along", (p, v) => { p.along = ((Math.round(num(v, -3600, 3600, p.along)) % 360) + 360) % 360; });
  change("p-rail", (p, v) => { p.rail = round(num(v, 0.3, 2, p.rail)); });
  $("p-run").addEventListener("click", () => { const p = chosen(); if (p && p.kind === "camera" && p.mount === "slider") runSlider(p); });
  change("p-type", (p, v) => {
    if (!LIGHTS[v]) return;
    p.type = v;
    p.spread = Math.min(LIGHTS[v][1], 120);
    if (v === "tube" && p.stand === "floor") p.h = Math.min(p.h, 0.17); else if (p.h < 0.5) p.h = 1.8;
  });
  change("p-on", (p, v) => { p.on = v; sfx("light-switch-click"); });
  change("p-stand", (p, v) => {
    if (!STANDS.includes(v)) return;
    p.stand = v; p.hang = v === "ceiling";
    if (p.hang) { p.h = round(Math.max(p.h, state.room.h - p.z - 0.6)); if (!p.at) p.tilt = Math.min(p.tilt, -45); }
    // On a boom the lamp stays where it is, and the stand goes behind it, out of its light.
    if (v === "boom") { p.swing = Math.round(p.turn) % 360; if (p.h < 1) p.h = 1.8; }
  });
  // Swinging the arm or sliding it out moves the lamp. The stand stays where it stands.
  const boomed = (p, swing, reach) => {
    const was = rad(p.swing), fx = p.x - Math.cos(was) * p.reach, fy = p.y - Math.sin(was) * p.reach, a = rad(swing);
    p.swing = swing; p.reach = reach;
    p.x = round(num(fx + Math.cos(a) * reach, 0, state.room.w, p.x)); p.y = round(num(fy + Math.sin(a) * reach, 0, state.room.d, p.y));
  };
  change("p-swing", (p, v) => { boomed(p, Math.round(num(v, 0, 359, p.swing)), p.reach); });
  change("p-reach", (p, v) => { boomed(p, p.swing, round(num(v, 0.3, 2.5, p.reach))); });
  change("p-power", (p, v) => { p.power = Math.round(num(v, 5, 100, p.power)); });
  change("p-spread", (p, v) => { p.spread = Math.round(num(v, 10, 120, p.spread)); });
  change("p-colour", (p, v) => { if (/^#[0-9a-f]{6}$/i.test(v)) p.colour = v.toLowerCase(); });
  change("p-seat", (p, v) => { p.seat = round(num(v, 0.1, 1.5, p.seat)); p.sat = 0; p.perch = true; });
  // One step for Undo when a field is let go of, not one for every pixel a slider moves.
  $("one").addEventListener("change", mark);
  $("one").addEventListener("submit", (e) => e.preventDefault());
  const press = (sel, fn) => { for (const b of document.querySelectorAll(sel)) b.addEventListener("click", () => { const p = chosen(); if (p) { fn(p, b); mark(); draw(); } }); };
  press("#lenses button", (p, b) => { p.lens = Number(b.dataset.mm); sfx("soft-tap", 0.7); });
  press("#swatches button", (p, b) => { p.colour = b.dataset.colour; sfx("soft-tap", 0.7); });
  $("boxes").replaceChildren(...COLOURS.map(([colour, name]) => {
    const b = document.createElement("button");
    b.type = "button"; b.dataset.colour = colour; b.title = name; b.setAttribute("aria-label", name); b.style.background = colour;
    return b;
  }));
  press("#boxes button", (p, b) => { p.colour = b.dataset.colour; sfx("soft-tap", 0.7); });
  press("#glows button", (p, b) => { p.glow = b.dataset.colour; sfx("soft-tap", 0.7); });
  for (const b of document.querySelectorAll("#poses button")) b.addEventListener("click", () => { const p = chosen(); if (p && p.kind === "person" && p.pose !== b.dataset.pose) sitOrStand(p); });
  for (const b of document.querySelectorAll("#swatches button")) b.style.background = b.dataset.colour;
  $("p-look").addEventListener("click", through);
  $("p-copy").addEventListener("click", copy);
  $("p-remove").addEventListener("click", remove);
  $("clear").addEventListener("click", () => {
    if (!state.pieces.length) return;
    state.pieces = []; state.sel = -1; state.carry = false; state.held = 0;
    $("unsure").replaceChildren();
    mark(); draw();
    tell("The room is empty. Undo brings it all back.");
  });
  for (const [id, key, lo, hi] of [["room-w", "w", 1.5, 20], ["room-d", "d", 1.5, 20], ["room-h", "h", 1.8, 6]]) {
    $(id).addEventListener("change", () => {
      state.room[key] = num($(id).value, lo, hi, state.room[key]);
      if (key !== "h") delete state.room.outline;
      $(id).value = state.room[key];
      for (const p of state.pieces) { p.x = Math.min(p.x, state.room.w); p.y = Math.min(p.y, state.room.d); if (onWall(p)) toWall(p); }
      mark(); draw();
    });
  }
  for (const b of document.querySelectorAll("[data-view]")) b.addEventListener("click", () => setView(b.dataset.view));
  $("turn").addEventListener("click", () => { setView("turn"); sfx("quick-air-whoosh", 0.4); });
  cubeStarts();
  $("add-door").addEventListener("click", () => take("door", "Door"));
  $("add-window").addEventListener("click", () => take("window", "Window"));
  $("undo").addEventListener("click", () => travel(-1));
  $("redo").addEventListener("click", () => travel(1));
  for (const k in LOCKS) $(LOCKS[k][0]).addEventListener("change", () => locked(k));
  $("dim").addEventListener("input", () => { state.dim = Math.round(num($("dim").value, 0, 100, 60)); lights(); });
  $("dim").addEventListener("change", () => { mark(); check(); });
  $("pixels").addEventListener("change", () => three && size());
  for (const id of ["aims", "person", "shadows", "grid"]) $(id).addEventListener("change", draw);
  $("shadows").addEventListener("change", lights);
  $("thirds").addEventListener("change", () => $("view").classList.toggle("thirds", $("thirds").checked));
  $("view").classList.toggle("thirds", $("thirds").checked);
  $("tall").addEventListener("change", () => $("view").classList.toggle("tall", $("tall").checked));
  // A menu's choice shouldn't swallow the keys afterwards.
  for (const s of document.querySelectorAll("select")) s.addEventListener("change", () => s.blur());
  addEventListener("pointerdown", (e) => { for (const m of document.querySelectorAll("details.menu[open]")) if (!m.contains(e.target)) m.open = false; });
  // The buttons that sit on the chosen piece.
  for (const [id, way] of [["t-left", -1], ["t-right", 1]]) {
    $(id).addEventListener("click", (e) => { const p = chosen(); if (p && !fixed(p)) turnBy(p, way * (GEAR[p.kind] ? (e.shiftKey ? 1 : 5) : free(p) || e.shiftKey ? 15 : 90)); });
  }
  $("t-at").addEventListener("click", () => { const p = chosen(); if (p && canPoint(p)) pointAt(p); });
  $("t-group").addEventListener("click", group);
  $("t-more").addEventListener("click", () => {
    state.adding = !state.adding;
    if (state.adding) tell("Click the other pieces that should move with it. Then drag any of them, and they all go.", 6000);
    draw();
  });
  $("t-frame").addEventListener("click", () => { const p = chosen(); if (p) { stopAiming(); state.framing = state.framing === p.id ? 0 : p.id; draw(); } });
  framer($("framing")); framer($("p-grid"));
  $("who").addEventListener("click", (e) => {
    const b = e.target.closest("button"), p = byId(state.aiming);
    if (b && p) pointed(p, byId(Number(b.dataset.id)) || null);
  });
  $("t-sit").addEventListener("click", () => { const p = chosen(); if (p && p.kind === "person") sitOrStand(p); });
  $("t-part").addEventListener("click", () => {
    state.turns = state.turns === "head" ? "rig" : "head";
    sfx("soft-keyboard-click", 0.5);
    tell(state.turns === "head" ? "The arrows and R now turn the camera alone. The slider stays." : "The arrows and R now turn the slider, with the camera on it.", 3500);
  });
  $("t-run").addEventListener("click", () => { const p = chosen(); if (p && p.kind === "camera" && p.mount === "slider") runSlider(p); });
  $("t-name").addEventListener("dblclick", rename);
  $("t-edit").addEventListener("click", rename);
  $("t-type").addEventListener("keydown", (e) => {
    if (e.key === "Enter") { named(true); e.preventDefault(); }
    else if (e.key === "Escape") { named(false); e.preventDefault(); }
    e.stopPropagation();
  });
  $("t-type").addEventListener("blur", () => named(true));
  $("finder").addEventListener("click", through);
  $("set-save").addEventListener("click", saveSetup);
  $("set-name").addEventListener("keydown", (e) => { if (e.key === "Enter") { saveSetup(); e.preventDefault(); } });
  $("quick-three").addEventListener("click", QUICK.three);
  $("quick-two").addEventListener("click", QUICK.two);
  if (!SHOOT) { addEventListener("keydown", fullKey, true); addEventListener("keydown", keys); }
  $("example").addEventListener("click", example);
  $("studio").addEventListener("click", studio);
  $("studio").hidden = !("studio" in HAS);
  if (HAS.back) { $("back").href = HAS.back; $("back").hidden = false; }
}

// Fills the room from a list of pieces, as Claude or a recipe gives them. "aim": "person" points a camera or light at whoever is nearest.
function fill(room, pieces, exact = false) {
  state.room = roomOf(room);
  $("room-w").value = state.room.w; $("room-d").value = state.room.d; $("room-h").value = state.room.h;
  state.pieces = [];
  const now = performance.now(), given = pieces.slice(0, 60).filter((q) => q && typeof q === "object");
  // They arrive one after another, each with its own little sound.
  given.forEach((q, i) => {
    const p = adopt(piece(String(q.kind || "").toLowerCase(), { ...q, id: 0, at: 0, sat: 0 }));
    if (!exact) snap(p);
    p.born = now + 300 + i * 110;
    if (i < 40) sfx("clean-mouth-pop", 0.6, 0.3 + i * 0.11, 0.9 + (i % 8) * 0.06);
    state.pieces.push(p);
  });
  given.forEach((q, i) => { const p = state.pieces[i]; if (q.aim === "person" && GEAR[p.kind]) p.at = nearest(p)?.id || 0; });
  for (const p of state.pieces) settle(p, true);
  state.sel = -1; state.carry = false; state.held = 0; state.live = 0;
  setView("angle");
  mark();
}

function example() {
  $("unsure").replaceChildren();
  state.dim = 35; for (const k in LOCKS) { state[k] = false; $(LOCKS[k][0]).checked = false; }
  lights();
  fill({ w: 4.2, d: 3.6, h: 2.4 }, [
    { kind: "rug", x: 2.1, y: 2.0, w: 2.4, d: 1.6 },
    { kind: "desk", x: 2.1, y: 0.75, w: 1.6, d: 0.75, turn: 0 },
    { kind: "monitor", x: 2.1, y: 0.6 },
    { kind: "keyboard", x: 2.1, y: 0.9 },
    { kind: "table lamp", name: "Desk lamp", x: 1.5, y: 0.6 },
    { kind: "shelves", name: "Shelves, left", x: 0.5, y: 0.2 },
    { kind: "plant", x: 3.85, y: 0.35 },
    { kind: "sofa", x: 3.75, y: 2.3, turn: 90 },
    { kind: "floor lamp", x: 3.85, y: 3.3 },
    { kind: "window", x: 0.03, y: 1.8, turn: 270 },
    { kind: "door", x: 3.2, y: 3.57 },
    { kind: "person", name: "You", x: 2.1, y: 1.75, turn: 0 },
    { kind: "camera", name: "Camera 1", x: 2.1, y: 3.3, lens: 24, aim: "person" },
    { kind: "camera", name: "Camera 2", x: 0.6, y: 3.1, lens: 50, h: 1.5, aim: "person" },
    { kind: "light", name: "Key light", type: "softbox", x: 3.1, y: 3.2, h: 1.9, power: 80, aim: "person" },
    { kind: "light", name: "Shelf glow", type: "tube", x: 1.3, y: 0.3, z: 0, h: 0.17, power: 90, colour: "#a05bff" },
  ]);
  say("An example room. Nothing was sent to Claude.");
  tell("An example room. Click the picture in the corner to look through Camera 1, and press 2 to cut to the other one.", 8000);
}

// A room from the person's own 3D model. A script split the model into pieces beforehand; this only loads them.
async function studio() {
  const b = $("studio");
  b.disabled = true;
  $("unsure").replaceChildren();
  const name = HAS.studio || "Your studio";
  say(`Loading ${name}.`);
  try {
    const got = await (await fetch(asset("studio/studio.json"))).json();
    await need(got.pieces);
    state.angle = Math.PI * 5 / 4;  // the corner this room shows best from
    // The furniture is where the model has it, so it starts locked.
    state.lock = true; $("lock").checked = true;
    fill(got.room, got.pieces, true);
    say(`${name}, from its own 3D model: ${state.pieces.length} pieces, each where the model has it.`);
    tell(`${name}. The furniture is locked where the model has it. Now add cameras, lights and people from the shelf.`, 8000);
  } catch (e) {
    say(`${name} couldn't be loaded. Try again.`, true);
  } finally {
    b.disabled = false;
  }
}

// ---------- asking Claude ----------

const BEFORE = "Before Claude built";
// What Claude is asked when it rearranges: the room as it is, what may move, and what the person said.
// What was said to Claude here and what it said back, so that a reply carries on from the last one.
const talk = [];
function heard(you, claude, did) {
  talk.push({ you: String(you).slice(0, 600), claude: String(claude).slice(0, 400), did });
  while (talk.length > 8) talk.shift();
  spoken();
}
function spoken() {
  const box = $("talk");
  box.replaceChildren(...talk.flatMap((t) => [["you", "You", t.you], ["claude", "Claude", t.claude]].map(([cls, who, text]) => {
    const li = document.createElement("li"), b = document.createElement("b");
    li.className = cls; b.textContent = `${who}: `;
    li.append(b, text);
    return li;
  })));
  box.hidden = !talk.length; $("talk-new").hidden = !talk.length;
  $("move-label").textContent = talk.length ? "Reply to Claude, or ask for something else" : "Or tell Claude what to move, add or take away";
  $("move-words").placeholder = talk.length ? "Not that far. Leave a gap behind the desk." : "Put the desk under the window, add a plant beside it, and take away the stool.";
  box.scrollTop = box.scrollHeight;
}
function rearrange(words) {
  const r = state.room, name = (id) => byId(id)?.name || "";
  const all = state.pieces.map((p) => {
    const o = { id: p.id, kind: p.kind, name: p.name, x: p.x, y: p.y, turn: Math.round(p.turn), fixed: fixed(p) || undefined };
    if (!free(p)) Object.assign(o, { w: p.w, d: p.d, h: p.h, z: p.z });
    if (GEAR[p.kind]) Object.assign(o, { height: p.h, pointsAt: p.at || 0 });
    if (p.kind === "person" && p.at) o.pointsAt = p.at;
    if (p.kind === "camera") Object.assign(o, { lens: p.lens, stands: p.mount === "boom" ? "boom arm" : p.mount });
    if (p.kind === "light") Object.assign(o, { type: p.type, on: p.on, stands: p.stand === "boom" ? "boom arm" : p.stand });
    if (p.kind === "person") o.sitsOn = p.sat ? name(p.sat) : undefined;
    return o;
  });
  const kinds = Object.entries(KINDS).filter(([k]) => !free({ kind: k }))
    .map(([k, v]) => `- "${k}": usually ${v[2]} wide, ${v[3]} deep, ${v[4]} high${v[5] ? `, ${v[5]} off the floor` : ""}`).join("\n");
  return `You are rearranging a simple 3D model of a room that someone films videos in. They tell you what to move, add or take away; you reply with where each moved piece goes, the new pieces and the ids to take away. Change only what they ask for, and whatever has to move with it or out of its way.

Reply with only JSON, in this shape:
{"moves":[{"id":3,"x":2.0,"y":0.4,"turn":0}],"add":[{"kind":"desk","name":"Desk","x":2.0,"y":0.4,"w":1.6,"d":0.7,"h":0.75,"z":0,"turn":0,"colour":"#8a6f52"}],"remove":[7],"said":"One short sentence saying what you moved, added and took away, in plain words.","unsure":["One short sentence for each thing you had to guess."]}

"moves", "add" and "remove" may each be left out or empty.
- In a move, "id" is the piece's id from the list. Give "x" and "y" and "turn" for where it ends up. For a camera or light you may also give "height" (metres off the floor) and "pointsAt" (the id of the person or piece it should keep pointing at, or 0 to leave its turn as you gave it). Leave out pieces that stay where they are. Never invent an id.
- "add" is for new pieces they ask for, such as another chair, a plant, a second camera or a light. Add only what they ask for. Furniture: "kind" is one of the kinds below, with a short plain name, its size (w, d, h), z (how far its bottom is off the floor: 0, or the height of the desk or shelf it stands on), its turn and its main colour. Use "block" for anything else, with a name and a colour. Shelves made to measure are "shelving": give w, d, h, "shelves" (1 to 10), "cols" (sections side by side, 1 to 6), "back" (true or false) and "led" ("none", "shelves" for a strip under each shelf, or "back" to light the wall behind), with "glow" (the LED colour) and "power" (5 to 100). An "led strip" is as long as its w; give its colour, "power", and z for how high it is. Put its x and y on a piece of furniture and it fixes along that piece's edge.
  A camera: {"kind":"camera","name":"Camera 3","x":1.0,"y":3.0,"turn":180,"height":1.5,"lens":35,"stands":"tripod","pointsAt":4}. "stands" is tripod, gimbal, slider, boom or ceiling.
  A light: {"kind":"light","name":"Fill light","x":1.0,"y":2.0,"turn":200,"height":1.9,"type":"softbox","stands":"floor","pointsAt":4}. "type" is softbox, cob (a bare spotlight), lantern, panel or tube. "stands" is floor, boom or ceiling.
  A person: {"kind":"person","name":"Guest","x":2.0,"y":1.0,"turn":0}. Put them at a seat's x and y to sit them on it.
  "pointsAt" is the id of a piece already in the list, or "person" for the nearest person. A person may have "pointsAt" too, in a move or when added: the id of the camera, person or piece they keep looking at, or 0 for nothing.
- "remove" lists the ids of pieces they ask you to take away. Take away only what they ask for.

Kinds of furniture:
${kinds}

Measurements are metres.
- The room is a box, w ${r.w} wide, d ${r.d} deep, h ${r.h} high. x runs from the left wall (0) to the right wall (w). y runs from the back wall (0) to the front wall (d). The back wall is the one behind the person when they film.
- A piece's x and y are its middle. w is its width, d its depth front to back, before it is turned.
- turn is degrees clockwise seen from above. At 0 the piece's front faces into the room, away from the back wall. So furniture against the back wall has turn 0, against the right wall 90, against the front wall 180, against the left wall 270. Furniture turns in steps of 15.
- Keep every piece inside the room, and furniture on the floor from overlapping other furniture, except rugs. Leave room to walk.
- A person who sits on a seat moves with that seat by itself: don't move them unless asked. To sit a person on a seat, put them at the seat's x and y.
- A camera or light that points at something keeps pointing at it by itself after either moves.
- A piece with "fixed": true is locked. Don't move it or take it away; if they asked you to, say in "said" that it is locked and they can unlock it above the room. New pieces can always be added.
- Doors and windows are part of the walls. Don't move them unless asked.

- If you can't tell what they mean, change nothing and ask one short question in "said". They can reply and you will see it.

The pieces now, after everything moved so far:
${JSON.stringify(all)}
${talk.length ? `
What has been said so far, oldest first. They may now be answering a question of yours, or asking you to change or take back part of what you did. The list of pieces above is the room as it is now, which they may also have changed by hand or with Undo.
${talk.map((t) => `They said: ${JSON.stringify(t.you)}\nYou replied: ${JSON.stringify(t.claude)} (${t.did})`).join("\n")}
` : ""}
What the person says now:
${words}`;
}
// Do what Claude gave, as one step that Undo takes back: pieces taken away, new pieces, and moves.
// Returns how many of each. `did.all` is the lot.
function reshape(moves = [], add = [], remove = []) {
  const now = performance.now(), did = { moved: 0, added: 0, removed: 0, all: 0 };
  let beat = 0;
  const pop = (p) => { p.born = now + beat * 70; sfx("clean-mouth-pop", 0.6, beat * 0.07, 0.9 + (beat % 8) * 0.06); beat++; };
  if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.held = 0; }
  // Taken away first, so that a new piece can go where an old one stood.
  for (const id of remove.slice(0, 80)) {
    const p = Number.isInteger(id) ? byId(id) : null;
    if (!p || fixed(p)) continue;
    state.pieces.splice(state.pieces.indexOf(p), 1);
    state.runs.delete(p.id);
    did.removed++;
  }
  if (did.removed) {
    for (const p of state.pieces) {
      if (canPoint(p) && p.at && !byId(p.at)) p.at = 0;
      if (p.kind === "person" && p.sat && !byId(p.sat)) { p.sat = 0; p.pose = "stand"; p.perch = false; }
    }
    sfx("quick-air-whoosh", 0.7);
  }
  const fresh_ = [];
  for (const q of add.slice(0, 30)) {
    if (!q || typeof q !== "object" || state.pieces.length >= 150) continue;
    let kind = String(q.kind || "").toLowerCase();
    if (!KINDS[kind]) kind = "block";
    const more = { ...q, id: 0, at: 0, sat: 0, file: undefined, name: typeof q.name === "string" && q.name.trim() ? q.name.trim() : fresh(kind) };
    if (GEAR[kind]) {
      more.h = q.height ?? q.h; more.z = 0;
      const on = String(q.stands || "").toLowerCase().replace(/ arm$/, "");
      if (kind === "camera") more.mount = on; else more.stand = on === "stand" ? "floor" : on;
    }
    const p = adopt(piece(kind, more));
    if (kind === "camera" && (p.mount === "ceiling" || p.mount === "boom") && q.height === undefined && q.h === undefined) p.h = round(Math.max(1.8, state.room.h - 0.5));
    if (kind === "light" && p.stand === "ceiling" && q.height === undefined && q.h === undefined) p.h = round(Math.max(1.8, state.room.h - 0.6));
    if (GEAR[kind]) p.h = round(num(p.h, 0.15, Math.max(0.5, state.room.h - 0.1), p.h));
    if (!free(p)) snap(p);
    state.pieces.push(p);
    fresh_.push([p, q]);
    pop(p);
    did.added++;
  }
  // A new camera or light points at what Claude named, once everything new is in the room.
  for (const [p, q] of fresh_) {
    if (!canPoint(p) || (p.kind === "person" && q.pointsAt === "person")) continue;
    const t = q.pointsAt === "person" ? nearest(p) : byId(Number(q.pointsAt));
    p.at = t && t !== p ? t.id : 0;
  }
  for (const [p] of fresh_) if (p.kind === "person") settle(p, true);
  for (const m of moves.slice(0, 80)) {
    const p = m && typeof m === "object" && Number.isInteger(m.id) ? byId(m.id) : null;
    if (!p || fixed(p)) continue;
    const was = JSON.stringify(bare(p));
    p.x = round(num(m.x, 0, state.room.w, p.x)); p.y = round(num(m.y, 0, state.room.d, p.y));
    if (Number.isFinite(Number(m.turn))) p.turn = ((Math.round(Number(m.turn) / (free(p) ? 1 : 15)) * (free(p) ? 1 : 15)) % 360 + 360) % 360;
    if (GEAR[p.kind]) {
      if (m.height !== undefined) p.h = round(num(m.height, 0.15, Math.max(0.5, state.room.h - p.z - 0.1), p.h));
      if (m.pointsAt !== undefined) { const q = byId(Number(m.pointsAt)); p.at = q && q !== p ? q.id : 0; }
    } else if (p.kind === "person") {
      p.sat = 0; p.pose = "stand"; p.perch = false;
      if (m.pointsAt !== undefined) { const q = byId(Number(m.pointsAt)); p.at = q && q !== p ? q.id : 0; }
    }
    else snap(p);
    if (JSON.stringify(bare(p)) === was) continue;
    pop(p);
    did.moved++;
  }
  did.all = did.moved + did.added + did.removed;
  if (!did.all) return did;
  // People who were moved sit down again if they landed on a seat; the rest follow their seats.
  for (const m of moves) { const p = Number.isInteger(m?.id) ? byId(m.id) : null; if (p?.kind === "person" && !p.sat) settle(p, true); }
  if (!onAir()) state.live = 0;
  state.sel = -1;
  mark(); draw();
  return did;
}
const moveAll = (moves) => reshape(moves).moved;
const say = (text, bad = false) => { $("status").textContent = text; $("status").classList.toggle("bad", bad); };

const FAILED = {
  not_granted: "Claude wasn't allowed to help on this page, so it can't build the room. You can still add pieces yourself.",
  sampling_disabled: "Claude isn't available for this account here. You can still add pieces yourself.",
  rate_limited: "Claude is busy or you've reached a limit. Try again in a little while.",
  session_expired: "You need to sign in to Claude again, then try once more.",
  image_rejected: "One of the photos couldn't be used. Try JPEG or PNG photos, and fewer of them.",
  images_unavailable: "Photos can't be sent from here. Describe the room in words and try again.",
  refused: "Claude wouldn't work from that. Try different photos or words.",
  invalid_json: "Claude's answer couldn't be read. Try again.",
  prompt_too_large: "That's too much text. Shorten the description and try again.",
};

function question(haveSize) {
  const r = state.room;
  const kinds = Object.entries(KINDS).filter(([k]) => !free({ kind: k }))
    .map(([k, v]) => `- "${k}": usually ${v[2]} wide, ${v[3]} deep, ${v[4]} high${v[5] ? `, ${v[5]} off the floor` : ""}`).join("\n");
  return `You are laying out a simple 3D model of a room that someone films videos in, from their photos and their description. Work out what furniture is in the room and where it is.

Reply with only JSON, in this shape:
{"room":{"w":4.0,"d":3.5,"h":2.4},"pieces":[{"kind":"desk","name":"Desk","x":2.0,"y":0.4,"w":1.6,"d":0.7,"h":0.75,"z":0,"turn":0,"colour":"#8a6f52"}],"unsure":["One short sentence for each thing you had to guess."]}

Measurements are metres.
- The room is a box. x runs from the left wall (0) to the right wall (w). y runs from the back wall (0) to the front wall (d). The back wall is the one behind the person when they film; if you can't tell, take the wall the first photo mostly looks at, and say so in "unsure".
- A piece's x and y are the middle of the piece. z is how far its bottom is off the floor: 0 for furniture, the height of the surface for anything standing on a desk or shelf.
- w is its width, d its depth front to back, h its height, all before it is turned.
- turn is degrees clockwise seen from above, in steps of 15. At 0 the piece's front faces into the room, away from the back wall. So furniture against the back wall has turn 0, against the right wall 90, against the front wall 180, against the left wall 270. A chair tucked under a desk on the back wall faces the back wall: turn 180.
- Doors and windows go flat on a wall: put their middle on the wall and turn them as furniture against that wall.
- Keep every piece inside the room. Pieces on the floor mustn't overlap, except rugs.
${haveSize ? `- The person measured the room: w ${r.w}, d ${r.d}, h ${r.h}. Use exactly these.` : "- Estimate the room's size."}

"kind" must be one of these. Use "block" for anything else worth showing, with a name and a colour. Give each piece a short plain name the person would recognise, and its main colour.
${kinds}

Leave out small clutter. At most 40 pieces. Don't include people, lights on stands, cameras or tripods: those are added elsewhere.`;
}

async function claude() {
  const use = window.claude?.use;
  if (!window.claude) {
    // Not inside Claude at all: the section goes, and what the page says moves up under The room.
    const group = $("build").closest("details");
    $("studio").closest(".gb").append($("status"), $("unsure"));
    group.hidden = true;
    return;
  }
  const sample = use ? await window.claude.use("sample").catch(() => null) : null;
  const build = $("build"), stop = $("stop"), move = $("rearrange");
  if (!sample) {
    build.disabled = true; move.disabled = true;
    say("Claude can't be reached from this screen. You can still try the example and add pieces yourself.");
    return;
  }
  const limits = await sample.limits().catch(() => null);
  if (!limits?.images) {
    $("photos").disabled = true;
    $("photo-note").textContent = "Photos can't be sent from here, so describe the room in words.";
  } else {
    $("photos").accept = limits.images.mediaTypes.join(",");
    $("photo-note").textContent = `Two to four photos from different corners work best. Up to ${limits.images.maxCount}.`;
  }
  let going = null;
  stop.addEventListener("click", () => going?.abort());
  build.addEventListener("click", async () => {
    const photos = limits?.images ? [...$("photos").files].slice(0, limits.images.maxCount) : [];
    const words = $("words").value.trim().slice(0, 4000);
    if (!photos.length && !words) { say("Add a photo or a few words about the room first.", true); return; }
    going = new AbortController();
    build.disabled = true; move.disabled = true; stop.hidden = false;
    $("unsure").replaceChildren();
    say(photos.length ? `Claude is looking at ${photos.length} photo${photos.length > 1 ? "s" : ""}. This can take a minute or two.` : "Claude is reading your description. This can take a minute.");
    try {
      const input = question(true) + (words ? `\n\nThe person's own description:\n${words}` : "") + (photos.length ? "\n\nThe photos are of this room." : "\n\nThere are no photos.");
      const how = { signal: going.signal, cache: false };
      if (photos.length) how.images = photos;
      const got = await sample.json(input, how);
      const pieces = Array.isArray(got?.pieces) ? got.pieces.filter((p) => p && typeof p === "object" && !free({ kind: String(p.kind || "").toLowerCase() })) : [];
      if (!pieces.length) { say("Claude couldn't make out any furniture. Try clearer photos or more words.", true); return; }
      // What was here goes into a set-up first, so building over a room never loses it.
      const kept = state.pieces.length > 0;
      if (kept) await store(BEFORE);
      fill(state.room, pieces);
      const notes = (Array.isArray(got.unsure) ? got.unsure : []).slice(0, 8).map((t) => {
        const li = document.createElement("li");
        li.textContent = String(t).slice(0, 200);
        return li;
      });
      $("unsure").replaceChildren(...notes);
      say(`Claude placed ${state.pieces.length} pieces.${kept ? ` The room you had is in Set-ups as "${BEFORE}".` : ""}${notes.length ? " What it guessed:" : ""}`);
      talk.length = 0;
      heard(words || `Build my room from ${photos.length} photo${photos.length === 1 ? "" : "s"}.`, `I built the room with ${state.pieces.length} pieces.${notes.length ? ` I guessed: ${notes.map((li) => li.textContent).join(" ").slice(0, 300)}` : ""}`, "you built the whole room, and it is the list of pieces");
    } catch (e) {
      if (e?.code === "cancelled") say("Stopped.");
      else say(FAILED[e?.code] || "Something went wrong reaching Claude. Try again.", true);
    } finally {
      build.disabled = false; move.disabled = false; stop.hidden = true; going = null;
    }
  });
  // Moving what is already here, all at once, from a sentence. Enter sends it; Shift and Enter starts a new line.
  $("move-words").addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); if (!move.disabled) move.click(); } });
  $("talk-new").addEventListener("click", () => { talk.length = 0; spoken(); $("unsure").replaceChildren(); say(""); $("move-words").focus(); });
  move.addEventListener("click", async () => {
    const words = $("move-words").value.trim().slice(0, 2000);
    if (!words) { $("move-words").focus(); say("Say what to move, add or take away first.", true); return; }
    going = new AbortController();
    build.disabled = true; move.disabled = true; stop.hidden = false;
    $("unsure").replaceChildren();
    say("Claude is working out where things go. This can take a minute.");
    try {
      const got = await sample.json(rearrange(words), { signal: going.signal, cache: false });
      const list = (v) => (Array.isArray(v) ? v : []);
      const did = reshape(list(got?.moves), list(got?.add), list(got?.remove)), n = did.all;
      const count = (k, word) => (did[k] ? `${word} ${did[k]} piece${did[k] === 1 ? "" : "s"}` : "");
      const what = [count("added", "added"), count("removed", "took away"), count("moved", "moved")].filter(Boolean);
      const sum = what.length > 1 ? `${what.slice(0, -1).join(", ")} and ${what.at(-1)}` : what[0] || "";
      const notes = (Array.isArray(got?.unsure) ? got.unsure : []).slice(0, 8).map((t) => {
        const li = document.createElement("li");
        li.textContent = String(t).slice(0, 200);
        return li;
      });
      $("unsure").replaceChildren(...notes);
      const shut = Object.keys(LOCKS).filter((k) => state[k]).map((k) => LOCKS[k][1]);
      const locked = shut.length ? ` Locked just now, so not moved: ${shut.join(", ")}. Unlock above the room to move those too.` : "";
      const said = typeof got?.said === "string" ? got.said.trim().slice(0, 300) : "";
      heard(words, said || (n ? `I ${sum}.` : "I didn't change anything. Try saying it another way."), n ? `you ${sum}` : "you changed nothing");
      $("move-words").value = "";
      if (!n) say(said.endsWith("?") ? "Claude has a question. Reply in the box." : `Nothing changed. Reply in the box to carry on.${locked}`);
      else say(`Claude ${sum}. Undo takes it all back in one go.${notes.length ? " What Claude wasn't sure of:" : ""}`);
    } catch (e) {
      if (e?.code === "cancelled") say("Stopped.");
      else say(FAILED[e?.code] || "Something went wrong reaching Claude. Try again.", true);
    } finally {
      build.disabled = false; move.disabled = false; stop.hidden = true; going = null;
    }
  });
}

fields();
start3d();
setView("angle");
shelf();
mark();
if (SHOOT) import("./shoot.js"); else { claude(); storage(); }

export { THREE, hook, state, three, piece, adopt, byId, free, roomOf, need, lights, setView, settle, draw, top, asset, look, solidly };
