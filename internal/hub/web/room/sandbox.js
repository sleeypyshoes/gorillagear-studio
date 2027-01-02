import { hirePanel, SHOP } from "./hire.js";
import { STOCK } from "./stock.js";
import { rigged, rigBuilder, supportsOf, reach as zoomOf, looksLike, CROP, clips as fitsOn, clip as clipOn, under as underneath, lifts, LIFT as RIG_LIFT, low, covers, lensFor, SUPPORTS, BASES, GLASS, SOFTS, STOPS } from "./rig.js";
import { tour } from "./guide.js";
import { plain as usualKey, padded, binder, keyOf, buttonOf } from "./binds.js";
import { shootWith, sharp, blurAgain, blurLevel, blurHold } from "./lens.js";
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
import { ramp, flat, INK, FAINT, outlined, gearShape, gimbalLift, LIGHTS, ROUND, KIT, KIT_SCALE } from "./shapes.js";
import { rounds, rounded, edge } from "./furniture.js";
import { sixteen, BITS } from "./bits.js";
import { soften, sharpness, keepUp, grounded as blot } from "./look.js";
import { FIGURES, pose as setPose, hang, act, topOf } from "./figures.js";
import { studioNote } from "./studio-note.js";
import { around as nearby, begin as crowdBegin, make as mannequin, cleanLook, drive as driveToy, poke as pokeToy } from "./crowd.js";
import { openDresser } from "./dresser.js";
import { EXAMPLES } from "./examples.js";
import { ACTS, actOf } from "./acts.js";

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
  "support": ["Tripod", "", 0.7, 0.7, 1.3, 0, "#b9b5c9"],
  "person": ["Person", "", 0.5, 0.35, 1.7, 0, "#8b6cf0"],
  "sofa": ["Sofa", "loungeSofa", 1.9, 0.85, 0.8, 0, "#6d7f96"],
  "corner sofa": ["Corner sofa", "loungeSofaCorner", 2.2, 2.2, 0.8, 0, "#6d7f96"],
  "armchair": ["Armchair", "loungeChairRelax", 0.8, 0.9, 0.9, 0, "#6d7f96"],
  "chair": ["Chair", "chairModernCushion", 0.45, 0.45, 0.9, 0, "#4c5563"],
  "desk chair": ["Desk chair", "chairDesk", 0.6, 0.6, 0.95, 0, "#4c5563"],
  "bed": ["Bed", "bedDouble", 1.6, 2.0, 0.6, 0, "#b9b3c9"],
  "desk": ["Desk", "desk", 1.4, 0.7, 0.75, 0, "#8a6f52"],
  "corner desk": ["Corner desk", "", 1.6, 1.6, 0.75, 0, "#8a6f52"],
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
  "trophy": ["Trophy", "", 0.14, 0.14, 0.28, 0.75, "#f4c553"],
  "rubber duck": ["Rubber duck", "", 0.17, 0.13, 0.16, 0.75, "#f4c553"],
  "toy robot": ["Toy robot", "", 0.17, 0.12, 0.27, 0.75, "#6f9bc4"],
  "cactus": ["Cactus", "", 0.16, 0.16, 0.27, 0.75, "#4aa377"],
  "bananas": ["Bananas", "", 0.24, 0.15, 0.12, 0.75, "#f4c553"],
  "clapperboard": ["Clapperboard", "", 0.28, 0.07, 0.24, 0.75, "#2b2937"],
  "globe": ["Globe", "", 0.2, 0.2, 0.28, 0.75, "#6f9bc4"],
  "speaker": ["Speaker", "speaker", 0.25, 0.25, 1.0, 0, "#2c2c34"],
  // Things to film: what a review or a product video is about. Drawn in furniture.js.
  "bicycle": ["Bicycle", "", 1.75, 0.55, 1.05, 0, "#ee8267"],
  "motorbike": ["Motorbike", "", 2.1, 0.8, 1.15, 0, "#ee8267"],
  "gorilla box": ["Gorilla Box", "", 0.62, 0.6, 1.15, 0, "#4834e1"],   // its real size, from the design
  "pinball": ["Pinball machine", "", 0.61, 1.11, 1.66, 0, "#4834e1"],
  // Prizes from the pinball machine: each is one of the game's own models, fetched only once it is won or in the room.
  "golden banana": ["Golden banana", "prize-banana", 0.17, 0.08, 0.24, 0.75, "#ffd93d"],
  "prize snail": ["Snail", "prize-snail", 0.09, 0.2, 0.12, 0.75, "#8bd36b"],
  "prize drone": ["Drone", "prize-drone", 0.3, 0.24, 0.13, 0.75, "#9aa0b5"],
  "prize raccoon": ["Raccoon", "prize-racc", 0.25, 0.25, 0.25, 0.75, "#8a8a99"],
  "jungle palm": ["Jungle palm", "prize-palm", 1.45, 1.4, 1.6, 0, "#3fae5a"],
  "car": ["Car", "", 4.2, 1.8, 1.45, 0, "#ee8267"],
  "scooter": ["Electric scooter", "", 1.1, 0.45, 1.15, 0, "#5fb98a"],
  "skateboard": ["Skateboard", "", 0.8, 0.22, 0.12, 0, "#d9a66c"],
  "guitar": ["Guitar on a stand", "", 0.4, 0.36, 1.05, 0, "#f4c553"],
  "console": ["Games console", "", 0.34, 0.26, 0.09, 0.75, "#f4ead9"],
  "laptop": ["Laptop", "", 0.34, 0.24, 0.22, 0.75, "#55536a"],
  "trainers": ["Trainers", "", 0.26, 0.3, 0.11, 0.75, "#ee8267"],
  "phone": ["Phone on a stand", "", 0.08, 0.09, 0.16, 0.75, "#2b2937"],
  "floor lamp": ["Floor lamp", "lampRoundFloor", 0.35, 0.35, 1.6, 0, "#d9cfae"],
  "led strip": ["LED strip", "", 1.0, 0.03, 0.03, 0, "#a05bff"],
  "plant": ["Plant", "pottedPlant", 0.5, 0.5, 1.1, 0, "#4f8a55"],
  "rug": ["Rug", "rugRectangle", 2.0, 1.4, 0.02, 0, "#7a5f8f"],
  // A named, coloured patch of floor: "Filming area", "Backstage" (Suhail, 1 Jan). Seen in the room, never in a camera's picture.
  "area": ["Area", "", 2.5, 2.0, 0.01, 0, "#5fb98a"],
  "round rug": ["Round rug", "rugRound", 1.5, 1.5, 0.02, 0, "#7a5f8f"],
  "door": ["Door", "", 0.85, 0.06, 2.0, 0, "#b08d68"],
  "window": ["Window", "", 1.2, 0.06, 1.1, 0.9, "#9fd0e8"],
  "block": ["Something else", "", 0.8, 0.5, 0.8, 0, "#77738a"],
};
// The shelf under the room: [heading, [[kind, name on the shelf, how it starts], ...]]
// GORILLAGEAR's own kit, which can be hired: [name, pounds a day, its page], as on gorillagear.uk on 29 December 2026.
const HIRE_SITE = "https://gorillagear.uk/", HIRE_AT = "29 December";
const HIRE = {
  a7iv: ["Sony A7 IV", 35, "sony-a7iv-body-kit", 3628],
  a7iii: ["Sony A7 III", 25, "sony-a7-iii-body-24-2mp-full-frame-sony-e", 5184],
  fx30: ["Sony FX30", 28, "sony-fx30-body-kit", 4802],
  action5: ["DJI Osmo Action 5 Pro", 20, "dji-osmo-action-5-pro", 3613],
  rs4: ["DJI RS 4 gimbal", 20, "dji-rs-4-gimbal-with-briefcase-handle", 3653],
  shark: ["iFootage Shark Slider Nano II", 25, "ifootage-shark-slider-nano-ii-460", 3655],
  tribex: ["SmallRig TRIBEX II tripod", 15, "smallrig-tribex-ii-carbon-fibre-tripod-with-fluid-head", 3651],
  boom: ["Pixapro boom arm with stand", 6, "pixapro-boom-arm-66-160cm-with-light-stand", 4446],
  stand: ["Soonpho 2 m light stand", 5, "soonpho-200cm-aluminium-light-stand", 5116],
  softbox: ["SmallRig RA-D60 softbox", 4, "smallrig-ra-d60-mini-parabolic-softbox", 3640],
  rc100c: ["SmallRig RC 100C colour light", 25, "smallrig-rc-100c-rgb-led-light", 4749],
  rc100b: ["SmallRig RC 100B light", 20, "smallrig-rc-100b-bi-colour-led-light", 4428],
  rc100cKit: ["SmallRig RC 100C with softbox and stand", 35, "smallrig-rc-100c-rgb-light-softbox-and-stand-bundle", 4751],
  rc100bKit: ["SmallRig RC 100B with softbox and stand", 30, "smallrig-rc-100b-light-softbox-and-stand-bundle", 4627],
  mtpro: ["Aputure MT Pro tube light", 10, "aputure-mt-pro-rgb-tube-light", 3632],
  lens1625: ["Sony FE 16-25mm F2.8 G lens", 25, "sony-fe-16-25mm-f2-8-g", 3620],
  lens2450: ["Sony FE 24-50mm F2.8 G lens", 25, "sony-fe-24-50mm-f2-8-g", 3621],
  lens35: ["Sigma 35mm F1.4 Art lens", 20, "sigma-35mm-f1-4-dg-dn-art-sony-e-mount", 4725],
  lens70200: ["Sony FE 70-200mm F4 G II lens", 25, "sony-fe-70-200mm-f4-macro-g-oss-ii", 3619],
  prompter: ["Teleprompter kit with 14-inch screen", 75, "teleprompter-kit-prompter-and-14-inch-screen", 5359],
};
HIRE.standA = ["K&F 2 m light stand", 5, "kf-concept-2m-light-stand-with-ball-head-a", 5114];
HIRE.standB = ["K&F 2 m light stand, second", 5, "kf-concept-2m-light-stand-with-ball-head-b", 5115];
HIRE.ps30 = ["Ambitful PS30 softbox", 3, "ambitful-ps30-30cm-bowens-softbox", 3641];
HIRE.ls285 = ["Soonpho stand with boom pole", 8, "soonpho-ls285c-270cm-carbon-fibre-light-stand-with-boom-pole", 4727];
HIRE.treeroot = ["Ulanzi TreeRoot travel tripod", 10, "ulanzi-falcam-treeroot-carbon-fibre-travel-tripod", 4780];
HIRE.osmo360 = ["DJI Osmo 360", 25, "dji-osmo-360", 4722]; HIRE.x5 = ["Insta360 X5", 25, "insta360-x5", 4654];
HIRE.standC = ["Soonpho 2 m carbon light stand", 6, "soonpho-200cm-carbon-fibre-light-stand", 5117];
HIRE.stand220 = ["Neewer 2.2 m carbon light stand", 6, "neewer-carbon-fibre-light-stand-220cm", 3642];
HIRE.stand300 = ["Ambitful 3 m wheeled light stand", 8, "ambitful-as-300-300cm-stainless-steel-wheeled-light-stand", 5148];
HIRE.lens11 = ["Sony E 11mm F1.8 lens", 15, "sony-e-11mm-f1-8-aps-c", 4804];
HIRE.lens1770 = ["Tamron 17-70mm F2.8 lens", 15, "tamron-17-70mm-f2-8-di-iii-a-vc-rxd-sony-e-aps-c", 4806];
HIRE.fs40 = ["Ambitful FS40 softbox", 4, "ambitful-fs40-40cm-softbox-with-honeycomb-grid", 4747];
const HIRE_CAMS = ["a7iv", "a7iii", "fx30", "action5", "osmo360", "x5"], OWN_LENS = ["action5", "osmo360", "x5"], HIRE_LIGHTS = ["rc100c", "rc100b", "mtpro"];
// Everything from GORILLAGEAR that one piece stands for: the camera with its lens and what it stands on, a light
// with its softbox and stand. A camera of your own on GORILLAGEAR's teleprompter counts for the teleprompter.
function hireOf(p) {
  const out = [];
  if (p.kind === "camera") {
    if (p.hire) out.push(p.hire);
    if (p.glass) out.push(p.glass);
    if (p.prompter) out.push("prompter");
  } else if (p.kind === "block" && p.hire) out.push(p.hire);
  else if (p.kind === "light") {
    if (p.hire) out.push(p.baseKit === "kit" ? `${p.hire}Kit` : p.hire);
    if (p.soft && p.baseKit !== "kit") out.push(p.soft);
  }
  if (GEAR[p.kind] || p.kind === "support") out.push(...supportsOf(p));
  return out;
}
// The same, with a bundle as the things inside it: there is one of each.
const things = (p) => hireOf(p).flatMap((k) => SHOP.parts[k] || [k]);
const usedBy = (k, not = 0) => state.pieces.some((q) => q.id !== not && !(state.carry && q === chosen() && q.id !== not) && things(q).includes(k));
const oneOf = (m) => (m?.prompter ? "prompter" : m?.hire || m?.baseKit || (SUPPORTS[m?.slider] && m.slider) || (SUPPORTS[m?.gimbal] && m.gimbal) || "");
const pounds = (n) => `£${n}`;
const hireSum = (keys) => keys.reduce((sum, k) => sum + HIRE[k][1], 0);

// Today's price for what we know, and everything else on the shop's shelves as a case of kit that can stand in the room.
// What the shop no longer has can't be picked.
const KNOWN = new Map(Object.entries(HIRE).map(([k, h]) => [h[3], k])), IN_STOCK = new Set();
const MORE = { 24: "Sound", 22: "Lenses", 152: "Stands and tripods", 168: "Gimbals and sliders", 23: "Flashes and more", 205: "Softboxes", 44: "Batteries and cards", 206: "Monitors", 150: "Action camera extras", 18: "Other cameras", 151: "Drones", 25: "Bags" };
const MORE_ORDER = { "Lenses": 1, "Gimbals and sliders": 1, "Stands and tripods": 1, "Softboxes": 1, "Other cameras": 1, "Drones": 1, "Fog machines": 1 };
const CASES = {};
const NOT_PLACED = new Set(["Batteries and cards", "Monitors", "Bags", 5111, 5110, 4815, 4832, 3630, 4637, 4642, 3631, 4864, 5118, 3605, 4556]), ACTION_CAMS = new Set([4722, 4654]);
const MORE_KEYS = Object.keys(MORE_ORDER).filter((k) => k !== "Lenses");   // lenses have a heading of their own (Suhail, 1 Jan)
// The shop's names say everything. Here: what it is, in at most 40 letters, cut between words.
function short(name) { const s = name.replace(/ \((?![AB]\))[^)]*\)/g, ""); return s.length <= 40 ? s : s.slice(0, 41).replace(/ [^ ]*$/, "").replace(/ (with|and|for|from)$/, ""); }
for (const [id, name, rate, page, cats] of STOCK) {
  const k = KNOWN.get(id) || `s${id}`;
  if (KNOWN.has(id)) HIRE[k][1] = rate; else HIRE[k] = [short(name), rate, page, id];
  IN_STOCK.add(k);
  if (SUPPORTS[k] || cats.includes(163) || HIRE_CAMS.includes(k) || HIRE_LIGHTS.includes(k)) continue;
  let at = MORE[cats.find((c) => MORE[c])] || "Flashes and more";
  // Only what you'd stand in the room (Suhail, 2 Jan: no batteries, action camera accessories, "the iPad, etc."; flashes wait for a flash section of their own).
  if (NOT_PLACED.has(at) || NOT_PLACED.has(id)) continue;
  if (at === "Action camera extras") { if (!ACTION_CAMS.has(id)) continue; at = "Other cameras"; }
  if (at === "Flashes and more") at = "Fog machines";
  (CASES[at] ||= []).push(["block", short(name), { hire: k, w: 0.4, d: 0.28, h: 0.24, colour: "#4b4b57" }]);
}
// One of GORILLAGEAR's supports with nothing on it.
function loose(k) { const [part, base] = SUPPORTS[k]; return part === "base" ? { base, baseKit: k, h: { tripod: 1.3, stand: 1.7, boom: 2 }[base] } : { base: "none", [part]: k }; }
const stockCam = (k, label, more) => ["camera", label, { hire: k, ...more }], stockLamp = (k, label, more) => ["light", label, { hire: k, ...more }];
// The shelf under the room: [heading, what GORILLAGEAR has, plain pieces]. One heading shows at a time.
const SHELF = [
  ["Cameras", [stockCam("a7iv", "Sony A7 IV"), stockCam("a7iii", "Sony A7 III"), stockCam("fx30", "Sony FX30"), stockCam("action5", "Osmo Action 5 Pro", { lens: 16, h: 1.2 }), stockCam("osmo360", "DJI Osmo 360", { lens: 12, h: 1.2 }), stockCam("x5", "Insta360 X5", { lens: 12, h: 1.2 }), ["camera", "Teleprompter", { prompter: true, lens: 50 }]],
    [["camera", "Camera"]]],
  ["Lenses", CASES.Lenses || [], []],
  ["Lights", [stockLamp("rc100c", "RC 100C, any colour", { type: "softbox" }), stockLamp("rc100b", "RC 100B, white", { type: "softbox" }), stockLamp("mtpro", "MT Pro tube", { type: "tube", h: 0.17, power: 60 })],
    [["light", "Softbox", { type: "softbox" }], ["light", "Spotlight", { type: "cob" }], ["light", "Lantern", { type: "lantern" }], ["light", "LED panel", { type: "panel" }], ["light", "Tube light", { type: "tube", h: 0.17, power: 60 }], ["led strip"], ["floor lamp"], ["table lamp"]]],
  ["Stands and sliders", Object.keys(SUPPORTS).map((k) => ["support", { tribex: "TRIBEX II tripod", treeroot: "TreeRoot travel tripod", shark: "Shark Slider Nano II", rs4: "DJI RS 4 gimbal", boom: "Pixapro boom stand", ls285: "Soonpho boom stand", stand: "Soonpho 2 m stand", standA: "K&F 2 m stand, A", standB: "K&F 2 m stand, B", standC: "Soonpho carbon stand", stand220: "Neewer 2.2 m stand", stand300: "Ambitful 3 m stand" }[k], loose(k)]),
    [["support", "Tripod", { base: "tripod" }], ["support", "Light stand", { base: "stand", h: 1.7 }], ["support", "Boom stand", { base: "boom", h: 2 }], ["support", "Slider", { base: "none", slider: "any" }], ["support", "Gimbal", { base: "none", gimbal: "any" }]]],
  ["Sound", CASES.Sound || [], [["speaker"]]],
  // A plain person to dress yourself, and ready-made ones (Suhail, 2 Jan): each is an outfit of the maker's, so "Change look" carries on from it.
  ["People", [], [["person", "Person"], ["person", "Presenter", { look: "host", colour: "#f0d0b5", name: "Presenter" }], ["person", "Podcaster", { look: "podcast", colour: "#c68a63", name: "Podcaster" }], ["person", "Streamer", { look: "gamer", colour: "#e0a878", name: "Streamer" }], ["person", "Director", { look: "director", colour: "#8a5a3c", name: "Director" }], ["person", "Camera operator", { look: "camera", colour: "#f0d0b5", name: "Camera operator" }], ["person", "Sound recordist", { look: "sound", colour: "#4d3224", name: "Sound recordist" }], ["person", "Chef", { look: "chef", colour: "#e0a878", name: "Chef" }], ["person", "Yoga teacher", { look: "yoga", colour: "#c68a63", name: "Yoga teacher" }], ["person", "Gym-goer", { look: "gym", colour: "#8a5a3c", name: "Gym-goer" }], ["person", "Singer", { look: "singer", colour: "#f0d0b5", name: "Singer" }], ["person", "DJ", { look: "dj", colour: "#4d3224", name: "DJ" }], ["person", "Fashion model", { look: "model", colour: "#e0a878", name: "Fashion model" }], ["person", "Maker", { look: "maker", colour: "#c68a63", name: "Maker" }], ["person", "Superhero", { look: "hero", colour: "#8b6cf0", name: "Superhero" }], ["person", "Astronaut", { look: "space", colour: "#d9d6e6", name: "Astronaut" }]]],
  ["Furniture", [], [["sofa"], ["corner sofa"], ["armchair"], ["chair"], ["desk chair"], ["bed"], ["desk"], ["corner desk"], ["table"], ["coffee table"], ["round table"], ["bedside"], ["shelving"], ["shelves"], ["cabinet"], ["tv unit"]]],
  ["Decor", [], [["gorilla box"], ["pinball"], ["tv"], ["monitor"], ["keyboard"], ["small plant"], ["plant"], ["books"], ["rug"], ["round rug"], ["area"], ["block", "Stage", { w: 3, d: 2, h: 0.4 }], ["block"]]],
  ["Props", [], [["car"], ["motorbike"], ["bicycle"], ["scooter"], ["skateboard"], ["guitar"], ["console"], ["laptop"], ["trainers"], ["phone"]]],
  ["Collectibles", [], [["trophy"], ["rubber duck"], ["toy robot"], ["cactus"], ["bananas"], ["clapperboard"], ["globe"], ["golden banana"], ["prize snail"], ["prize drone"], ["prize raccoon"], ["jungle palm"]]],
  ["More kit", MORE_KEYS.flatMap((k) => CASES[k] || []), []],
];
const GEAR = { camera: true, light: true };
const COLLECT = ["trophy", "rubber duck", "toy robot", "cactus", "bananas", "clapperboard", "globe"];
let dressing = 0, dressFrom = [0, 1], dressTop = false;   // the furniture being filled close up, by its id, and which way it is looked at from
// Where what a camera points at sits in its shot: "thirds" chooses for itself, the rest name a row (top, middle,
// bottom) and a column (left, centre, right) of the thirds.
const FRAMES = ["thirds", "tl", "tc", "tr", "ml", "mc", "mr", "bl", "bc", "br"];
const OLD_FRAMES = { left: "tl", right: "tr", top: "tc", centre: "mc" };
const FRAME_SAYS = { thirds: "Auto", tl: "Top left", tc: "Top middle", tr: "Top right", ml: "Middle left", mc: "Dead centre", mr: "Middle right", bl: "Bottom left", bc: "Bottom middle", br: "Bottom right" };
// The colours to click for a person, a rug or a piece of furniture.
const COLOURS = [["#8b6cf0", "Purple"], ["#4a7dff", "Blue"], ["#2fb5c4", "Teal"], ["#3fae6a", "Green"], ["#e8c23a", "Yellow"], ["#f08a3c", "Orange"], ["#e0524a", "Red"], ["#ec6fa8", "Pink"],
  ["#f2efe6", "White"], ["#a9a9b3", "Grey"], ["#4b4b57", "Charcoal"], ["#22212b", "Black"], ["#8a5a3b", "Brown"], ["#d8b48a", "Sand"]];
const SEATS = /\b(sofa|settee|couch|armchair|chair|stool|bench|bed|seat)s?\b/i;
// Cameras, lights and people still move when the furniture is locked.
const free = (p) => !!GEAR[p.kind] || p.kind === "support" || p.kind === "person";
const fixed = (p) => (SHOOT ? !hook.real?.(p) : state.lock && !free(p)) || (state.lockLights && p.kind === "light") || (state.lockCams && p.kind === "camera");
// The three locks: what is kept in state, its tick above the room, and how to say it.
const LOCKS = { lock: ["lock", "furniture", "is", "it"], lockLights: ["lock-lights", "lights", "are", "them"], lockCams: ["lock-cams", "cameras", "are", "them"] };
const lockOf = (p) => LOCKS[p.kind === "light" ? "lockLights" : p.kind === "camera" ? "lockCams" : "lock"];
const lockedSays = (p, to) => { const [, what, be, it] = lockOf(p); return `The ${what} ${be} locked. Unlock ${it} above the room to ${to}.`; };

const state = {
  room: { w: 10, d: 5, h: 4 }, pieces: [], sel: -1,
  view: "angle", back: "angle", angle: Math.PI / 4, tilt: Math.atan2(42.4, 60), side: 0, zoom: 1, pan: { x: 0, y: 0 },
  carry: false, held: 0, live: 0, lock: false, lockLights: false, lockCams: false, dim: 0, naming: false, runs: new Map(),
  hand: 0,     // the piece the pointer has hold of, moved yet or not
  framing: 0,  // the camera whose framing grid is up
  open: 0,     // the piece whose sliders and dials are showing: shut again for each newly chosen piece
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
// A table lamp or a floor lamp: it switches on and off, and the first four that are on light the room. The rest only glow.
const isLamp = (p) => p.kind === "table lamp" || p.kind === "floor lamp";
const switches = (p) => p.kind === "light" || p.kind === "led strip" || isLamp(p);
const lampLit = (p) => isLamp(p) && p.on && !p.file;
const lampShines = (p) => lampLit(p) && state.pieces.filter(lampLit).indexOf(p) < 4;
function flick(p) { p.on = !p.on; sfx("light-switch-click"); mark(); draw(); }
const ledLit = (p) => (p.kind === "shelving" && p.led !== "none") || (p.kind === "led strip" && p.on);
const ledShines = (p) => ledLit(p) && state.pieces.filter(ledLit).indexOf(p) < 8;

// The hire kit that is a set of mics: two clip-on ones and a receiver, or a shotgun mic for a camera or a boom.
const MIC_SETS = { s3609: "clip", s4959: "clip", s3611: "clip", s4671: "shotgun" };
function piece(kind, more = {}) {
  if (!KINDS[kind]) kind = "block";
  const k = KINDS[kind], r = state.room, gear = GEAR[kind], fine = 1;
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
  // A mic from a wireless set that is on this piece, and a camera's receiver: the set's piece id.
  if (Number.isInteger(more.mic) && more.mic > 0 && ["person", "camera", "support"].includes(kind)) p.mic = more.mic;
  if (Number.isInteger(more.rx) && more.rx > 0 && kind === "camera") p.rx = more.rx;
  // A mic picked in Build a rig: its set joins the room when the rig is put down (see topMic).
  if (kind === "camera" && MIC_SETS[more.topMic] === "shotgun") p.topMic = more.topMic;
  if (kind === "camera") {
    p.lens = Math.round(num(more.lens, 11, 200, 35));
    p.stop = STOPS.includes(more.stop) ? more.stop : 2.8;
    // What it stands on. A slider's rail has a length and a direction of its own, and the camera is somewhere along it.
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
    if (OWN_LENS.includes(p.hire)) more = { ...more, glass: "" };
    rigged(p, more);
  }
  if (kind === "support") {
    p.rail = round(num(more.rail, 0.3, 2, 0.46));
    p.swing = Math.round(num(more.swing, 0, 359, p.turn));
    p.reach = round(num(more.reach, 0.3, 2.5, 1.2));
    rigged(p, more);
  }
  if (kind === "light") {
    p.type = LIGHTS[more.type] ? more.type : "softbox";
    p.hire = HIRE_LIGHTS.includes(more.hire) ? more.hire : "";
    p.spread = Math.round(num(more.spread, 10, 120, Math.min(LIGHTS[p.type][1], 120)));
    p.power = Math.round(num(more.power, 5, 100, 70));
    p.on = more.on !== false;
    // What it stands on. A boom arm has a direction and a length of its own: the stand is that far behind the lamp.
    p.swing = Math.round(num(more.swing, 0, 359, p.turn));
    p.reach = round(num(more.reach, 0.3, 2.5, 1.2));
    rigged(p, more);
  }
  // A Gorilla Box kept before its real measurements were known (0.8 x 0.6 x 1.9 m, a guess) takes its true size.
  if (kind === "gorilla box" && p.w === 0.8 && p.h === 1.9) { p.w = 0.62; p.d = 0.6; p.h = 1.15; }
  if (kind === "person") {
    { const l = cleanLook(more.look); if (l) p.look = l; }   // what they wear: a ready-made outfit by id, a look from the maker, or nothing
    if (ACTS.includes(more.act) || more.act === "none") p.act = more.act;   // what they are doing, when it isn't left to what they stand at
    p.seat = round(num(more.seat, 0.1, 1.5, 0.45)); p.sat = Number.isInteger(more.sat) && more.sat > 0 ? more.sat : 0; p.spot = Number.isInteger(more.spot) && more.spot > 0 ? more.spot : 0;
    // Sitting needs a seat. Without one a person stands, unless somebody sat them there on purpose (`perch`).
    p.perch = more.perch === true && !p.sat;
    // Knocked over, and which way they fell (degrees round the room, from the furniture that did it).
    p.lying = more.lying === true && p.sat > 0;   // in bed: down on purpose, on the mattress
    p.down = more.down === true && (!p.sat || p.lying);
    p.fall = num(more.fall, 0, 360, 0);
    p.pose = more.pose === "sit" && (p.sat || p.perch) && !p.down ? "sit" : "stand";
    // Who or what they keep looking at, if anything.
    p.at = Number.isInteger(more.at) ? more.at : 0;
  }
  if (kind === "block" && HIRE[more.hire]) { p.hire = more.hire; sized(p); }
  if (kind === "shelving") built(p, more);
  if (kind === "corner desk") p.corner = more.corner === "left" ? "left" : "right";
  if (more.main === true && !GEAR[kind]) p.main = true;
  if (kind === "led strip") stripped(p, more);
  if (isLamp(p)) { p.on = more.on !== false; p.power = Math.round(num(more.power, 5, 100, 60)); p.glow = /^#[0-9a-f]{6}$/i.test(more.glow || "") ? more.glow.toLowerCase() : "#ffe2b0"; }
  // A piece from somebody's own 3D model keeps that model's shape.
  if (typeof more.file === "string" && models[more.file]) p.file = more.file;
  // A piece of somebody's own model can be painted: its plain black and grey parts take this colour.
  if (p.file && /^#[0-9a-f]{6}$/i.test(more.paint || "")) p.paint = more.paint.toLowerCase();
  // With no stand of its own a rig rests on the floor, or on a piece of furniture and goes where that goes.
  if ((p.base === "none" || puts(p)) && Number.isInteger(more.rests) && more.rests > 0) p.rests = more.rests;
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
  base ||= { camera: "Camera", light: "Light", support: "Stand" }[kind] || KINDS[kind][0];
  const used = new Set(state.pieces.map((p) => p.name.toLowerCase()));
  if (!counted && !used.has(base.toLowerCase())) return base;
  for (let n = counted ? 1 : 2; ; n++) if (!used.has(`${base} ${n}`.toLowerCase())) return `${base} ${n}`;
}
const cameras = () => state.pieces.filter((p) => p.kind === "camera");
// The camera whose picture shows. There is always one if the room has a camera.
// Looking through a light: it stands in for the camera on air until the view goes back to the room.
const lampView = (p) => !!p && p.kind === "light" && state.lamp === p.id;
// How wide the view from a light is, in degrees up and down: its beam with room to spare, less when zoomed in.
const lampFov = (p) => Math.min(100, Math.max(8, (ROUND[p.type] ? 90 : Math.max(30, p.spread) * 1.5) / (state.lampZoom || 1)));
// The lens a view is like, for working out how far a drag turns it.
const seesLike = (p) => (p.kind === "light" ? 10.125 / Math.tan(rad(lampFov(p)) / 2) : looksLike(p));
function onAir() {
  if (state.lamp && !SHOOT) { const l = byId(state.lamp); if (l && l.kind === "light") return l; state.lamp = 0; }
  let c = byId(state.live);
  // On a shoot only a real camera that somebody chose: nothing shows its shot until then
  if (SHOOT) return c && c.kind === "camera" && hook.real?.(c) ? c : null;
  if (!c || c.kind !== "camera") { c = cameras()[0]; state.live = c ? c.id : 0; }
  return c || null;
}
const nearest = (p) => state.pieces.filter((q) => q.kind === "person" && q !== p).sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
const sitting = (p) => p.kind === "person" && p.pose === "sit";
// Whether people are drawn as the little dummy, which has animations of its own.
// The little dummy with its own animations is gone (Suhail, 31 Dec: one kind of mannequin). These stand in for it, so the lines
// that knew it stay as they were and are never reached.
const DUMMY = {}, dummy = () => null, play = () => {}, bend = () => {};
const model = () => false;
// How high the top of a piece is above its foot. The dummy sits on the floor when it has no seat.
const figure = () => ($("person").value === "toy" ? "toy" : FIGURES[$("person").value] ? $("person").value : "sign");
const head = (p) => !model() ? topOf(figure(), p.h, sitting(p) ? p.seat : null) : !sitting(p) ? p.h : p.sat ? p.seat + DUMMY.sitTop * p.h : DUMMY.floorTop * p.h;
const top = (p) => p.kind === "person" ? (p.down ? 0.35 : head(p)) : GEAR[p.kind] ? p.h + (p.kind === "light" && p.type === "softbox" ? 0.5 : 0.3) : p.h;
// The point a camera or light aims at when it is pointed at this piece: a person's face, the middle of anything else.
// The mannequin's eye line, as a share of its height below the top of its head: where its glasses sit (crew.js).
const EYES = 0.062;
const face = (q) => q.kind === "person" && q.down ? new THREE.Vector3(q.x + Math.cos(rad(q.fall)) * 0.88 * q.h, q.z + 0.15, q.y + Math.sin(rad(q.fall)) * 0.88 * q.h)
  : new THREE.Vector3(q.x, q.z + (q.kind === "person" ? top(q) - (model() ? DUMMY.face : EYES) * q.h : GEAR[q.kind] ? q.h : q.h / 2), q.y);
// A slider's carriage runs all but 23 cm of its rail. How far the camera is from the middle of the rail, in metres:
const rides = (p) => Math.max(0.05, p.rail - 0.23);
const slid = (p) => (p.kind === "camera" && p.mount === "slider" ? (p.slide / 100 - 0.5) * rides(p) : 0);
const lensAt = (p) => { const s = slid(p), a = rad(p.along || 0); return new THREE.Vector3(p.x + Math.cos(a) * s, p.z + p.h, p.y + Math.sin(a) * s); };
const facing = (p) => { const t = rad(p.turn), u = rad(p.tilt || 0); return new THREE.Vector3(-Math.sin(t) * Math.cos(u), Math.sin(u), Math.cos(t) * Math.cos(u)); };

const onBoom = (p) => p.base === "boom";
const footOf = (p) => { const a = rad(p.swing); return { x: p.x - Math.cos(a) * p.reach, y: p.y - Math.sin(a) * p.reach }; };

// ---------- solid furniture ----------

// Furniture is solid: a tripod, a light stand or a person can't stand inside it. Rugs, doors, windows and the
// small things that sit on a table don't count.
// A block called a stage, a riser or a platform is stood on, not walked into: whatever stands on the floor there
// stands on top of it, and so do the seats.
const STAGE = /\b(stage|riser|platform)\b/i;
const stageOf = (q) => q.kind === "block" && STAGE.test(q.name) && q.z < 0.1 && q.h <= 1.3;
// Flat on the floor and walked over: rugs, and the named areas marked on it.
const floored = (p) => p.kind.endsWith("rug") || p.kind === "area";
const floorAt = (x, y) => Math.max(0, ...state.pieces.filter((q) => stageOf(q) && over(q, x, y)).map((q) => q.z + q.h));
function onStage() {
  const any = state.pieces.some(stageOf);
  for (const p of state.pieces) {
    if (p.lying || (free(p) ? !grounded(p) : !any || !isSeat(p) || p.file)) continue;
    const f = standsAt(p); p.z = round(floorAt(f.x, f.y));
  }
}
const solid = (q) => !stageOf(q) && !free(q) && !onWall(q) && !floored(q) && !q.rests && q.z < 0.4 && q.h > 0.15;
// Whether a camera, light or person stands on the floor at all, where its foot is, and how much floor it needs.
const grounded = (p) => p.kind === "person" || ((!!GEAR[p.kind] || p.kind === "support") && p.base !== "ceiling" && p.base !== "none");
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
  p.pose = "stand"; p.sat = 0; p.perch = false; p.lying = false;
  sfx("good-thunk", 0.9); sfx("low-bubble-pop", 0.6, 0.12, 0.7);
  award("tumble");
  tip("down", `${p.name} has gone over. Click them, or pick them up, and they stand again.`);
}
function getUp(p) {
  if (!p.down) return;
  p.down = false;
  if (p.lying) {
    // Out of bed: on their feet beside it, on the side they were nearer.
    const q = byId(p.sat), on = q && spotsOn(q, p);
    p.lying = false; p.sat = 0;
    if (on?.bed) {
      const t = rad(q.turn), c = Math.cos(t), s = Math.sin(t), me = on.spots.find((o) => o.i === (p.spot || 0)) || on.spots[0];
      const b = me.b >= (on.b0 + on.b1) / 2 ? on.b1 + 0.4 : on.b0 - 0.4, a = on.feet - 0.5, lx = on.f[0] * a + on.side[0] * b, ly = on.f[1] * a + on.side[1] * b;
      p.x = round(num(q.x + lx * c - ly * s, 0.2, state.room.w - 0.2, p.x)); p.y = round(num(q.y + lx * s + ly * c, 0.2, state.room.d - 0.2, p.y));
    }
    p.z = round(floorAt(p.x, p.y));
    bump(p, true);
  }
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
    // Solved exactly, so that the eyes land on the lines: tilting moves a point off to one side along a curve, and
    // taking the two angles one at a time left it a little off them, more so on a wide lens or a steep tilt.
    const f = looksLike(p), cx = col * 6, cy = row * 3.375, far = Math.hypot(cx, cy, f), up = Math.hypot(cy, f);
    const lean = Math.asin(Math.max(-1, Math.min(1, to.y / Math.hypot(to.y, flatly) * far / up))) - Math.atan2(cy, f);
    tilt = lean;
    turn -= Math.atan2(cx, f * Math.cos(lean) - cy * Math.sin(lean));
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
// What a camera or light is offered to lock on to: people first, then the few things you would really film.
// Walls, rugs, shelves, plants, stands, lights, other cameras and ornaments are left out. Anything can still be picked from "Something else".
const NOT_A_SUBJECT = /wall|stage|riser|platform|backdrop|floor|ceiling|pillar|beam|step/i;
// A room can say which pieces are its main ones (`main` on a piece): then only those are offered. Otherwise it is people, TVs and loose things.
const lockable = (q) => state.pieces.some((x) => x.main) ? q.main === true : q.kind === "person" || q.kind === "tv" || (q.kind === "block" && !NOT_A_SUBJECT.test(q.name || "") && Math.max(q.w, q.d, q.h) <= 3);
const canPoint = (p) => !!GEAR[p.kind] || p.kind === "person" || !!micSet(p);
const doing = new Map();
function follow() {
  onStage();
  seated();
  reseat();
  fixedStrips();
  for (const p of state.pieces) { if (!p.at) continue; if (GEAR[p.kind]) aimAt(p); else if (p.kind === "person") faceAt(p); }
  // What each person is doing goes by what they stand or sit at.
  doing.clear(); for (const p of state.pieces) if (p.kind === "person") doing.set(p.id, actOf(p, state.pieces));
}

const ray = new THREE.Raycaster();
// Where a light's beam lands: on what it is pointed at, or the first thing, wall or floor in its way.
function landsAt(p) { return lensAt(p).addScaledVector(facing(p), Math.min(reads(p).far, 30)); }
// Turn a light so that it shines on a spot in the room.
function shineOn(p, spot) {
  const to = spot.clone().sub(lensAt(p)), flatly = Math.hypot(to.x, to.z);
  p.at = 0;
  if (flatly > 0.05) p.turn = round((deg(Math.atan2(-to.x, to.z)) + 360) % 360);
  p.tilt = round(num(deg(Math.atan2(to.y, flatly)), -90, 60, 0));
}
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
// The soft look (smooth shading, soft shadows, a smoothed picture) is gone for good: it blurred the 16-bit picture.
// The rounder furniture it came with stays.
const easy = () => false;
const curved = (p) => !p.file && rounds(p.kind);   // drawn rounded, not from the kit
let shade = true;   // the shadows need drawing again

function start3d() {
  const view = $("view");
  let renderer;
  try { renderer = new THREE.WebGLRenderer({ antialias: easy() }); }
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
  soften(easy(), three, renderer);
  // Light that tells the truth, for planning real lighting: it fades smoothly across a surface and falls right off on the
  // side facing away, and soft lights throw soft shadows. The picture itself stays crisp: nothing is smoothed as it is scaled up.
  ramp.image.data.set([56, 160, 255]); ramp.minFilter = ramp.magFilter = THREE.LinearFilter; ramp.needsUpdate = true;
  sun.shadow.radius = 3;
  renderer.domElement.style.imageRendering = smooth() ? "auto" : ""; BITS.on = drawn !== "off";
  for (const b of $("looks").querySelectorAll("button")) { b.setAttribute("aria-pressed", String(b.dataset.look === drawn)); b.addEventListener("click", () => { setLook(b.dataset.look); sfx("soft-tap", 0.5); }); }
  lights();
  new ResizeObserver(size).observe(view);
  size();
  let lastDrawn = 0;
  renderer.setAnimationLoop((now) => {
    if (SHOOT) { if (now - lastDrawn < 45) return; lastDrawn = now; }   // it shares the machine with the real cameras' pictures
    cast(now); crowdFrame();
    glide(now);
    boxShow(now); pinFrame(now);
    if (keepUp(now)) size();
    pad(now);
    for (const p of state.pieces) {
      const g = three.nodes.get(p.id);
      if (!g) continue;
      // Pieces pop in: each waits for its turn, then lands a little big and settles.
      const age = now - p.born, seen = age >= 0 && !g.userData.away, s = age < 180 ? 1 + 0.22 * (1 - Math.max(age, 0) / 180) : 1;
      if (g.visible !== seen) { g.visible = seen; shade = true; }
      if (g.scale.x !== s) { g.scale.setScalar(s); shade = true; }
      if (p.kind === "person") puppet(g, p, now);
    }
    run(now); driven(now);
    if (three.box) three.box.update();
    for (const b of three.boxes || []) b.update();
    
    const back = state.check ? whitened() : null;
    if (!pinOn) { paint(); if (!(SHOOT && state.view === "cam")) sixteen(three.renderer, state.check || 0); }
    back?.();
    labels();
    if (SHOOT) hook.after?.();
  });
  drag(renderer.domElement);
  loadModels();
  loadKit();
  if (!SHOOT) { loadSounds(); loadMusic(); badges(); level(); }
  // Everybody is the one mannequin now, so the little dummy's model is never fetched.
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
  roomLit(k);
  const { w, d, h } = state.room, c = three.sun.shadow.camera, far = Math.hypot(w, d) / 2 + 1;
  three.sun.target.position.set(w / 2, 0, d / 2);
  three.sun.position.set(w / 2 + 3, 12, d / 2 + 4);
  Object.assign(c, { left: -far, right: far, top: far, bottom: -far, near: 1, far: 12 + h + 8 });
  c.updateProjectionMatrix();
  three.sun.castShadow = $("shadows").checked;
  shade = true;
}
// The room's own lights start off, as on a real shoot. So that an empty room isn't black, there is a plain working light
// while nothing in the room is switched on: it fades out as the first light or lamp comes on. With lights on, the room
// view alone is lifted a touch, to find things by; what a camera or a light sees is never lifted.
let work = 1;
const anyLit = () => state.pieces.some((p) => (switches(p) && p.on) || ledLit(p));
function roomLit(k) { three.hemi.intensity = 1.05 * (0.035 + 0.965 * k * k); three.sun.intensity = 2.0 * k * k; }

// Drawn with few pixels and scaled up without smoothing, for the 16-bit look.
// It is always on: there is no switch, and a slow machine gets bigger pixels, never smooth ones.
// For now there are four looks to flick between, to choose one: Chunky (2 px blocks), Fine (smaller blocks), Sharp (every
// pixel of the screen, drawn over-size and brought down so edges are smooth, same flat tones) and Off (no 16-bit effect).
// A block is a whole number of the screen's own pixels, so a display set to 125% or 150% doesn't get uneven ones.
// A slow machine no longer gets bigger pixels: that changed the look without saying so.
const LOOKS = ["chunky", "fine", "sharp", "off"];
let drawn = "chunky";   // Suhail, 31 Dec 03:47: "chunky looks the best". The others stay under Display for now.
try { const was = localStorage.getItem("room-builder/look-2"); if (LOOKS.includes(was)) drawn = was; } catch (e) { /* private window */ }
const smooth = () => drawn === "sharp" || drawn === "off";
const pixel = () => {
  const dpr = devicePixelRatio || 1;
  if (smooth()) return 1 / (dpr >= 2 ? dpr : Math.min(3, dpr * 2));
  return Math.max(1, Math.round((drawn === "chunky" ? 2 : 1.2) * dpr)) / dpr;
};
function setLook(to) {
  if (!LOOKS.includes(to)) return;
  drawn = to; BITS.on = to !== "off";
  try { localStorage.setItem("room-builder/look-2", to); } catch (e) { /* private window */ }
  for (const b of $("looks").querySelectorAll("button")) b.setAttribute("aria-pressed", String(b.dataset.look === to));
  if (three) { three.renderer.domElement.style.imageRendering = smooth() ? "auto" : ""; size(); }
}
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
  const shelves = view !== "cam" || state.view !== "cam" ? byId(dressing) : null;
  if (dressing && !shelves) undress();
  if (shelves && state.view !== "cam") {
    // Face on, a little from above, with room underneath for the tray of things to put on it.
    // Always from the side of it that faces into the room, whichever way round it stands.
    let [fx, fy] = roomSpot(shelves, 0, 1);
    fx -= shelves.x; fy -= shelves.y;
    if (fx * (w / 2 - shelves.x) + fy * (d / 2 - shelves.y) < 0) { fx = -fx; fy = -fy; }
    dressFrom = [fx, fy];
    const az = Math.atan2(fx, fy), n = Math.hypot(fx, fy) || 1;
    if (dressTop) {
      // A desk or a table, from straight above, the side you'd sit at nearest you. The tray takes the bottom of the screen.
      const half = Math.max(shelves.d / 2 + 0.55, (shelves.w / 2 + 0.5) / aspect) * 1.3, off = half * 0.22;
      EYE.want = { az, el: Math.PI / 2 - 0.02, y: shelves.z + shelves.h, half, dx: shelves.x - w / 2 + fx / n * off, dz: shelves.y - d / 2 + fy / n * off, cut: 1.3 };
    } else {
      // Face on, a little from above (more for something low, so that its top shows), with room underneath for the tray.
      const el = racks(shelves) ? 0.16 : 0.5, half = Math.max(shelves.h * 0.5 + 0.42, (shelves.w / 2 + 0.45) / aspect) * 1.12;
      EYE.want = { az, el, y: shelves.z + shelves.h / 2 - half * 0.2, half, dx: shelves.x - w / 2, dz: shelves.y - d / 2, cut: Math.hypot(shelves.w, shelves.d) / 2 + 0.45 };
    }
  }
  else if (view === "top") EYE.want = { az: 0, el: Math.PI / 2, y: 0, half: Math.max(d, w / aspect) / 2 * 1.12 };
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
const EYE = { az: null, el: 0, y: 0, half: 1, dx: 0, dz: 0, cut: 0, want: null, glide: false, at: 0 }, FAR_OFF = 73.5, STEEP = Math.atan2(42.4, 60);
const CALM = matchMedia("(prefers-reduced-motion: reduce)");
const shortWay = (to, from) => from + ((((to - from) % (Math.PI * 2)) + Math.PI * 3) % (Math.PI * 2) - Math.PI);
function arrive() {
  const t = EYE.want;
  EYE.az = shortWay(t.az, EYE.az ?? t.az); EYE.el = t.el; EYE.y = t.y; EYE.half = t.half; EYE.dx = t.dx || 0; EYE.dz = t.dz || 0; EYE.cut = t.cut || 0; EYE.glide = false;
}
function seeFrom() {
  const { w, d } = state.room, c = three.camera, v = $("view"), aspect = (v.clientWidth || 600) / (v.clientHeight || 400);
  const sa = Math.sin(EYE.az), ca = Math.cos(EYE.az), se = Math.sin(EYE.el), ce = Math.cos(EYE.el), mid = new THREE.Vector3(w / 2 + EYE.dx, EYE.y, d / 2 + EYE.dz);
  // Close on a set of shelves, whatever stands between it and you is cut away.
  c.near = EYE.cut ? FAR_OFF - EYE.cut : 0.1;
  c.up.set(-sa * se, ce, -ca * se);
  c.position.set(mid.x + sa * ce * FAR_OFF, mid.y + se * FAR_OFF, mid.z + ca * ce * FAR_OFF);
  // The view slides only as far as zooming in has cut off, so the room never leaves the screen.
  let half = EYE.half;
  // Zoomed out it slides too (Suhail, 1 Jan: "When you're zoomed out, you can't really move the room around"), but never right off the screen.
  const pan = state.pan, most = half * Math.max(0.85, 1 - 1 / state.zoom);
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
  EYE.az += (az - EYE.az) * k; EYE.el += (t.el - EYE.el) * k; EYE.y += (t.y - EYE.y) * k; EYE.half += (t.half - EYE.half) * k; EYE.dx += ((t.dx || 0) - EYE.dx) * k; EYE.dz += ((t.dz || 0) - EYE.dz) * k; if (!t.cut) EYE.cut = 0;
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
  cam: "This is the camera's shot. Move the camera with the arrow keys, or the buttons on the picture. Drag to aim it, scroll to change its lens. 1 to 9 cut between cameras. Esc goes back to the room.",
};
function setView(view, lamp = 0) {
  const quarter = Math.PI / 2;
  undress();
  state.lamp = view === "cam" ? lamp : 0; if (lamp) state.lampZoom = 1;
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
  $("view-says").textContent = state.view === "front" ? `From the ${SIDES[state.side]}. ${HINTS.front}` : state.view === "cam" && state.lamp ? "This is what the light shines on. Drag to aim it, scroll to look closer, and click a person to aim it at them. Move it with the arrow keys. Esc goes back to the room." : HINTS[state.view];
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
  const p = chosen();
  if (state.view === "cam") setView(state.back); else setView("cam", p && p.kind === "light" ? p.id : 0);
}
// Cut to the nth camera, as a vision mixer would.
function cut(n) {
  const c = cameras()[n];
  if (!c) return;
  const was = state.live;
  state.lamp = 0;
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
  const files = [...new Set(Object.values(KINDS).map((k) => k[1]).filter(Boolean))].filter((f) => !f.startsWith("prize-"));
  let left = files.length;
  const done = () => { if (--left === 0) { draw(); shelf(); prizeModels(); } };
  for (const f of files) loadModel(f, done);
}
const asked = new Set();
function loadModel(f, done) {
  if (asked.has(f)) return; asked.add(f);
  const loader = new GLTFLoader();
  {
    // A prize is a model with a picture on it, kept as a file of its own beside it: a picture inside the model would have
    // to be read through a blob: address, which Studio's rules refuse.
    loader.load(f.startsWith("prize-") ? `models/${f}.gltf` : `models/${f}.glb`, (g) => {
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
// Models of the real kit, when there are any: kit/joints.json lists them by product id (see kit/README.md).
// Each is drawn in place of the shape made in code as soon as it has loaded. With no list, nothing changes.
const KIT_MATS = new Set();
async function loadKit() {
  let list = null;
  try { const r = await fetch(asset("kit/joints.json")); if (r.ok) list = await r.json(); } catch (e) { /* no models yet */ }
  if (!list || typeof list !== "object") return;
  const keyOf = new Map(Object.entries(HIRE).map(([k, v]) => [String(v[3]), k])), loader = new GLTFLoader(), pictures = new THREE.TextureLoader();
  await Promise.all(Object.entries(list).map(async ([id, it]) => {
    const key = keyOf.get(id);
    if (!key || !it || !/^[a-z0-9-]+\.glb$/.test(it.file || "")) return;
    try {
      const g = await loader.loadAsync(asset(`kit/${it.file}`)), map = it.picture && /^[a-z0-9-]+\.png$/.test(it.picture) ? await pictures.loadAsync(asset(`kit/${it.picture}`)) : null;
      if (map) { map.flipY = false; map.colorSpace = THREE.SRGBColorSpace; map.magFilter = THREE.NearestFilter; }
      const dressed = (scene) => { scene.traverse((o) => { if (o.isMesh) { if (!o.geometry.attributes.normal) o.geometry.computeVertexNormals(); const tinted = !!o.geometry.attributes.color; o.material = new THREE.MeshToonMaterial({ color: map || tinted ? "#ffffff" : o.material.color, vertexColors: tinted, map, gradientMap: ramp }); } }); return scene; };
      dressed(g.scene);
      const cone = /^[a-z0-9-]+\.glb$/.test(it.reflector || "") ? dressed((await loader.loadAsync(asset(`kit/${it.reflector}`))).scene) : null;
      const carriage = /^[a-z0-9-]+\.glb$/.test(it.carriage || "") ? dressed((await loader.loadAsync(asset(`kit/${it.carriage}`))).scene) : null;
      KIT.set(key, { model: g.scene, joints: it.joints || {}, size: it.size, reflector: cone, carriage, part: it.part });
      for (const part of [g.scene, cone, carriage]) part?.traverse((o) => { if (o.isMesh) KIT_MATS.add(o.material); });
      if (key === "rs4") RIG_LIFT.real[key] = gimbalLift(key);
    } catch (e) { /* that one keeps its drawing */ }
  }));
  // Pieces and shelf cards made before their model arrived take its size now.
  state.pieces.forEach(sized);
  for (const list of Object.values(CASES)) for (const o of list) sized(Object.assign(o[2], { kind: "block" })), delete o[2].kind;
  if (KIT.size) { draw(); shelf(); }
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
  const cam = p.kind === "camera", all = !cam && ROUND[p.type], half = all ? Math.PI : Math.min(cam ? Math.atan(18 / looksLike(p)) : rad(p.spread / 2), 1.45);
  const m = new THREE.Mesh(new THREE.CircleGeometry(all ? 1.6 : cam ? 4 : 3, all ? 28 : 16, -Math.PI / 2 - half, half * 2),
    new THREE.MeshBasicMaterial({ color: cam ? "#8fd3ff" : p.colour, transparent: true, opacity: cam ? (p.id === state.live ? 0.34 : 0.2) : 0.09, depthWrite: false, side: THREE.DoubleSide, clippingPlanes: inside() }));
  m.rotation.x = -Math.PI / 2;
  m.position.y = 0.08 - p.z;
  m.raycast = () => {};
  m.layers.set(1);
  return m;
}

// In a room full of people, those who are only watching get a lighter body, or a crowd would slow the page down.
const extra = (p) => p.kind === "person" && !p.main && doing.get(p.id) === "crowd" && state.pieces.filter((q) => q.kind === "person").length > 10;
function person(p) {
  if (model()) {
    const root = dummy(p.colour);
    root.scale.setScalar(p.h);
    return root;
  }
  if (figure() === "toy") { const root = mannequin(p.colour, p.look, extra(p) ? 0.045 : undefined); root.scale.setScalar(p.h / 1.7); return root; }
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
  // The soft patch stays on the floor when a person is picked up, and is only for what stands on the floor.
  if (u.mark) { u.mark.visible = p.z < 0.02 && !p.hang && p.stand !== "ceiling" && p.mount !== "ceiling" && !p.down; u.mark.position.y = 0.006 - g.position.y; }
}
const near0 = (v, by = 0.004) => Math.abs(v) < by;
const pivot = new THREE.Vector3();
const LIFT = 0.35;   // how far off the floor a person in your hand is
// A person in your hand hangs from it and swings behind the way you carry them, then lands.
// The new mannequins move themselves: the room says where each one is, whether it is in your hand, sitting or down.
const DESKY = { desk: 1, "corner desk": 1, monitor: 1, keyboard: 1 };
const atDesk = (p) => { const t = rad(p.turn); return state.pieces.some((q) => DESKY[q.kind] && Math.hypot(q.x - p.x, q.y - p.y) < 1.1 && (q.x - p.x) * -Math.sin(t) + (q.y - p.y) * Math.cos(t) > 0.15); };
function crowdFrame() {
  crowdBegin(); nearby.cams = []; nearby.lights = [];
  for (const c of state.pieces) { if (c.kind === "camera") nearby.cams.push({ x: c.x, z: c.y, yaw: -rad(c.turn) }); else if (c.kind === "light" && c.base !== "ceiling" && c.base !== "none") nearby.lights.push({ x: c.x, z: c.y }); }
}
function puppetToy(g, p, now) {
  const u = g.userData, up = state.held === p.id, body = u.body, toy = body.userData.toy;
  const dt = Math.min(0.05, Math.max(0.001, (now - (u.seen || now)) / 1000)); u.seen = now;
  u.lift ||= 0; u.off = 0; u.rise = 0; u.slipX ||= 0; u.slipY ||= 0; if (u.fall === undefined) u.fall = p.down ? 1 : 0;
  const ease = (from, to, rate) => (near0(to - from) ? to : from + (to - from) * Math.min(1, dt * rate));
  u.lift = ease(u.lift, up ? LIFT : 0, 14); u.slipX = ease(u.slipX, 0, 6); u.slipY = ease(u.slipY, 0, 6);
  const t = rad(p.turn); body.position.set(0, 0, 0); body.quaternion.identity();
  u.fall = ease(u.fall, p.down && !up ? 1 : 0, p.down ? 9 : 7);
  if (u.fall > 0.002) {
    const f = rad(p.fall), dx = Math.cos(f), dz = Math.sin(f), lx = dx * Math.cos(t) + dz * Math.sin(t), lz = -dx * Math.sin(t) + dz * Math.cos(t), over = Math.PI / 2 * (1 - (1 - u.fall) ** 2);
    body.quaternion.setFromAxisAngle(pivot.set(lz, 0, -lx).normalize(), over); body.position.set(0, 0.08 * p.h * Math.sin(over), 0);
  }
  stand(g, p);
  toy.auto = $("alive").checked;
  u.job = driveToy(body, { x: p.x, z: p.y, yaw: -t, held: up, seat: sitting(p) ? p.seat / (p.h / 1.7) : null, desk: sitting(p) && atDesk(p), down: p.down && !up, act: up ? "" : doing.get(p.id) || "" }, dt);
  // Shadows are the dear part: while nobody holds or moves them, every third frame is enough for a breathing body.
  const moved = up || u.px !== p.x || u.py !== p.y || u.fall > 0.002 && u.fall < 0.998; u.px = p.x; u.py = p.y;
  u.tick = (u.tick || 0) + 1;
  if (moved || u.tick % 3 === 0) shade = true;
}
function puppet(g, p, now) {
  if (g.userData.body.userData.toy) return puppetToy(g, p, now);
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
  const b = three && three.nodes.get(p.id)?.userData.body; if (b?.userData.toy) return pokeToy(b, performance.now() / 1000);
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

// A thing to hire that has a model of its own: how big the room draws it, [w, d, h, scale]. Kit is drawn about twice
// life size so that it can be seen across a room; big things (a speaker, a sack truck) stay nearer their real size,
// and the tiniest (a memory card) are never under 16 cm.
function kitBox(key) {
  const k = KIT.get(key), z = k?.size;
  if (!k?.model || !Array.isArray(z) || !z.every((v) => v > 0)) return null;
  const big = Math.max(...z), s = Math.max(0.16 / big, big <= 0.3 ? KIT_SCALE : big >= 0.6 ? 1.15 : KIT_SCALE - (KIT_SCALE - 1.15) * (big - 0.3) / 0.3);
  return [z[0] * s, z[2] * s, z[1] * s, s].map((v) => Math.round(v * 1000) / 1000);
}
// Such a piece takes its model's size, so that it sits on a shelf and stacks as what it is, not as a grey case.
function sized(p) { const b = p.kind === "block" && p.hire && kitBox(p.hire); if (b) [p.w, p.d, p.h] = b; return p; }
// ---------- mics ----------
// A wireless set is one thing to hire with two mics in it (Suhail, 31 Dec: "A set comes with 2, like the DJI mics and the
// Holylands"; the shop's listings say 2 transmitters and 1 receiver for all four). The set sits in the room as its case.
// Each mic that is out is saved on what wears it as `mic` (the set's piece id); a camera with its receiver has `rx`.
const micSet = (p) => (p && p.kind === "block" && MIC_SETS[p.hire]) || "";
const micsOut = (set) => state.pieces.filter((q) => q.mic === set.id);
const takesMic = (set, q) => (micSet(set) === "clip" ? q.kind === "person" || q.kind === "camera" : q.kind === "camera" || (q.kind === "support" && q.base === "boom"));
// A rig built with a mic on top brings the mic's set into the room beside it, with the mic already on the camera.
function topMic(p) {
  const k = p.topMic;
  delete p.topMic;
  if (!k || !HIRE[k] || byId(p.mic)) return;
  const m = adopt(piece("block", { hire: k, x: Math.min(state.room.w - 0.2, p.x + 0.35), y: Math.min(state.room.d - 0.2, p.y + 0.35), name: fresh("block", HIRE[k][0]) }));
  state.pieces.push(m); p.mic = m.id;
}
function clipMic(set, q) {
  const kind = micSet(set), rx = kind === "clip" && q.kind === "camera", what = kind === "clip" ? "mic" : "shotgun mic";
  if (rx) {
    if (q.rx === set.id) { q.rx = 0; tell(`${set.name}'s receiver is off ${q.name}.`, 3500); }
    else { for (const o of state.pieces) if (o.rx === set.id) o.rx = 0; q.rx = set.id; tell(`${set.name}'s receiver is on ${q.name}.`, 3500); }
  } else if (q.mic === set.id) { q.mic = 0; tell(`Took the ${what} off ${q.name}. ${2 - micsOut(set).length} of 2 free.`, 3500); }
  else if (micsOut(set).length >= 2) { tell(`Both of ${set.name}'s mics are in use. Click one to take it off first.`, 4500); sfx("soft-tap"); return; }
  else { q.mic = set.id; tell(`${kind === "clip" ? "Clipped a mic on" : "Put a shotgun mic on"} ${q.name}. ${micsOut(set).length} of 2 used.`, 3500); }
  sfx("finger-snap", 0.8); mark(); draw();
}
const MIC_DARK = new THREE.MeshToonMaterial({ color: "#23222c" }), MIC_RED = new THREE.MeshBasicMaterial({ color: "#ff4d4d" }), MIC_FUR = new THREE.MeshToonMaterial({ color: "#8d8a99" });
function shotgunOn(head, cam) {
  const m = new THREE.Group(), plain = (o) => { o.userData.plain = true; m.add(o); return o; };
  m.position.set(0, cam ? 0.2 : -0.06, cam ? 0.02 : 0.1);
  plain(new THREE.Mesh(new THREE.CylinderGeometry(0.022, 0.022, 0.34, 10), MIC_DARK)).rotation.x = Math.PI / 2;
  const fur = plain(new THREE.Mesh(new THREE.CylinderGeometry(0.036, 0.036, 0.2, 10), MIC_FUR)); fur.rotation.x = Math.PI / 2; fur.position.z = 0.09;
  plain(new THREE.Mesh(new THREE.BoxGeometry(0.03, cam ? 0.08 : 0.05, 0.05), MIC_DARK)).position.set(0, cam ? -0.06 : 0.035, -0.04);
  head.add(m);
}
function micOn(p, g) {
  const set = byId(p.mic), box = (w, h, d, m, x, y, z, to) => { const o = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), m); o.position.set(x, y, z); o.userData.plain = true; to.add(o); return o; };
  if (micSet(set)) {
    if (p.kind === "person") {
      // The mannequin's own clip point: on the chest, on the cloth, whatever they wear or do.
      const chest = g.userData.clip;
      if (chest) { const m = new THREE.Group(); box(0.05, 0.07, 0.03, MIC_DARK, 0, 0, 0.015, m); box(0.016, 0.016, 0.008, MIC_RED, 0, 0.016, 0.034, m); chest.add(m); }
    } else if (g.userData.head) {
      // A shotgun mic: on top of the camera, or on the end of the boom, looking the way it looks.
      shotgunOn(g.userData.head, p.kind === "camera");
    }
  }
  if (p.kind === "camera" && micSet(byId(p.rx)) && g.userData.head) { const m = new THREE.Group(); m.position.set(-0.07, 0.15, -0.04); box(0.06, 0.075, 0.035, MIC_DARK, 0, 0, 0, m); box(0.03, 0.02, 0.004, MIC_RED, 0, 0.012, 0.02, m); g.userData.head.add(m); }
  return g;
}
// An area: a see-through patch in its colour with a line round it, for the room view only (layer 1), and an unseen
// sheet that takes the clicks. Its name is written over it by sizes().
function areaShape(p) {
  const g = new THREE.Group(), c = new THREE.Color(p.colour), flatly = (m) => { m.rotation.x = -Math.PI / 2; m.position.y = 0.03; m.userData.plain = m.userData.glow = m.userData.area = true; g.add(m); return m; };
  flatly(new THREE.Mesh(new THREE.PlaneGeometry(p.w, p.d), new THREE.MeshBasicMaterial({ visible: false })));
  const tint = flatly(new THREE.Mesh(new THREE.PlaneGeometry(p.w, p.d), new THREE.MeshBasicMaterial({ color: c, transparent: true, opacity: 0.34, depthWrite: false })));
  tint.layers.set(1); tint.raycast = () => {}; tint.renderOrder = 1;
  for (const inset of [0, 0.04]) {
    const w = p.w / 2 - inset, d = p.d / 2 - inset, line = flatly(new THREE.LineLoop(new THREE.BufferGeometry().setFromPoints([[-w, -d], [w, -d], [w, d], [-w, d]].map(([x, y]) => new THREE.Vector3(x, y, 0))), new THREE.LineBasicMaterial({ color: c })));
    line.layers.set(1); line.raycast = () => {}; line.renderOrder = 2;
  }
  return g;
}
function shape(p) { return p.mic || p.rx ? micOn(p, shapeBare(p)) : shapeBare(p); }
function shapeBare(p) {
  if (p.kind === "person") return person(p);
  if (p.kind === "block" && p.hire && kitBox(p.hire)) {
    const m = KIT.get(p.hire).model.clone(true), fit = new THREE.Group();
    m.traverse((o) => { o.userData.plain = true; });
    const box = new THREE.Box3().setFromObject(m), c = box.getCenter(new THREE.Vector3());
    m.position.set(-c.x, -box.min.y, -c.z);
    fit.add(m); fit.scale.setScalar(kitBox(p.hire)[3]);
    fit.userData.kit = true; fit.userData.big = kitBox(p.hire)[3];
    return fit;
  }
  if (GEAR[p.kind] || p.kind === "support") return gearShape(p, state.room.h - p.z, p.kind === "light" ? glow(p) : "");
  if (p.kind === "shelving") return shelving(p);
  if (p.kind === "area") return areaShape(p);
  if (p.kind === "pinball") return pinShape(p);
  if (p.kind === "led strip") return glowing(new THREE.Mesh(new THREE.BoxGeometry(p.w, p.h, p.d), new THREE.MeshBasicMaterial({ color: p.on ? shine(p.colour, p.power) : "#3a3848" })), 0, p.h / 2, 0);
  const file = p.file || KINDS[p.kind][1], round = curved(p);
  if (round || (file && models[file])) {
    const m = round ? rounded(p.kind, p.w, p.d, p.h, p) : models[file].clone(true);
    // The kit's rugs are the colour of its sofas, so a rug takes its own colour to stand apart from them.
    if (!p.file && p.kind.endsWith("rug")) m.traverse((o) => { if (o.isMesh) { o.material = o.material.clone(); o.material.color.lerp(new THREE.Color(p.colour), 0.75); } });
    if (p.file && p.paint) m.traverse((o) => {
      if (!o.isMesh) return;
      const c = o.material.color, hi = Math.max(c.r, c.g, c.b), lo = Math.min(c.r, c.g, c.b);
      if (hi - lo < 0.06 && hi < 0.6) { o.material = o.material.clone(); o.material.color.set(p.paint).multiplyScalar(hi < 0.04 ? 1 : 0.82); }
    });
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
// A lamp's shade glows when it is on and goes grey when it is off. Its light is warm, all round, and throws no shadow.
function lampGlow(p, g, body) {
  const top = p.kind === "floor lamp" ? 0.19 : 0.45, y = p.h * (1 - top * 0.55), r = Math.min(p.w, p.d) / 2;
  let shade = false;
  body.traverse((o) => {
    if (!o.isMesh || Array.isArray(o.material) || o.material.color?.getHexString() !== "fff0c9") return;
    shade = true; o.userData.glow = p.on;
    o.material = p.on ? new THREE.MeshBasicMaterial({ color: shine(p.glow, p.power), side: o.material.side }) : flat("#8c8778");
  });
  // A lamp drawn from the kit's model has no shade of ours to light, so it gets a small bulb.
  if (!shade && p.on) g.add(glowing(new THREE.Mesh(new THREE.SphereGeometry(r * 0.5, 10, 8), new THREE.MeshBasicMaterial({ color: shine(p.glow, p.power) })), 0, y, 0));
  if (lampShines(p)) { const l = new THREE.PointLight(p.glow, p.power / 100 * 0.45 * POWER, 6, 1.6); l.position.set(0, y, 0); g.add(l); }
}
const kit = (p) => !free(p) && !curved(p) && !!(p.file ? models[p.file] : models[KINDS[p.kind][1]]);
// Whether a piece's colour shows: a model from the kit keeps its own colours.
const tinted = (p) => p.kind === "light" || floored(p) || (p.kind === "person" && $("person").value !== "wooden") || (!free(p) && !kit(p) && !curved(p));

// Each piece gets materials of its own, so one piece can fade without the others.
function own(g) {
  const mats = new Map(), lines = [], hulls = [];
  const one = (m) => { if (!mats.has(m)) mats.set(m, { m: m.clone(), opacity: m.opacity, transparent: m.transparent }); return mats.get(m).m; };
  g.traverse((o) => {
    if (o.isLineSegments) lines.push(o);
    else if (o.userData.edge) hulls.push(o);   // the dark shell round a rounded part keeps the one material they all share
    else if (o.isMesh) o.material = Array.isArray(o.material) ? o.material.map(one) : one(o.material);
  });
  g.userData.mats = [...mats.values()];
  g.userData.lines = lines;
  g.userData.hulls = hulls;
}
// Everything about a piece that changes its shape. Where it stands and which way it faces are not part of it.
function shapeKey(p) {
  const a = [p.kind, p.w, p.d, p.h, p.file || "", p.colour, kit(p), easy(), p.corner, p.look && JSON.stringify(p.look), extra(p), p.kind === "block" && p.hire && KIT.has(p.hire) ? p.hire : "", micSet(byId(p.mic)) ? p.mic : 0, micSet(byId(p.rx)) ? p.rx : 0];
  if (p.kind === "person") a.push(...(model() ? ["dummy"] : [$("person").value, p.pose, p.seat]));
  if (p.kind === "shelving") a.push(p.shelves, p.cols, p.back, p.led, p.glow, p.power, ledShines(p));
  if (p.kind === "led strip") a.push(p.on, p.power, p.fixed ? p.side : "", ledShines(p));
  if (isLamp(p)) a.push(p.on, p.power, p.glow, lampShines(p));
  if (GEAR[p.kind]) a.push($("aims").checked, p.id === state.live, p.z, state.room.w, state.room.d);
  if (p.kind === "camera") a.push(p.lens, p.prompter, p.hire, p.glass, (p.range || []).join());
  if (p.kind === "light") a.push(p.hire, p.soft, p.type, p.spread, p.power, p.on, p.stand, p.reach, state.room.h, $("shadows").checked);
  if (p.base) a.push(KIT.size, p.baseKit, p.base, p.slider, p.gimbal, p.rail, p.reach, state.room.h);
  return a.join("|");
}
function build(p) {
  const g = new THREE.Group(), body = outlined(shape(p));
  g.add(body);
  g.userData.body = body;
  if (p.kind !== "window" && p.kind !== "door" && p.kind !== "led strip" && !floored(p)) { const wide = p.kind === "person" ? 0.42 : p.kind === "camera" || p.kind === "light" || p.kind === "support" ? 0.7 : 0; g.add(g.userData.mark = blot(wide || p.w, wide || p.d)); }
  g.userData.mine = !kit(p) && !body.userData.actor && !body.userData.kit;   // its shapes were made for it alone, so they go when it goes
  body.traverse((o) => { if (o.isMesh) { o.castShadow = p.kind !== "window" && !o.userData.glow; o.receiveShadow = !o.userData.glow; } });
  if (GEAR[p.kind]) {
    const head = g.userData.head = body.userData.head;
    g.userData.base = body.userData.base;
    g.userData.boom = body.userData.boom; g.userData.ride = body.userData.ride;
    if (p.kind === "light") {
      // A lamp mustn't cast the shadow of its own softbox.
      head.traverse((o) => { if (o.isMesh) o.castShadow = false; });
      if (p.on) lamp(p, head, $("shadows").checked && state.pieces.filter((q) => q.kind === "light" && q.on && !ROUND[q.type]).indexOf(p) < 6);
    }
    if ($("aims").checked && (p.kind === "camera" || p.on)) g.add(g.userData.reach = reach(p));
  } else if (p.kind === "person") { g.userData.rig = body.userData.rig; g.userData.actor = body.userData.actor; }
  else { if (isLamp(p)) lampGlow(p, g, body); own(g); g.userData.boom = body.userData.boom; if (ledShines(p)) ledLight(p, g); }
  if (p.kind === "pinball") pinInto(g, p);   // after own(): the machine keeps its own materials, which it repaints as it goes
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
    if (!g) return;
    // Close on a set of shelves, everything that stands in front of it steps out of the way.
    const q = dressing && byId(dressing);
    if (!g.userData.mats || p.kind === "person") {
      // A person can't go see-through, so they step right out.
      const away = !!q && !dressTop && i !== state.sel && (p.x - q.x) * dressFrom[0] + (p.y - q.y) * dressFrom[1] > -0.05;
      if (!!g.userData.away !== away) { g.userData.away = away; g.visible = !away; }
      return;
    }
    const on = q ? !dressTop && p !== q && i !== state.sel && p.rests !== q.id && p.fixed !== q.id && (p.x - q.x) * dressFrom[0] + (p.y - q.y) * dressFrom[1] > -0.05
      : near.length > 0 && i !== state.sel && p.z + p.h > 0.6 && against(p, near);
    if (g.userData.faded === on) return;
    g.userData.faded = on;
    for (const k of g.userData.mats) { k.m.transparent = on || k.transparent; k.m.needsUpdate = true; }
    veil(g, on && !three.solid);
  });
}
function veil(g, on) {
  for (const k of g.userData.mats) { k.m.opacity = on ? 0.14 : k.opacity; k.m.depthWrite = !on; }
  for (const l of g.userData.lines) l.material = on ? FAINT : INK;
  for (const l of g.userData.hulls || []) l.visible = !on;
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
const BACKED = { desk: 1, "corner desk": 1, table: 1, tv: 1, monitor: 1, bed: 1, sofa: 1, "corner sofa": 1, "tv unit": 1 };
const hostFor = (p) => state.pieces.filter((q) => q !== p && takesStrip(q) && over(q, p.x, p.y)).sort((a, b) => a.w * a.d - b.w * b.d)[0];
// `on` is the furniture under the pointer, and where: the strip goes over the shelf you point at.
function fixStrip(p, on = null) {
  const q = on?.q || hostFor(p);
  if (q) {
    const rows = rowsOf(q), news = p.fixed !== q.id, was = news ? -1 : rowAt(p, q, rows);
    if (!news && !on) return;
    p.fixed = q.id;
    if (news) p.side = BACKED[q.kind] ? "back" : "front";
    let i = on ? rows.findIndex((h) => q.z + h >= on.h - 0.02) : freeRow(q, p);
    if (i < 0) i = rows.length - 1;
    p.z = rowZ(p, q, rows[i]);
    if (i !== was) tell(`On the ${q.name.toLowerCase()}: ${rowSays(q, i, rows.length).toLowerCase()}. ${rows.length > 1 ? "The arrows beside it change the row. " : ""}Drag it away, or press Take it off, to free it.`, 4500);
    return;
  }
  const off = p.fixed;
  p.fixed = 0;
  const was = { x: p.x, y: p.y, turn: p.turn };
  toWall(p);
  if (Math.hypot(p.x - was.x, p.y - was.y) > 0.3) { Object.assign(p, was); if (off) p.z = 0; }
}
// Every fixed strip sits on its piece's edge, as long as that piece is wide. A strip whose piece has gone is free again.
// Shelves once had a glow of their own, set in their menu. Now LED strips are the one way to light furniture, so a glow
// from an older room becomes strips: one under each shelf, or one along the back.
function glowToStrips() {
  for (const q of state.pieces.filter((q) => q.kind === "shelving" && q.led && q.led !== "none")) {
    const rows = rowsOf(q);
    for (const i of q.led === "back" ? [rows.length - 1] : rows.map((_, i) => i)) {
      const p = adopt(piece("led strip", { name: fresh("led strip"), x: q.x, y: q.y, fixed: q.id, side: q.led === "back" ? "back" : "front", colour: q.glow, power: q.power }));
      p.z = rowZ(p, q, rows[i]); p.born = q.born;
      state.pieces.push(p);
    }
    q.led = "none";
  }
}
function fixedStrips() {
  glowToStrips();
  for (const p of state.pieces) {
    if (p.kind !== "led strip" || !p.fixed) continue;
    const q = byId(p.fixed);
    if (!q || q === p) { p.fixed = 0; p.z = 0; continue; }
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

// Furniture that lives against a wall (Suhail, 2 Jan): moved close to one, it turns to face into the room and sits flat
// against it. Turned by hand, it is left as the person put it.
const WALLY = new Set(["shelves", "shelving", "cabinet", "tv unit", "gorilla box", "pinball"]), byHand = new WeakSet();
function hugWall(p) {
  if (!WALLY.has(p.kind) || byHand.has(p) || p.rests || p.fixed || p.z > 0.02) return false;
  const { w, d } = state.room, o = state.room.outline || [[0, 0], [w, 0], [w, d], [0, d]];
  let best = null;
  o.forEach(([ax, ay], i) => {
    const [bx, by] = o[(i + 1) % o.length], len = Math.hypot(bx - ax, by - ay);
    if (len < Math.min(p.w, 0.6)) return;
    const ux = (bx - ax) / len, uy = (by - ay) / len, half = Math.min(p.w / 2, len / 2);
    const t = Math.min(Math.max((p.x - ax) * ux + (p.y - ay) * uy, half), len - half), x = ax + ux * t, y = ay + uy * t, far = Math.hypot(p.x - x, p.y - y);
    if (!best || far < best.far) best = { far, x, y, ux, uy };
  });
  if (!best || best.far > p.d / 2 + 0.35) return false;
  // Which way is into the room: the side of the wall that has floor.
  let nx = -best.uy, ny = best.ux;
  if (!inRoom(best.x + nx * 0.05, best.y + ny * 0.05)) { nx = -nx; ny = -ny; }
  const gap = p.d / 2 + 0.03;
  p.turn = ((Math.round(Math.atan2(-nx, ny) * 180 / Math.PI) % 360) + 360) % 360;
  p.x = round(best.x + nx * gap); p.y = round(best.y + ny * gap);
  return true;
}
function walls() {
  // Things go down in 10 cm steps by default (Suhail, 31 Dec), but squares that small would swim on the floor, so the
  // drawn ones stay half a metre: every fifth step.
  const { scene } = three, { w, d, h } = state.room, sq = square() && square() < 0.25 ? 0.5 : square(), key = JSON.stringify([state.room, sq]);
  if (key === three.roomKey) return;
  three.roomKey = key;
  lights();   // the overhead light's shadow covers the whole room, whatever its size
  for (const m of three.room) { scene.remove(m); m.geometry.dispose(); }
  // Drawn from the inside only, so the walls nearest you never hide the room.
  const wall = flat(WALL, { side: THREE.BackSide }), none = new THREE.MeshBasicMaterial({ visible: false }), lid = flat("#2c283d");
  // A room that isn't a plain box has an outline: its corners in order, seen from above.
  const outline = state.room.outline, plan = outline ? new THREE.Shape(outline.map(([x, y]) => new THREE.Vector2(x, y))) : null;
  // The floor is the squares themselves, in two tones, counted from the back left corner.
  const lightTile = new THREE.Color(state.room.floor || FLOOR), darkTile = lightTile.clone().multiplyScalar(0.72), tone = (c) => { const k = c.clone().convertLinearToSRGB(); return [Math.round(k.r * 255), Math.round(k.g * 255), Math.round(k.b * 255), 255]; };
  const tiles = new THREE.DataTexture(new Uint8Array([...tone(lightTile), ...tone(darkTile), ...tone(darkTile), ...tone(lightTile)]), 2, 2);
  tiles.colorSpace = THREE.SRGBColorSpace;
  tiles.wrapS = tiles.wrapT = THREE.RepeatWrapping;
  tiles.magFilter = tiles.minFilter = THREE.NearestFilter;
  if (sq && plan) tiles.repeat.set(1 / (2 * sq), 1 / (2 * sq));
  else if (sq) { tiles.repeat.set(w / (2 * sq), d / (2 * sq)); tiles.offset.y = Math.ceil(tiles.repeat.y) - tiles.repeat.y; }
  tiles.needsUpdate = true;
  const ground = sq ? flat("#ffffff", { map: tiles, side: THREE.DoubleSide }) : flat(state.room.floor ? `#${new THREE.Color(state.room.floor).multiplyScalar(0.85).getHexString()}` : "#57506b", { side: THREE.DoubleSide });
  // A wall in its own colour, or in stripes. It is seen from inside, which mirrors it, so the stripes go in backwards.
  const painted = (c) => {
    if (!c) return wall;
    if (typeof c === "string") return flat(c, { side: THREE.BackSide });
    const map = new THREE.DataTexture(new Uint8Array([...c].reverse().flatMap((k) => tone(new THREE.Color(k)))), c.length, 1);
    map.colorSpace = THREE.SRGBColorSpace; map.magFilter = map.minFilter = THREE.NearestFilter; map.needsUpdate = true;
    return flat("#ffffff", { map, side: THREE.BackSide });
  };
  const mine = state.room.walls || {};
  let box, floor, ceiling;
  if (plan) {
    // One upright panel for each wall, facing out like a box's sides, in the colour of the side it faces: back, left, right or front.
    const pos = [], nor = [], uv = [], geo = new THREE.BufferGeometry(), sides = ["back", "left", "right", "front"], mats = sides.map((k) => painted(mine[k]));
    let area = 0; outline.forEach(([x, y], i) => { const [nx, ny] = outline[(i + 1) % outline.length]; area += x * ny - nx * y; });
    outline.forEach((p, i) => {
      const q = outline[(i + 1) % outline.length], [a, b2] = area > 0 ? [q, p] : [p, q], ex = b2[0] - a[0], ey = b2[1] - a[1], len = Math.hypot(ex, ey) || 1, nx = -ey / len, nz = ex / len;
      pos.push(a[0], 0, a[1], b2[0], 0, b2[1], b2[0], h, b2[1], a[0], 0, a[1], b2[0], h, b2[1], a[0], h, a[1]);
      for (let k = 0; k < 6; k++) nor.push(nx, 0, nz);
      uv.push(0, 0, 1, 0, 1, 1, 0, 0, 1, 1, 0, 1);
      geo.addGroup(i * 6, 6, Math.abs(nz) >= Math.abs(nx) ? (nz < 0 ? 0 : 3) : nx < 0 ? 1 : 2);
    });
    geo.setAttribute("position", new THREE.Float32BufferAttribute(pos, 3)); geo.setAttribute("normal", new THREE.Float32BufferAttribute(nor, 3)); geo.setAttribute("uv", new THREE.Float32BufferAttribute(uv, 2));
    box = new THREE.Mesh(geo, mats);
    floor = new THREE.Mesh(new THREE.ShapeGeometry(plan), ground);
    floor.rotation.x = Math.PI / 2;
    // The ceiling faces down, so only a camera inside the room ever sees it.
    ceiling = new THREE.Mesh(new THREE.ShapeGeometry(plan), lid);
    ceiling.rotation.x = Math.PI / 2; ceiling.position.y = h;
  } else {
    box = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), [painted(mine.right), painted(mine.left), none, none, painted(mine.front), painted(mine.back)]);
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
      const s = slid(p), t = rad(p.turn), a = rad(p.along ?? p.turn), wx = Math.cos(a) * s, wz = Math.sin(a) * s;
      u.base.rotation.y = t - a;
      u.base.userData.carriage.position.x = s;
      const at = u.head || u.ride;
      if (at) { at.position.x = wx * Math.cos(t) + wz * Math.sin(t); at.position.z = -wx * Math.sin(t) + wz * Math.cos(t); }
      if (u.ride && at !== u.ride) { u.ride.position.x = at.position.x; u.ride.position.z = at.position.z; }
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
  if (dressing) tray();
}

// ---------- drawing a frame ----------

// The kit menu lies over the bottom of the room when it is open (Suhail, 1 Jan: menus are overlays you bring out). What sits
// along the bottom of the room, the row of cameras, the chosen piece's bar and the little picture, moves up clear of it.
function lift() { const s = $("shelf"); return document.body.classList.contains("no-shelf") || document.body.classList.contains("dressing") || !s ? 0 : s.offsetHeight + 8; }
// The small picture in the corner, and the camera's shot when you look through it, in the canvas's own pixels.
function rects() {
  const c = three.renderer.domElement, W = c.width, H = c.height, v = $("view"), sx = (v.clientWidth || W) / W, sy = (v.clientHeight || H) / H;
  const iw = Math.round(num(v.clientWidth * 0.3, 150, 380, 240) / sx), ih = Math.round(iw * 9 / 16), m = Math.round(10 / sx);
  const sw = Math.min(W, Math.round(H * 16 / 9)), sh = Math.min(H, Math.round(sw * 9 / 16));
  return { W, H, sx, sy, inset: { x: W - m - iw, y: m + Math.round(lift() / sy), w: iw, h: ih }, shot: { x: (W - sw) >> 1, y: (H - sh) >> 1, w: sw, h: sh } };
}
// Where something drawn over the room is, in the view's own pixels, and whether two of them touch.
const boxOf = (el) => { if (!el || el.hidden) return null; const a = el.getBoundingClientRect(), v = $("view").getBoundingClientRect(); return a.width ? { l: a.left - v.left, t: a.top - v.top, r: a.right - v.left, b: a.bottom - v.top } : null; };
const hits = (a, b, gap = 6) => !!a && !!b && a.l < b.r + gap && a.r > b.l - gap && a.t < b.b + gap && a.b > b.t - gap;
function place(el, r, k) {
  const s = r ? `left:${r.x * k.sx}px;bottom:${r.y * k.sy}px;width:${r.w * k.sx}px;height:${r.h * k.sy}px` : "";
  if (el.hidden !== !r) el.hidden = !r;
  if (r && el.dataset.at !== s) { el.dataset.at = s; el.style.cssText = s; }
}
function look(p) {
  const e = three.eye;
  e.fov = p.kind === "light" ? lampFov(p) : deg(2 * Math.atan(10.125 / looksLike(p)));   // a full-frame sensor, cropped to 16:9; a smaller one sees less
  e.position.copy(lensAt(p));
  if (p.kind === "light") e.position.addScaledVector(facing(p), 0.45);   // from just in front of the lamp, so its own front isn't in the way
  // By its turn and tilt, not by a point to look at: straight down has no "up" to go by, and the top of the
  // picture should stay the way the camera is turned.
  e.rotation.set(rad(p.tilt || 0), Math.PI - rad(p.turn), 0, "YXZ");
  e.updateProjectionMatrix();
}
// How far away the camera is focused, measured along the way it looks: on what it points at, or on what is ahead.
// The focus is pulled there over a moment, as an operator would.
const focus = { id: 0, at: 2, want: 2, read: -1e9 };
function focusOf(p, now) {
  if (now - focus.read > 200 || focus.id !== p.id) {
    const q = byId(p.at);
    focus.want = Math.max(0.3, q ? face(q).sub(lensAt(p)).dot(facing(p)) : reads(p).far);
    if (focus.id !== p.id) focus.at = focus.want;
    focus.id = p.id; focus.read = now;
  }
  focus.at += (focus.want - focus.at) * 0.15;
  return focus.at;
}
const softens = (p) => p.kind === "camera" && $("depth").checked && !OWN_LENS.includes(p.hire);
function focused(cam, r) {
  if (!softens(cam)) return false;
  const now = performance.now(), big = state.view === "cam";
  return shootWith(three.renderer, three.scene, three.eye, r, { mm: cam.lens, stop: cam.stop, metres: focusOf(cam, now) }, big ? now : undefined);
}
// Light check (Suhail, 31 Dec: "a mode where basically it really accentuates where your light's landing"): for one
// picture everything that takes light is painted white, so a dark sofa in bright light reads as well lit. Returns what
// puts the colours back. Things that are see-through, glow by themselves or carry their colours point by point keep them.
const WHITE = new THREE.Color("#ffffff");
// With "Chosen light only", every other light gives nothing for that picture (dimmed to nothing, not hidden, so no
// shader is rebuilt), to see what one light does by itself.
const soloing = () => { const c = state.check && state.solo ? chosen() : null; return c && switches(c) ? c : null; };
function whitened() {
  const was = new Map(), one = soloing(), own = one && three.nodes.get(one.id), dimmed = [];
  if (own) three.scene.traverse((o) => {
    if (!o.isLight || o === three.hemi || o === three.sun) return;
    let n = o; while (n && n !== own) n = n.parent;
    if (!n) { dimmed.push([o, o.intensity]); o.intensity = 0; }
  });
  three.scene.traverse((o) => {
    if (!o.isMesh) return;
    for (const m of Array.isArray(o.material) ? o.material : [o.material]) {
      if (!m || was.has(m) || !m.color || m.transparent || m.side === THREE.BackSide || !(m.isMeshToonMaterial || m.isMeshLambertMaterial || m.isMeshStandardMaterial || m.isMeshPhongMaterial)) continue;
      was.set(m, m.color.getHex()); m.color.copy(WHITE);
    }
  });
  return () => { for (const [m, c] of was) m.color.setHex(c); for (const [o, i] of dimmed) o.intensity = i; };
}
function checks() {
  for (const b of document.querySelectorAll("#checks button")) b.setAttribute("aria-pressed", String(Number(b.dataset.check) === (state.check || 0)));
  const key = $("check-key"), solo = $("check-solo");
  solo.hidden = !state.check; solo.setAttribute("aria-pressed", String(!!state.solo));
  key.hidden = !state.check; key.dataset.check = state.check || 0;
}
function paint() {
  const { renderer, scene, camera, eye, mini } = three, k = rects(), cam = onAir();
  if (state.view === "cam" && !cam) setView(state.back);
  if (shade) { renderer.shadowMap.needsUpdate = true; shade = false; }
  const want = anyLit() ? 0 : 1;
  if (Math.abs(want - work) > 0.004) { work += (want - work) * 0.1; shade = true; } else work = want;
  const pass = (c, r, room) => {
    solidly(!room);
    roomLit(soloing() ? 0 : Math.max(state.dim / 100, 0.78 * work, c.isOrthographicCamera && !state.check ? 0.2 : 0));
    // The dark line round rounded furniture: one block of the picture in the room, a centimetre through a lens.
    edge.value = c.isOrthographicCamera ? Math.min(0.06, Math.max(0.008, (c.top - c.bottom) / c.zoom / Math.max(1, $("view").clientHeight) * Math.max(1.5, pixel()))) : 0.012;
    // Loose kit is drawn bigger than life in the room so that it can be found, and black kit is lifted a little off the
    // dark floor. Through a camera or a light it is its true size and colour: a shot must not be planned on a lie.
    for (const g of three.nodes.values()) { const b = g.userData.body; if (b?.userData.kit) b.scale.setScalar(c.isOrthographicCamera ? b.userData.big : 1); }
    for (const m of KIT_MATS) m.emissive.set(c.isOrthographicCamera ? "#2c2a3e" : "#000000");
    renderer.setViewport(r.x, r.y, r.w, r.h); renderer.setScissor(r.x, r.y, r.w, r.h);
    // A camera doesn't see itself: its own body would fill the shot.
    const self = c === eye && cam && cam.kind === "camera" ? three.nodes.get(cam.id) : null, was = self?.visible;
    if (self) self.visible = false;
    if (!(c === eye && cam && focused(cam, r))) renderer.render(scene, c);
    if (self) self.visible = was;
  };
  renderer.setScissorTest(true);
  if (state.view === "cam" && cam) {
    renderer.setViewport(0, 0, k.W, k.H); renderer.setScissor(0, 0, k.W, k.H);
    renderer.setClearColor("#000000"); renderer.clear();
    look(cam); pass(eye, k.shot, false);
    pass(mini, k.inset, false);
    place($("shot"), k.shot, k); place($("finder"), k.inset, k);
    // Through a light, a ring marks the edge of its beam.
    const ring = $("shot-beam"), beam = cam.kind === "light" && !ROUND[cam.type] ? Math.tan(rad(cam.spread / 2)) / Math.tan(rad(lampFov(cam)) / 2) * 100 : 0;
    if (ring.hidden !== !beam) ring.hidden = !beam;
    if (beam && ring.dataset.d !== beam.toFixed(1)) { ring.dataset.d = beam.toFixed(1); ring.style.height = `${beam.toFixed(1)}%`; }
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
    const n = cameras().indexOf(cam) + 1, lamp = cam.kind === "light";
    $("finder-says").textContent = state.view === "cam" ? "The room. Click to go back." : `${n} · ${cam.name} · ${cam.lens} mm`;
    $("finder").title = state.view === "cam" ? "Back to the room" : `Click to look through ${cam.name}. Scroll here to zoom its lens.`;
    $("shot-says").textContent = lamp ? `${cam.name} · what this light shines on${ROUND[cam.type] ? "" : ` · the ring is the edge of its ${cam.spread}° beam`}` : `${n} · ${cam.name} · ${caption(cam)}`;
  }
  const says = $("p-says");
  if (!p || !GEAR[p.kind]) { says.textContent = ""; says.classList.remove("bad"); return; }
  const r = reads(p), way = r.block ? ` ${r.block} is in the way.` : "";
  says.classList.toggle("bad", !!r.block);
  if (p.kind === "camera") says.textContent = `${shot(p, r) ? `${shot(p, r)}. ` : ""}${metres(r.far)} to ${r.name}. The frame is ${metres(r.far * 36 / looksLike(p))} across there.${way}${softens(p) ? ` ${sharpSays(p, r.far)}` : ""}`;
  else if (!p.on) says.textContent = "Switched off.";
  else if (ROUND[p.type]) says.textContent = `Shines all round.${way}`;
  else says.textContent = `${metres(r.far)} to ${r.name}. Lights a patch about ${metres(2 * r.far * Math.tan(rad(p.spread / 2)))} wide there.${way}`;
}

function sharpSays(p, far) {
  const [a, b] = sharp(p.lens, p.stop, Math.max(0.3, far));
  return b === Infinity ? `In focus from ${a.toFixed(1)} m on.` : `In focus from ${a.toFixed(2)} to ${b.toFixed(2)} m.`;
}

// The room's width and depth, written on the two floor edges nearest you. Double-click one to type a new size.
const _edge = new THREE.Vector3();
function sizes() {
  cornersShow();
  for (const b of document.querySelectorAll("#locks-top [data-lock]")) { const on = $(b.dataset.lock).checked; if ((b.getAttribute("aria-pressed") === "true") !== on) b.setAttribute("aria-pressed", String(on)); }
  $("chips").classList.toggle("away", state.view === "cam" || !!dressing);
  const v = $("view"), hide = SHOOT || !three || state.view === "cam" || dressing || state.outline || state.shaping || !!state.carry, shaped = !!state.room.outline;
  // Each area's name, over its middle.
  const zones = $("zones"), areas = hide && !state.room.outline && !state.outline || SHOOT || state.view === "cam" || dressing ? [] : state.pieces.filter((p) => p.kind === "area");
  while (zones.children.length > areas.length) zones.lastChild.remove();
  while (zones.children.length < areas.length) zones.append(document.createElement("span"));
  areas.forEach((p, i) => {
    const e = zones.children[i]; _edge.set(p.x, 0.03, p.y).project(three.camera);
    if (e.textContent !== p.name) e.textContent = p.name;
    if (e.dataset.c !== p.colour) { e.dataset.c = p.colour; e.style.borderColor = p.colour; }
    e.style.transform = `translate(${Math.round((_edge.x + 1) / 2 * v.clientWidth)}px, ${Math.round((1 - _edge.y) / 2 * v.clientHeight)}px) translate(-50%, -50%)`;
  });
  // The room's sizes sit by the corner nearest you, one on each edge that meets there, and the height on the far corner's
  // upright. Each has a − and a +, and the side it changes lights up while the pointer is over it (Suhail, 1 Jan).
  const { w, d, h } = state.room, px = (x, y, z) => { _edge.set(x, y, z).project(three.camera); return [(_edge.x + 1) / 2 * v.clientWidth, (1 - _edge.y) / 2 * v.clientHeight]; };
  let near = null, far = null;
  if (!hide) for (const c of state.room.outline || [[0, 0], [w, 0], [w, d], [0, d]]) { const at = px(c[0], 0, c[1]); if (!near || at[1] > near.at[1]) near = { c, at }; if (!far || at[1] < far.at[1]) far = { c, at }; }
  const mid = hide ? null : px(w / 2, 0, d / 2);
  // A room with a shape of its own has too many walls for two numbers: one button there opens the shaper instead.
  const shaper = $("dim-s");
  if (hide || !shaped) shaper.hidden = true;
  else { const ox = near.at[0] - mid[0], oy = near.at[1] - mid[1], off = Math.hypot(ox, oy) || 1, x = near.at[0] + ox / off * 34, y = near.at[1] + oy / off * 34; shaper.hidden = x < 60 || y < 70 || x > v.clientWidth - 60 || y > v.clientHeight - 16; shaper.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px) translate(-50%, -50%)`; }
  for (const [id, key] of [["dim-w", "w"], ["dim-d", "d"], ["dim-h", "h"]]) {
    const b = $(id); if (!b) continue;
    if (hide || (shaped && key !== "h")) { b.hidden = true; continue; }
    let x, y, ends;
    if (key === "h") { ends = [[far.c[0], 0, far.c[1]], [far.c[0], h, far.c[1]]]; [x, y] = px(far.c[0], h * 0.5, far.c[1]); b.hidden = state.view === "top" || x < 60 || y < 70 || x > v.clientWidth - 60 || y > v.clientHeight - 20; }
    else {
      const [cx, cy] = near.c, along = 0.24;
      ends = key === "w" ? [[0, 0.02, cy], [w, 0.02, cy]] : [[cx, 0.02, 0], [cx, 0.02, d]];
      const at = key === "w" ? px(cx + (cx ? -1 : 1) * w * along, 0, cy) : px(cx, 0, cy + (cy ? -1 : 1) * d * along);
      // Pushed a little away from the middle of the floor, so it sits just outside the edge.
      const ox = at[0] - mid[0], oy = at[1] - mid[1], off = Math.hypot(ox, oy) || 1;
      x = at[0] + ox / off * 30; y = at[1] + oy / off * 30;
      b.hidden = Math.hypot(near.at[0] - far.at[0], near.at[1] - far.at[1]) < 8 || x < 60 || y < 70 || x > v.clientWidth - 60 || y > v.clientHeight - 16;
    }
    // Never on top of the chosen piece's bar, its settings, the row of cameras or the little picture: those come first.
    if (!b.hidden) { const vr = v.getBoundingClientRect(); for (const id of ["tools", "pulls", "cams", "shot"]) { const o = $(id); if (!o || o.hidden || !o.offsetParent) continue; const r = o.getBoundingClientRect(); if (x + vr.left > r.left - 70 && x + vr.left < r.right + 70 && y + vr.top > r.top - 22 && y + vr.top < r.bottom + 22) { b.hidden = true; break; } } }
    b.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px) translate(-50%, -50%)`;
    const val = b.querySelector(".val");
    if (!b.classList.contains("typing")) { const t = `${state.room[key]} m`; if (val.textContent !== t) val.textContent = t; }
    if (state.dimOver === key && !b.hidden) {
      if (!three.dimLine) { const l = new THREE.Line(new THREE.BufferGeometry().setFromPoints([new THREE.Vector3(), new THREE.Vector3()]), new THREE.LineBasicMaterial({ color: "#ffd93d", depthTest: false })); l.layers.set(1); l.renderOrder = 6; l.raycast = () => {}; l.frustumCulled = false; three.scene.add(l); three.dimLine = l; }
      const pos = three.dimLine.geometry.attributes.position; pos.setXYZ(0, ...ends[0]); pos.setXYZ(1, ...ends[1]); pos.needsUpdate = true;
    }
  }
  if (three?.dimLine) three.dimLine.visible = !hide && !!state.dimOver && !$(`dim-${state.dimOver}`)?.hidden;
}
function labels() {
  sizes();
  // Looking through a camera or a light, that one is the chosen piece, so its bar is in the same place there too.
  if (state.view === "cam" && !state.carry) { const air = onAir(); if (air && chosen() !== air) { state.sel = state.pieces.indexOf(air); state.more.clear(); info(); list(); } }
  const el = $("labels"), c = state.carry || (SHOOT && state.view === "cam") ? null : chosen(), tools = $("tools"), v = $("view");   // on a shoot, shoot.js has its own buttons for looking through
  if (state.aiming && (!c || c.id !== state.aiming)) stopAiming();
  if (tools.hidden !== !c) tools.hidden = !c;
  if (c) {
    // One place for every piece's buttons (Suhail, 31 Dec: "have them in one place whenever you click an item"): the
    // bottom middle of the room, above the row of cameras, and to the left of the camera's little picture if that is in the way.
    const tw = tools.offsetWidth || 240, shot = boxOf($("finder")), row = boxOf($("cams"));
    let tx = v.clientWidth / 2;
    if (shot && tx + tw / 2 > shot.l - 10) tx = shot.l - 10 - tw / 2;
    tx = Math.max(tw / 2 + 6, tx);
    const ty = v.clientHeight - 12 - lift() - (row && row.r > tx - tw / 2 - 6 ? row.b - row.t + 8 : 0);
    tools.style.left = `${tx}px`;
    tools.style.top = `${ty}px`;
    const many = picked(), several = many.length > 1;
    const stuck = fixed(c) || several, sit = c.down ? "Stand up" : sitting(c) ? "Stand" : "Sit";
    if ($("t-group").hidden !== !several) $("t-group").hidden = !several;
    if (several) { const says = sameGroup(many) ? "Ungroup" : "Group"; if ($("t-group").textContent !== says) $("t-group").textContent = says; }
    if ($("t-more").hidden !== fixed(c)) $("t-more").hidden = fixed(c);
    if ($("t-more").getAttribute("aria-pressed") !== String(state.adding)) $("t-more").setAttribute("aria-pressed", String(state.adding));
    if ($("t-edit").hidden !== several) $("t-edit").hidden = several;
    const noTurn = (fixed(c) || onWall(c) || (c.kind === "led strip" && c.fixed)) && !several;
    if ($("t-left").hidden !== noTurn) $("t-left").hidden = $("t-right").hidden = noTurn;
    if ($("t-at").hidden !== (!canPoint(c) || stuck)) $("t-at").hidden = !canPoint(c) || stuck;
    if ($("t-sit").hidden !== (c.kind !== "person" || several)) $("t-sit").hidden = c.kind !== "person" || several;
    if ($("t-wear").hidden !== (c.kind !== "person" || several || figure() !== "toy")) $("t-wear").hidden = c.kind !== "person" || several || figure() !== "toy";
    const frames = c.kind === "camera" && !!byId(c.at) && !stuck;
    if (state.adding && !c) state.adding = false;
    if ($("t-frame").hidden !== !frames) $("t-frame").hidden = !frames;
    if (frames && $("t-frame").getAttribute("aria-pressed") !== String(state.framing === c.id)) $("t-frame").setAttribute("aria-pressed", String(state.framing === c.id));
    if (canPoint(c)) {
      const q = byId(c.at), picking = state.aiming === c.id, says = micSet(c) ? (picking ? "Click who gets it…" : `Clip a mic on… (${2 - micsOut(c).length} of 2 free)`) : picking ? "Click a target…" : q ? `→ ${q.name}` : c.kind === "person" ? "Look at…" : "Point at…";
      if ($("t-at").textContent !== says) $("t-at").textContent = says;
      { const b = $("t-at"), tip = micSet(c) ? says : (b.dataset.tip ||= b.title); if (b.title !== tip) b.title = tip; }
      if ($("t-at").getAttribute("aria-pressed") !== String(picking || (!!q && !micSet(c)))) $("t-at").setAttribute("aria-pressed", String(picking || (!!q && !micSet(c))));
    }
    if (c.kind === "person" && $("t-sit").textContent !== sit) $("t-sit").textContent = sit;
    const sw = $("t-on"), swOff = !switches(c) || several, swSays = c.on ? "On" : "Off";
    if (sw.hidden !== swOff) sw.hidden = swOff;
    if (!swOff) { if (sw.textContent !== swSays) sw.textContent = swSays; if (sw.getAttribute("aria-pressed") !== String(!!c.on)) sw.setAttribute("aria-pressed", String(!!c.on)); }
    const held_ = c.kind !== "led strip" || !c.fixed || stuck;
    if ($("t-off").hidden !== held_) $("t-off").hidden = held_;
    const fills = !dressable(c) || several || dressing === c.id || state.view === "cam";
    if ($("t-dress").hidden !== fills) $("t-dress").hidden = fills;
    const plays = c.kind !== "pinball" || several || SHOOT || state.view === "cam";
    if ($("t-play").hidden !== plays) $("t-play").hidden = plays;
    if ($("t-rig").hidden !== (!GEAR[c.kind] || stuck)) $("t-rig").hidden = !GEAR[c.kind] || stuck;
    const slides = c.kind === "camera" && c.mount === "slider" && !several, running = state.runs.has(c.id);
    if ($("t-part").hidden !== (!slides || stuck)) $("t-part").hidden = !slides || stuck;
    if ($("t-run").hidden !== !slides) $("t-run").hidden = !slides;
    if (slides) {
      const part = state.turns === "head" ? "Turns camera" : "Turns slider", go = running ? "■ Stop" : "▶ Slide";
      if ($("t-part").textContent !== part) $("t-part").textContent = part;
      if ($("t-run").textContent !== go) { $("t-run").textContent = go; $("t-run").setAttribute("aria-pressed", String(running)); }
    }
    const sees = c.kind !== "light" || several;
    if ($("t-see").hidden !== sees) $("t-see").hidden = sees;
    // What is used less sits behind More, and More goes when there is nothing behind it.
    if (state.rest !== c.id) state.rest = 0;
    const rest = $("t-rest"), none = ![...rest.children].some((b) => !b.hidden);
    if ($("t-rest-open").hidden !== none) $("t-rest-open").hidden = none;
    if ($("t-set").getAttribute("aria-pressed") !== String(state.open === c.id)) $("t-set").setAttribute("aria-pressed", String(state.open === c.id));
    if (rest.hidden !== (none || !state.rest)) rest.hidden = none || !state.rest;
    if ($("t-rest-open").getAttribute("aria-pressed") !== String(!rest.hidden)) $("t-rest-open").setAttribute("aria-pressed", String(!rest.hidden));
    shiftTip(c);
    const called = several ? `${many.length} pieces` : c.name;
    if (!state.naming && $("t-name").textContent !== called) $("t-name").textContent = called;
  }
  handles(c); driving();
  who(c && state.aiming === c.id ? c : null, tools);
  const boom = c && onBoom(c) && !fixed(c) && state.view !== "front" ? c : null, handle = $("foot");
  if (handle.hidden !== !boom) handle.hidden = !boom;
  if (boom) {
    const f = footOf(boom), at = new THREE.Vector3(f.x, boom.z + 0.04, f.y).project(three.camera);
    handle.style.left = `${(at.x + 1) / 2 * v.clientWidth}px`;
    handle.style.top = `${(1 - at.y) / 2 * v.clientHeight}px`;
  }
  // A chosen light shows where it shines: a line from the lamp to a spot that can be dragged.
  // Cameras and lights are aimed the same way (Suhail, 31 Dec: "Maybe use a white circle and a line instead").
  const lit = c && ((c.kind === "light" && c.on !== false) || c.kind === "camera") && !fixed(c) && state.view !== "cam" && !state.aiming && !dressing ? c : null, spot = $("spot");
  if (spot.hidden !== !lit) spot.hidden = !lit;
  if (three.beam) three.beam.visible = !!lit;
  if (lit) {
    const now = performance.now();
    if (!three.land || three.land.id !== lit.id || now - three.land.at > 120 || spot.classList.contains("held")) three.land = { id: lit.id, at: now, to: landsAt(lit) };
    const from = lensAt(lit), to = three.land.to, what = lit.kind === "camera" ? "Drag to where the camera should point. Drop it on someone to follow them." : "Drag to where the light should shine. Drop it on someone to keep it on them.";
    if (spot.title !== what) { spot.title = what; spot.setAttribute("aria-label", lit.kind === "camera" ? "Where the camera points" : "Where the light shines"); }
    if (!three.beam) {
      three.beam = new THREE.Line(new THREE.BufferGeometry().setFromPoints([from, to]), new THREE.LineBasicMaterial({ color: "#ffffff", depthTest: false, transparent: true, opacity: 0.9 }));
      three.beam.renderOrder = 5; three.beam.layers.set(1); three.beam.raycast = () => {}; three.beam.frustumCulled = false;
      three.scene.add(three.beam);
    }
    three.beam.geometry.setFromPoints([from, to]);
    const on = to.clone().project(three.camera);
    spot.style.left = `${(on.x + 1) / 2 * v.clientWidth}px`;
    spot.style.top = `${(1 - on.y) / 2 * v.clientHeight}px`;
  }
  const show = ($("names").checked || !!state.aiming) && state.view !== "cam", at = new THREE.Vector3();
  if (!show) { if (el.firstChild) el.replaceChildren(); return; }
  while (el.children.length > state.pieces.length) el.lastChild.remove();
  state.pieces.forEach((p, i) => {
    const s = el.children[i] || el.appendChild(document.createElement("span"));
    if (s.textContent !== p.name) s.textContent = p.name;
    at.set(p.x, p.z + top(p) + 0.1, p.y).project(three.camera);
    s.style.display = at.z < 1 && p !== c && (!state.aiming || p.id === three.overId) ? "" : "none";
    s.classList.toggle("pick", !!state.aiming);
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
    // Above the piece's buttons where it fits, under them otherwise, and never over the little picture or the cameras' row.
    const top = parseFloat(tools.style.top) || 0, gh = grid.offsetHeight || 140, gw = grid.offsetWidth || 290, W = $("view").clientWidth, H = $("view").clientHeight;
    let above = top - 46 - gh > 4, gx = Math.max(gw / 2 + 6, Math.min(W - gw / 2 - 6, parseFloat(tools.style.left) || 0));
    if (!through && !above) for (const o of [boxOf($("finder")), boxOf($("cams"))]) if (hits({ l: gx - gw / 2, r: gx + gw / 2, t: top + 6, b: top + 6 + gh }, o)) { const l = o.l - gw / 2 - 10, rr = o.r + gw / 2 + 10; gx = l - gw / 2 > 6 ? l : rr + gw / 2 < W - 6 ? rr : gx; }
    grid.style.left = through ? `${W - 10}px` : `${gx}px`;
    grid.style.top = through ? "40px" : `${above ? top - 46 : Math.min(top + 6, H - gh - 6)}px`;
    grid.style.transform = through ? "translate(-100%,0)" : above ? "translate(-50%,-100%)" : "translate(-50%,0)";
  }
  if (box.hidden !== !p) box.hidden = !p;
  if (!p) { box.dataset.key = ""; return; }
  // A camera or light is mostly for a person. A person mostly looks at a camera, or at somebody else.
  const people = state.pieces.filter((q) => q !== p && ((q.kind === "person" && (p.kind === "person" || lockable(q) || q.id === p.at)) || (p.kind === "person" && q.kind === "camera"))).sort((a, b) => (a.kind === "camera" ? 0 : 1) - (b.kind === "camera" ? 0 : 1));
  const key = JSON.stringify([p.id, p.at, people.map((q) => [q.id, q.name])]);
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    // With a mouse there are no names to read: what can be picked lights up under the pointer. A finger can't hover, so it keeps the list.
    const kids = (matchMedia("(hover: none)").matches ? people : []).map((q) => {
      const b = document.createElement("button");
      b.type = "button"; b.textContent = q.name; b.dataset.id = q.id;
      b.setAttribute("aria-pressed", String(p.at === q.id));
      return b;
    });
    if (p.at) { const b = document.createElement("button"); b.type = "button"; b.className = "quiet"; b.dataset.id = 0; b.textContent = "Nobody"; kids.push(b); }
    const more = document.createElement("small");
    more.textContent = p.kind === "person" ? (people.length ? "or click anything else in the room, or the floor" : "Click anything in the room, or the floor") : people.length ? "or click the floor to turn that way" : "Click a person, or the floor to turn that way";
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
function locked_(q) {
  const says = $("shot-lock");
  says.textContent = `${state.lamp ? "Aimed at" : "Locked on"} ${q.name}`; says.hidden = false;
  clearTimeout(locked_.t); locked_.t = setTimeout(() => { says.hidden = true; }, 2200);
}
// The controller's Y, looking through a camera: the next person or thing to lock on to, then nobody.
function lockNext() {
  const c = onAir();
  if (!c || fixed(c)) return;
  const all = state.pieces.filter((q) => q !== c && lockable(q)).sort((a, b) => (a.kind === "person" ? 0 : 1) - (b.kind === "person" ? 0 : 1)), i = all.findIndex((q) => q.id === c.at), q = all[i + 1] || null;
  if (!all.length) return;
  pointed(c, q); if (q) locked_(q);
}
function pointed(p, q) {
  stopAiming();
  // On a shoot the real thing is aimed once and stays: it can't follow anyone by itself.
  if (SHOOT && q) { p.at = q.id; if (p.kind === "camera") aimAt(p); follow(); p.at = 0; mark(); draw(); return; }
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
  let zone = null;   // an area being dragged out on the floor: { p, x, y }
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
    let o = found?.object, p = null;
    if (o) { while (o.parent !== three.group) o = o.parent; p = byId(o.userData.id); }
    // An LED strip is thin, so close to it is near enough, unless something other than its own furniture is in front.
    const r = canvas.getBoundingClientRect(), mx = e.clientX - r.left, my = e.clientY - r.top, end = new THREE.Vector3();
    let best = null, least = e.pointerType === "touch" ? 16 : 8;
    for (const q of state.pieces) {
      if (q.kind !== "led strip" || fixed(q) || (p && p !== q && p.id !== q.fixed)) continue;
      const [a, b] = [-1, 1].map((k) => { const [x, y] = roomSpot(q, k * q.w / 2, 0); end.set(x, q.z + q.h / 2, y).project(three.camera); return [(end.x + 1) / 2 * r.width, (1 - end.y) / 2 * r.height]; });
      const dx = b[0] - a[0], dy = b[1] - a[1], t = Math.max(0, Math.min(1, ((mx - a[0]) * dx + (my - a[1]) * dy) / (dx * dx + dy * dy || 1))), far = Math.hypot(mx - a[0] - t * dx, my - a[1] - t * dy);
      if (far < least) { least = far; best = q; }
    }
    return best || p;
  };
  // Anything under the pointer that a camera or light could point at: locked furniture too, but not the rug you click the floor through.
  const target = (e, not) => {
    aim(e);
    const can = state.pieces.filter((p) => p !== not && (micSet(not) ? takesMic(not, p) : not?.kind === "person" ? !floored(p) : lockable(p) || p.id === not?.at)).map((p) => three.nodes.get(p.id)).filter((g) => g && g.visible && !g.userData.faded);
    const found = pick.intersectObjects(can, true).find((f) => f.object.isMesh);
    if (!found) return null;
    let o = found.object;
    while (o.parent !== three.group) o = o.parent;
    return byId(o.userData.id);
  };
  // The click that answers "Point at…": a piece to keep pointing at, or a spot on the floor to turn towards.
  // Looking through a camera, a click on a person (or a thing you would film) locks the camera on to them.
  const lockAt = (e) => {
    const c = onAir(), r = $("shot").getBoundingClientRect();
    if (!c || fixed(c) || !r.width || e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) return null;
    at.set((e.clientX - r.left) / r.width * 2 - 1, -(e.clientY - r.top) / r.height * 2 + 1);
    pick.setFromCamera(at, three.eye);
    const all = state.pieces.filter((q) => q !== c && !floored(q)).map((q) => three.nodes.get(q.id)).filter((g) => g && g.visible);
    const found = pick.intersectObjects(all, true).find((f) => f.object.isMesh);
    if (!found) return null;
    let o = found.object;
    while (o.parent !== three.group) o = o.parent;
    const q = byId(o.userData.id);
    return q && lockable(q) && q.id !== c.at ? q : null;
  };
  const lockOn = (e) => {
    const c = onAir(), q = lockAt(e);
    if (!q) return;
    hover(null);
    pointed(c, q); locked_(q);
  };
  const choose = (e) => {
    const p = byId(state.aiming);
    stopAiming();
    canvas.style.cursor = "";
    if (!p) return;
    const q = target(e, p);
    if (micSet(p)) { if (q) clipMic(p, q); else tell(""); return; }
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
    const spot = () => `${p.x},${p.y},${p.z},${p.fixed || p.rests || 0}`, was = spot(), strip = p.kind === "led strip", thing = puts(p) && !hung(p);
    const on = others.length ? null : strip ? pointedOn(p, pick, takesStrip) : thing ? pointedOn(p, pick, (q) => carries(q, p)) : null;
    const moved = () => { sfx("soft-keyboard-click", 0.3); follow(); pose(); info(); ring(p, !others.length); return true; };
    if (on) {
      // On the shelf or the top you point at. From then on it stays right under the pointer.
      const go = riders([p]);
      if (strip) { fixStrip(p, on); fixedStrips(); } else if (!seat(p, on)) { tip("tall-thing", `${p.name} is too tall for that shelf.`); return false; }
      if (held) held.dx = held.dy = 0;
      go();
      return was === spot() ? false : moved();
    }
    const { w, d } = state.room, ride = riders([p, ...others.map((o) => o.q)]);
    // With others in tow, the one in hand stops where the first of them would meet a wall, so they keep their places.
    const lo = (k) => Math.max(0, ...others.map((o) => -o[k])), hi = (k, most) => Math.min(most, ...others.map((o) => most - o[k]));
    // A tripod or stand stops at the furniture and slides along it. One that is already in some is let out.
    const kit = !SHOOT && (!!GEAR[p.kind] || p.kind === "support") && grounded(p) && !others.length, ox = p.x, oy = p.y, inIt = kit ? blocker(p) : null;
    const stuck = () => { const b = kit && blocker(p); return !!b && b !== inIt; };
    p.x = round(num(x, Math.min(lo("ox"), hi("ox", w)), Math.max(lo("ox"), hi("ox", w)), p.x)); p.y = round(num(y, Math.min(lo("oy"), hi("oy", d)), Math.max(lo("oy"), hi("oy", d)), p.y));
    snap(p);
    if (!others.length) hugWall(p);
    // A room that isn't a plain box: its walls stop things too, and a thing slides along them.
    if (state.room.outline && !onWall(p) && !p.rests && !p.fixed) {
      // Its middle and its four corners all have to be over the floor. Kit on thin legs and people go by their middle.
      const thin = free(p), t = rad(p.turn || 0), cs = Math.cos(t), sn = Math.sin(t), hw = Math.max(0, p.w / 2 - 0.03), hd = Math.max(0, p.d / 2 - 0.03);
      const fits = (x, y) => inRoom(x, y) && (thin || [[-hw, -hd], [hw, -hd], [hw, hd], [-hw, hd]].every(([a, b]) => inRoom(x + a * cs - b * sn, y + a * sn + b * cs)));
      if (!fits(p.x, p.y) && fits(ox, oy)) {
        const nx = p.x, ny = p.y;
        if (fits(nx, oy)) p.y = oy; else if (fits(ox, ny)) p.x = ox; else { p.x = ox; p.y = oy; }
      }
    }
    if (stuck()) {
      const ny = p.y;
      p.y = oy;
      if (stuck()) { p.x = ox; p.y = ny; if (stuck()) p.y = oy; }
    }
    for (const o of others) { o.q.x = round(num(p.x + o.ox, 0, w, o.q.x)); o.q.y = round(num(p.y + o.oy, 0, d, o.q.y)); }
    if (thing && !others.length) { ride(); rest(p); clearOf(p); }
    if (was === spot()) return false;
    if (!SHOOT) shove([p, ...others.map((o) => o.q)], [p, ...others.map((o) => o.q)]);
    if (!thing || others.length) { ride(); rest(p); for (const o of others) rest(o.q); }
    if (free(p)) { follow(); pose(); info(); ring(p, !others.length); return true; }
    return moved();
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
    const c = onAir(), per = deg(2 * Math.atan(18 / seesLike(c))) / ($("shot").clientWidth || 800);
    c.at = 0;
    c.turn = ((c.turn - dx * per) % 360 + 360) % 360;
    c.tilt = num(c.tilt + dy * per, -90, 60, c.tilt);
    pose(); info(); list();
  };
  // The lens keeps the part of a millimetre that a small scroll adds up to, so a trackpad zooms as gently as a wheel.
  let fine = { id: 0, mm: 0, at: 0 };
  const lens = (by) => {
    const c = onAir(), was = c.lens;
    // A light has no lens: scrolling only brings its view closer, the beam stays as it is.
    if (c.kind === "light") { state.lampZoom = Math.min(5, Math.max(1, (state.lampZoom || 1) * by)); draw(); return; }
    if (fine.id !== c.id || Math.round(fine.mm) !== c.lens) fine = { id: c.id, mm: c.lens };
    fine.mm = num(fine.mm * by, zoomOf(c)[0], zoomOf(c)[1], c.lens);
    setLens(c, fine.mm);
    if (c.glass) fine.mm = Math.min(GLASS[c.glass][1] + 0.4, Math.max(GLASS[c.glass][0] - 0.4, fine.mm));
    if (c.lens === was) return;
    draw();
    clearTimeout(wheeled); wheeled = setTimeout(mark, 500);
  };
  const two = () => { const [a, b] = [...fingers.values()]; return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; };
  // The spot where a chosen light lands: drag it to where the light should shine.
  const spot = $("spot");
  let shining = null;   // { id, moved, on }
  spot.addEventListener("pointerdown", (e) => {
    const p = chosen();
    if (!p || !GEAR[p.kind] || fixed(p)) return;
    e.preventDefault();
    spot.setPointerCapture(e.pointerId);
    spot.classList.add("held");
    shining = { id: p.id, moved: false, on: 0 };
  });
  spot.addEventListener("pointermove", (e) => {
    const p = shining && byId(shining.id);
    if (!p) return;
    aim(e);
    // The first thing under the pointer, or where the pointer's line leaves the room: a wall or the floor.
    const { w, d, h } = state.room, o = pick.ray.origin, v = pick.ray.direction;
    let out = Infinity;
    for (const [from, by, hi] of [[o.x, v.x, w], [o.y, v.y, h], [o.z, v.z, d]]) { const t = by > 1e-6 ? (hi - from) / by : by < -1e-6 ? -from / by : Infinity; if (t > 0 && t < out) out = t; }
    const can = [...three.nodes.values()].filter((g) => g.userData.id !== p.id && g.visible && !g.userData.faded);
    const f = pick.intersectObjects(can, true).find((f) => f.object.isMesh);
    const to = new THREE.Vector3();
    shining.on = 0;
    if (f && f.distance < out) {
      to.copy(f.point);
      let n = f.object; while (n.parent !== three.group) n = n.parent;
      const q = byId(n.userData.id);
      if (q && lockable(q)) { shining.on = q.id; to.copy(face(q)); }
    } else if (out < Infinity) pick.ray.at(out, to); else return;
    shineOn(p, to); hover(byId(shining.on));
    if (!shining.moved) { shining.moved = true; sfx("soft-tap", 0.6); }
    follow(); pose(); info(); list();
  });
  const spotDown = () => {
    if (!shining) return;
    const p = byId(shining.id), q = byId(shining.on), moved = shining.moved;
    shining = null;
    spot.classList.remove("held"); hover(null);
    if (!moved || !p) return;
    // On a shoot the real camera or light is aimed once: it can't follow anyone by itself, so the model doesn't either.
    if (q && SHOOT) { p.at = q.id; if (p.kind === "camera") aimAt(p); follow(); p.at = 0; }
    else if (q) { p.at = q.id; if (p.kind === "camera") aimAt(p); tell(p.kind === "camera" ? `${p.name} keeps pointing at ${q.name}.` : `${p.name} keeps shining on ${q.name}.`); }
    sfx("book-put-down", 0.7); follow(); mark(); draw();
  };
  spot.addEventListener("pointerup", spotDown);
  spot.addEventListener("pointercancel", spotDown);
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
    // A finger or pen whose lifting was never heard must not turn the mouse's next press into a pinch, which moves nothing.
    if (e.pointerType === "mouse") fingers.clear();
    fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    canvas.setPointerCapture(e.pointerId);
    if (fingers.size === 2) { if (held) { held = null; state.held = state.hand = 0; ring(null); } grab = null; pinch = two(); return; }
    if (state.view === "cam") { grab = { x: e.clientX, y: e.clientY, moved: false, mode: "work" }; return; }
    if (e.button === 1 || e.button === 2) { grab = { x: e.clientX, y: e.clientY, moved: true, mode: "slide" }; return; }
    if (state.aiming) { choose(e); return; }
    if (state.marking) {
      const h = aim(e); if (!h) return;
      const p = adopt(piece("area", { x: round(h.x), y: round(h.z), w: 0.1, d: 0.1, name: fresh("area") }));
      state.pieces.push(p); state.sel = state.pieces.length - 1; state.more.clear();
      zone = { p, x: h.x, y: h.z }; draw(); return;
    }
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
    if (zone) {
      const h = aim(e); if (!h) return;
      const { w, d } = state.room, x = num(h.x, 0, w, zone.x), y = num(h.z, 0, d, zone.y), p = zone.p;
      p.turn = 0; p.w = round(Math.max(0.1, Math.abs(x - zone.x))); p.d = round(Math.max(0.1, Math.abs(y - zone.y))); p.x = round((x + zone.x) / 2); p.y = round((y + zone.y) / 2);
      draw(); return;
    }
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
    if (state.view === "cam" && !grab && !state.aiming && !fingers.size) hover(lockAt(e), true);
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
    if (zone) {
      const p = zone.p; zone = null; marking(false);
      // A click with no drag gives an area of the usual size, there.
      if (p.w < 0.3 || p.d < 0.3) { p.w = 2.5; p.d = 2; }
      sfx("book-put-down"); mark(); draw();
      tell(`${p.name} is marked. Type a name for it, and pick its colour under Room.`, 5000);
      setTimeout(rename, 60);
      return;
    }
    if (grab) {
      // A click on the empty floor, with no drag, lets go of the chosen piece.
      if (grab.mode === "work") { if (grab.moved) mark(); else lockOn(e); }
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
      if (moved) { for (const o of others) { settle(o.q, true); bump(o.q, true); } settle(p); bump(p); if (!others.length) snapOn(p); sfx(p.kind === "person" ? (sitting(p) ? "good-thunk" : "low-bubble-pop") : free(p) ? "soft-tap" : "book-put-down", 0.8); mark(); draw(); }
      else if (p.kind === "person") { if (p.down) getUp(p); else wave(p); }
    }
  };
  canvas.addEventListener("pointerup", letGo);
  canvas.addEventListener("pointercancel", letGo);
  canvas.addEventListener("lostpointercapture", (e) => { if (fingers.has(e.pointerId)) letGo(e); });
  // The middle button slides the view: it must not start the browser's own scrolling instead.
  canvas.addEventListener("mousedown", (e) => { if (e.button === 1) e.preventDefault(); });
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
  if (now && pinOn) pinLeave();   // nothing is heard in a take, the machine included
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
  ["screen-saver", "Screen Saver", "Kevin MacLeod"], ["study-and-relax", "Study and Relax", "Kevin MacLeod"], ["summer-memories", "Summer Memories"], ["where-time-stands-still", "Where Time Stands Still"], ["where-was-i", "Where Was I"],
  ["ambient-arp-pad", "Ambient Arp Pad"], ["at-home", "At Home"], ["cinematic-synth-pad", "Cinematic Synth Pad"], ["cyberpunk-moonlight-sonata", "Cyberpunk Moonlight Sonata"], ["emotional-piano", "Emotional Piano"], ["the-field-of-dreams", "The Field of Dreams"], ["flowerbed-fields", "Flowerbed Fields"], ["happy-adventure", "Happy Adventure"], ["insistent", "Insistent"], ["now-that-s-automation", "Now That's Automation"], ["observing-the-star", "Observing the Star"], ["ending-scene-orchestral", "Ending Scene (Orchestral)"], ["the-power-of-the-beat", "The Power Of The Beat"], ["techno-3", "Techno 3"], ["funshine", "Funshine", "Kevin MacLeod"], ["happy-whistling-ukulele", "Happy Whistling Ukulele"], ["funky-energy-loop", "Funky Energy Loop", "Kevin MacLeod"], ["busybody", "Busybody", "Bryan Teoh"], ["asking-questions", "Asking Questions", "Rafael Krux"], ["hidden-truth", "Hidden Truth", "Rafael Krux"], ["lovely-piano-song", "Lovely Piano Song"]];
const TUNES = ((has) => [...[["waiting-music", "Elevator music"], ["whiskey-waltz", "Whiskey Waltz"], ["alley-catz", "Alley Catz"]].filter(([file]) => has.includes(file)),
  ...(has.includes("radio") ? FREE.map(([file, title, by]) => [`radio/${file}`, title, by]) : [])])((HAS.tunes || "").split(","));
// The first tune stays first. The rest come in a different order every time.
// They stay in one order for the list. Shuffle, on to start with, picks what comes next.
const radio = { shuffle: true, repeat: false, past: [], fav: [], only: false };
try { const had = JSON.parse(localStorage.getItem("room-builder/radio") || "{}"); radio.shuffle = had.shuffle !== false; radio.repeat = had.repeat === true; radio.fav = Array.isArray(had.fav) ? had.fav.filter((f) => typeof f === "string").slice(0, 200) : []; radio.only = had.only === true; } catch (e) { /* as it starts */ }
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
  radioShow(wanted);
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
  tuneGap = setTimeout(() => nextTune(true), 1600);
}
// On to the next tune, and back to the first after the last.
function setTune(i, back) {
  clearTimeout(tuneGap);
  const n = TUNES.length; i = ((i % n) + n) % n;
  if (!back && i !== tuneAt) { radio.past.push(tuneAt); if (radio.past.length > 30) radio.past.shift(); }
  tuneAt = i;
  if (tuneWeb) { const was = tuneWeb.from; tuneWeb.from = null; if (was) { try { was.stop(); } catch (e) { /* it had ended */ } } }
  else tune.src = tuneFile();
  music();
}
// The same tune from its start.
function replay() {
  clearTimeout(tuneGap);
  if (tuneWeb) { const was = tuneWeb.from; tuneWeb.from = null; if (was) { try { was.stop(); } catch (e) { /* it had ended */ } } }
  else { try { tune.currentTime = 0; } catch (e) { tune.src = tuneFile(); } }
  music();
}
// `ended` is true when a tune played to its end by itself, which is when Repeat counts.
function nextTune(ended) {
  if (ended === true && radio.repeat) { replay(); return; }
  let i = tuneAt + 1;
  // Favourites only: the next one you starred, in order or at random.
  const favs = radio.only ? TUNES.map((t, k) => k).filter((k) => radio.fav.includes(TUNES[k][0])) : [];
  if (favs.length) {
    const rest = favs.filter((k) => k !== tuneAt);
    i = !rest.length ? favs[0] : radio.shuffle ? rest[Math.floor(Math.random() * rest.length)] : (favs.find((k) => k > tuneAt) ?? favs[0]);
    if (i === tuneAt) { replay(); return; }
  }
  else if (radio.shuffle && TUNES.length > 2) do { i = Math.floor(Math.random() * TUNES.length); } while (i === tuneAt);
  setTune(i);
}
// Back: the start of this tune if it is well under way, else the one before.
function lastTune() {
  if (!tuneWeb && tune.currentTime > 3) { replay(); return; }
  setTune(radio.past.length ? radio.past.pop() : tuneAt - 1, true);
}
function radioShow(wanted) {
  const now = $("now"); if (!now) return;
  const says = wanted ? TUNES[tuneAt][1] : "Radio off";
  if ($("now-says").textContent !== says) $("now-says").textContent = says;
  now.classList.toggle("off", !wanted);
  now.title = wanted ? `Now playing on ${RADIO}: ${playing()}. Click for the radio.` : `${RADIO} is off. Click for the radio.`;
  $("radio-now").textContent = wanted ? `Now playing: ${playing()}` : "The radio is off.";
  $("radio-on").setAttribute("aria-pressed", String(wanted)); $("radio-on").textContent = wanted ? "On" : "Off";
  $("radio-repeat").setAttribute("aria-pressed", String(radio.repeat)); $("radio-shuffle").setAttribute("aria-pressed", String(radio.shuffle));
  if ($("radio-vol").value !== $("music-vol").value) $("radio-vol").value = $("music-vol").value;
  $("radio-favs").setAttribute("aria-pressed", String(radio.only)); $("radio-favs").disabled = !radio.fav.length && !radio.only;
  [...$("radio-list").children].forEach((row, i) => { const on = i === tuneAt, b = row.firstChild, star = row.lastChild, fav = radio.fav.includes(TUNES[i][0]);
    if ((star.getAttribute("aria-pressed") === "true") !== fav) { star.setAttribute("aria-pressed", String(fav)); star.textContent = fav ? "★" : "☆"; } if ((b.getAttribute("aria-current") === "true") !== on) { if (on) b.setAttribute("aria-current", "true"); else b.removeAttribute("aria-current"); } });
}
function radioSet() {
  const open = (on) => { $("radio").hidden = !on; $("now").setAttribute("aria-expanded", String(on)); if (on) $("radio-list").querySelector("[aria-current]")?.scrollIntoView({ block: "nearest" }); };
  const keep = () => { try { localStorage.setItem("room-builder/radio", JSON.stringify({ shuffle: radio.shuffle, repeat: radio.repeat, fav: radio.fav, only: radio.only })); } catch (e) { /* this visit only */ } music(); };
  const play = () => { if (!$("music").checked && !hush) { $("music").checked = true; } };
  $("now").hidden = false;
  $("now").addEventListener("click", () => open($("radio").hidden));
  $("radio-open").addEventListener("click", () => { window.roomPanels?.more(false); open(true); });
  $("radio-x").addEventListener("click", () => open(false));
  addEventListener("keydown", (e) => { if (e.key === "Escape" && !$("radio").hidden) open(false); });
  $("radio-on").addEventListener("click", () => $("mute").click());
  $("radio-back").addEventListener("click", () => { play(); lastTune(); });
  $("radio-next").addEventListener("click", () => { play(); nextTune(); });
  $("radio-repeat").addEventListener("click", () => { radio.repeat = !radio.repeat; keep(); });
  $("radio-shuffle").addEventListener("click", () => { radio.shuffle = !radio.shuffle; keep(); });
  $("radio-favs").addEventListener("click", () => { radio.only = !radio.only && radio.fav.length > 0; keep(); });
  $("radio-vol").addEventListener("input", () => { $("music-vol").value = $("radio-vol").value; music(); });
  TUNES.forEach(([, title, by], i) => {
    const b = document.createElement("button"); b.type = "button";
    const t = document.createElement("span"); t.textContent = title; b.append(t);
    if (by) { const s = document.createElement("small"); s.textContent = by; b.append(s); }
    b.addEventListener("click", () => { play(); if (i === tuneAt) replay(); else setTune(i); });
    const row = document.createElement("div"), star = document.createElement("button");
    star.type = "button"; star.className = "fav"; star.textContent = "☆"; star.setAttribute("aria-pressed", "false"); star.setAttribute("aria-label", `Favourite: ${title}`); star.title = "Favourite";
    star.addEventListener("click", () => { const f = TUNES[i][0], at = radio.fav.indexOf(f); if (at < 0) radio.fav.push(f); else radio.fav.splice(at, 1); if (!radio.fav.length) radio.only = false; sfx("soft-tap", 0.5); keep(); });
    row.append(b, star);
    $("radio-list").append(row);
  });
}
function loadMusic() {
  if (HAS.quiet) { $("music").checked = false; listen(); setInterval(listen, 2000); }
  if (!TUNES.length) {
    // This copy has no music in it, so nothing offers any.
    for (const id of ["mute", "skip", "radio-open"]) $(id).hidden = true;
    for (const id of ["music", "music-vol"]) $(id).closest("label").hidden = true;
    return;
  }
  tune.addEventListener("error", () => { if (!tuneWeb) { tuneWeb = {}; if (sound || navigator.userActivation?.hasBeenActive) music(); } });
  tune.addEventListener("ended", tuneEnded);
  tune.src = tuneFile();
  radioSet();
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
  if (SHOOT || !$("sound").checked || hush) return;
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
// The first time a piece is chosen with others about, say once how to move several together.
function shiftTip(c) {
  if (shiftTip.done || fixed(c) || state.pieces.length < 2) return;
  shiftTip.done = true;
  try { if (localStorage.getItem("room-builder/tip-shift")) return; localStorage.setItem("room-builder/tip-shift", "1"); } catch (e) { /* no storage: say it once this visit */ }
  tell(matchMedia("(pointer: coarse)").matches ? "Tip: to move pieces together, press More, then Move others with it." : "Tip: hold Shift and click another piece to move them together. Shift and a click takes one out again.", 7000);
}
function tell(text, ms = 4500) {
  if (SHOOT) { hook.tell?.(text); return; }
  const t = $("toast");
  t.textContent = text;
  t.hidden = !text;
  clearTimeout(toast);
  if (text) toast = setTimeout(() => { t.hidden = true; stack(); }, ms);
  stack();
}
// A badge that pops while a message is up sits under it, not on it.
function stack() { const t = $("toast"), b = $("badge"); b.style.top = t.hidden || b.hidden ? "" : `${Math.max(64, t.offsetTop + t.offsetHeight + 10)}px`; }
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
  ["shelfie", "Shelfie", "Put five things on one piece of furniture."],
  ["collector", "Collector", "Have three different collectibles in the room."],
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
  if (p.kind === "support") return [`support/${p.base}/${p.slider ? 1 : 0}${p.gimbal ? 1 : 0}`, 10];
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
  b.hidden = false; stack();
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
  const on = {};
  for (const p of ps) { const q = p.rests || p.fixed; if (q) on[q] = (on[q] || 0) + 1; }
  if (Object.values(on).some((n) => n >= 5)) award("shelfie");
  if (new Set(ps.filter((p) => COLLECT.includes(p.kind)).map((p) => p.kind)).size >= 3) award("collector");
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

const BEDS_ARE = /\bbed\b/i;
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
  const seat = u.seat = { key: u.key, on: [], tall: [], f: null, backed: false, level: 0, cell: Math.max(q.w / nx, q.d / ny), sx: q.w / nx, sy: q.d / ny };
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
    seat.tall = tall; seat.lean = [dx, dy];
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
  const k0 = p.h / 1.7, facing = (v) => ((q.turn + deg(Math.atan2(-v[0], v[1]))) % 360 + 360) % 360;
  // A corner sofa has a back along two sides: a row of places against each, every one facing out from its own back.
  if (q.kind === "corner sofa" && seat.backed && seat.tall.length && Math.abs(seat.lean[0]) > 0.05 && Math.abs(seat.lean[1]) > 0.05) {
    const key = (x, y) => `${Math.round(2 * x / seat.sx)},${Math.round(2 * y / seat.sy)}`, on = new Set(seat.on.map((o) => key(o[0], o[1]))), tall = new Set(seat.tall.map((o) => key(o[0], o[1])));
    const spots = [];
    [[Math.sign(seat.lean[0]), 0], [0, Math.sign(seat.lean[1])]].forEach((v, way) => {
      const step = v[0] ? seat.sx : seat.sy, sd = [v[1], -v[0]], strip = [];
      // The cushion within reach of this back: walk from each bit of cushion towards the back, and count how far it is.
      for (const o of seat.on) {
        let far = -1;
        for (let n = 1, gap = 0; n * step <= 0.75 && gap < 3; n++) {
          const x = o[0] - v[0] * step * n, y = o[1] - v[1] * step * n;
          if (tall.has(key(x, y))) { far = (n - 1) * step; break; }
          if (!on.has(key(x, y))) gap++;
        }
        if (far >= 0) strip.push({ o, far, b: o[0] * sd[0] + o[1] * sd[1] });
      }
      if (!strip.length) return;
      const lo = Math.min(...strip.map((c) => c.b)) - step / 2, hi = Math.max(...strip.map((c) => c.b)) + step / 2, n = Math.max(1, Math.round((hi - lo) / 0.62));
      for (let i = 0; i < n; i++) {
        const b = lo + (i + 0.5) * (hi - lo) / n, row = strip.filter((c) => Math.abs(c.b - b) <= 0.15);
        if (!row.length) continue;
        const deep = Math.max(...row.map((c) => c.far)) + step, out = Math.max(0.14 * k0, Math.min(deep - 0.33 * k0, 0.3));
        const back = row.reduce((m, c) => (c.far < m.far ? c : m)), a = back.o[0] * v[0] + back.o[1] * v[1] - back.far - step / 2 + out;
        const lx = v[0] * a + sd[0] * b, ly = v[1] * a + sd[1] * b;
        // The corner itself belongs to the first row that reaches it.
        if (spots.some((sp) => Math.hypot(sp.lx - lx, sp.ly - ly) < 0.5)) continue;
        spots.push({ i: way * 50 + i, lx, ly, x: q.x + lx * c - ly * s, y: q.y + lx * s + ly * c, h: row.reduce((sum, c) => sum + c.o[2], 0) / row.length, turn: facing(v) });
      }
    });
    if (spots.length) return { spots, turn: facing(f), edge: 0.4 };
  }
  const side = [f[1], -f[0]], half = seat.cell / 2;
  const along = seat.on.map((k) => k[0] * f[0] + k[1] * f[1]), across = seat.on.map((k) => k[0] * side[0] + k[1] * side[1]);
  const a0 = Math.min(...along) - half, a1 = Math.max(...along) + half, b0 = Math.min(...across) - half, b1 = Math.max(...across) + half;
  // The little dummy is a good deal wider than a person, so fewer of them fit on a sofa.
  // A sofa has a place on each cushion, no more: four squeezed on to three left nobody sitting in a seat (Suhail, 1 Jan).
  const k = p.h / 1.7, n = Math.max(1, q.kind === "sofa" ? seatsOf(q) : model() && p.kind === "person" ? Math.floor((b1 - b0) / (DUMMY.wide * k)) : Math.round((b1 - b0) / 0.62));
  // How far forward of the back to sit: the dummy's big head needs room, the others sit with their knees at the edge.
  const a = !seat.backed ? (a0 + a1) / 2 : model() ? Math.max(a0 + 0.1, Math.min(a0 + DUMMY.deep * p.h, a1 - 0.05)) : Math.max(a0 + 0.14 * k, a1 - 0.33 * k);
  // In a bed they lie down, head to the headboard, as many side by side as there is room for.
  if (BEDS_ARE.test(q.kind) || (q.kind === "block" && BEDS_ARE.test(q.name))) {
    const lies = [], m = Math.max(1, Math.floor((b1 - b0) / 0.7)), feet = Math.min(a1 - 0.06, a0 + 0.25 + 0.9 * p.h), wx = -f[0] * c + f[1] * s, wy = -f[0] * s - f[1] * c;
    for (let i = 0; i < m; i++) {
      const b = b0 + (i + 0.5) * (b1 - b0) / m, lx = f[0] * feet + side[0] * b, ly = f[1] * feet + side[1] * b;
      lies.push({ i, x: q.x + lx * c - ly * s, y: q.y + lx * s + ly * c, h: seat.level, lie: true, fall: ((Math.round(deg(Math.atan2(wy, wx))) % 360) + 360) % 360, b });
    }
    return { spots: lies, turn: facing(f), edge: 0.3, bed: true, side, b0, b1, feet, f };
  }
  const spots = [];
  for (let i = 0; i < n; i++) {
    const b = b0 + (i + 0.5) * (b1 - b0) / n, lx = f[0] * a + side[0] * b, ly = f[1] * a + side[1] * b;
    const under = seat.on.filter((o) => Math.hypot(o[0] - lx, o[1] - ly) <= 0.15);
    if (!under.length && q.kind !== "sofa") continue;   // no cushion here: the corner of a corner sofa, say
    spots.push({ i, x: q.x + lx * c - ly * s, y: q.y + lx * s + ly * c, h: under.length ? under.reduce((sum, o) => sum + o[2], 0) / under.length : seat.level });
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
  const best = open.reduce((b, sp) => (far(sp) < far(b) ? sp : b));
  return { ...best, turn: best.turn ?? on.turn };
}
function sit(p, q, sp) {
  p.x = round(sp.x); p.y = round(sp.y); p.turn = round(sp.turn);
  // On a bed they lie on it: drawn as someone down, but on the mattress and on purpose.
  if (sp.lie) { p.pose = "stand"; p.sat = q.id; p.spot = sp.i; p.perch = false; p.lying = true; p.down = true; p.fall = sp.fall; p.z = round(q.z + sp.h); return; }
  p.pose = "sit"; p.sat = q.id; p.spot = sp.i; p.down = false; p.lying = false;
  p.z = round(floorAt(p.x, p.y));
  p.seat = round(num(q.z + sp.h - p.z, 0.1, 1.5, 0.45));
}
// Everybody sitting on a seat stays on it: they go where it goes, and stand up if it is taken away.
function seated() {
  for (const p of state.pieces) {
    if (p.kind !== "person" || p.id === state.hand || p.id === state.held) continue;
    const q = p.sat && byId(p.sat);
    // Lying goes with the bed: without it they are on their feet again, on the floor.
    if (p.lying && !q) { p.lying = false; p.down = false; p.sat = 0; p.z = round(floorAt(p.x, p.y)); }
    if (!p.sat) continue;
    if (!q) { p.pose = "stand"; p.sat = 0; p.perch = false; continue; }
    const on = spotsOn(q, p);
    if (on) {
      // A place kept from before the seat's places were worked out this way: the nearest one to where they are.
      const sp = on.spots.find((o) => o.i === (p.spot || 0)) || on.spots.reduce((b, o) => (Math.hypot(o.x - p.x, o.y - p.y) < Math.hypot(b.x - p.x, b.y - p.y) ? o : b));
      sit(p, q, { ...sp, turn: sp.turn ?? on.turn });
    }
  }
}
// A person put down on a seat sits on it, in a proper place and facing the right way. Moved off it again, they stand up.
function settle(p, quiet = false) {
  if (p.kind !== "person") return;
  const q = seatUnder(p), sp = q && spotFor(p, q);
  if (sp) {
    const news = p.sat !== q.id;
    sit(p, q, sp);
    if (news && !quiet) tell(`${p.lying ? "Lying" : "Sitting"} on the ${q.name.toLowerCase()}.`, 2500);
  } else if (q && spotsOn(q, p)) {
    // Somebody has every place on it: stand in front of it instead of inside it.
    const on = spotsOn(q, p), t = rad(on.turn), step = on.edge + 0.25;
    const sp = on.spots.reduce((best, o) => (Math.hypot(o.x - p.x, o.y - p.y) < Math.hypot(best.x - p.x, best.y - p.y) ? o : best));
    p.pose = "stand"; p.sat = 0; if (p.lying) { p.lying = false; p.down = false; }
    p.x = round(num(sp.x - Math.sin(t) * step, 0, state.room.w, p.x)); p.y = round(num(sp.y + Math.cos(t) * step, 0, state.room.d, p.y));
    if (!quiet) tell(`No room left on the ${q.name.toLowerCase()}.`, 2500);
  } else if (q) {
    // Its shape isn't there to read yet: sit in the middle of where they were put.
    const news = p.sat !== q.id;
    p.pose = "sit"; p.sat = q.id; p.spot = 0;
    p.seat = round(num(q.z + (q.file ? Math.min(q.h, 0.45) : q.h * 0.5), 0.2, 1.2, 0.45));
    if (!q.file) p.turn = q.turn;
    if (news && !quiet) tell(`${p.lying ? "Lying" : "Sitting"} on the ${q.name.toLowerCase()}.`, 2500);
  } else if (p.lying) { p.lying = false; p.down = false; p.sat = 0; p.z = round(floorAt(p.x, p.y)); }   // off the bed, they are up
  else if (p.pose === "sit") { p.pose = "stand"; p.sat = 0; p.perch = false; }   // off a seat, they stand up
}
// While you carry a person over a seat, a ring shows the place they would sit.
function ring(p, alone = true) {
  if (!three) return;
  const on = p && alone && clipTo(p), q = on || (p && p.kind === "person" && seatUnder(p)), sp = on ? { x: on.x, y: on.y, h: on.base === "none" ? 0 : top(on) } : q && spotFor(p, q);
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
// Whoever a click or a drop would point the camera or light at glows a little (Suhail, 31 Dec: "they should like
// glow a little"): a see-through white skin over each part of them. `inShot` puts it in a camera's own picture too,
// for clicking someone while looking through.
const glowOf = (opacity) => new THREE.MeshBasicMaterial({ color: "#ffffff", transparent: true, opacity, blending: THREE.AdditiveBlending, depthWrite: true, polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -2 });
const GLOW = glowOf(0.22), GLOW_SHOT = glowOf(0.07);   // people are small in the room view, and big in a camera's picture
function hover(q, inShot) {
  const id = q ? q.id : 0;
  if (!three || (three.overId || 0) === id) return;
  three.overId = id;
  for (const m of three.over || []) m.removeFromParent();
  three.over = null;
  const g = q && three.nodes.get(q.id);
  if (!g) return;
  const parts = [];
  g.userData.body.traverse((o) => { if (o.isMesh && o.visible && o.material !== GLOW && o.material !== GLOW_SHOT && o.material?.side !== THREE.BackSide && o.geometry?.attributes.position) parts.push(o); });
  three.over = parts.map((o) => {
    const mat = inShot ? GLOW_SHOT : GLOW, m = o.isSkinnedMesh ? new THREE.SkinnedMesh(o.geometry, mat) : new THREE.Mesh(o.geometry, mat);
    if (o.isSkinnedMesh) m.bind(o.skeleton, o.bindMatrix);
    m.raycast = () => {}; m.renderOrder = 6; m.frustumCulled = false; m.castShadow = m.receiveShadow = false;
    if (!inShot) m.layers.set(1);
    o.add(m);
    return m;
  });
}
function stopAiming() {
  if (!state.aiming) return;
  state.aiming = 0;
  hover(null);
  if (three) three.renderer.domElement.style.cursor = "";
}
// ---------- shelves, tops, and what sits on them ----------

// The small things that sit on furniture. Anything else, a chair say, tucks under a desk rather than hopping on to it.
const PUTS = { ...Object.fromEntries(COLLECT.map((k) => [k, 1])), "console": 1, "laptop": 1, "trainers": 1, "phone": 1, "skateboard": 1, "tv": 1, "monitor": 1, "keyboard": 1, "table lamp": 1, "small plant": 1, "books": 1, "speaker": 1, "plant": 1 };
const puts = (p) => !!PUTS[p.kind] || (p.kind === "block" && !p.file && Math.max(p.w, p.d) <= 0.9 && p.h <= 0.9);
const BARE_TOPS = { "books": 1, "speaker": 1, "block": 1 };   // of those, the ones another can stand on
const plainly = (q) => !free(q) && !onWall(q) && q.kind !== "led strip" && !floored(q);
// Whether q can carry p: big enough, and not standing on p itself.
function carries(q, p) {
  if (q === p || !plainly(q) || (PUTS[q.kind] && !BARE_TOPS[q.kind]) || q.kind === "floor lamp" || q.w * q.d < p.w * p.d * 0.5) return false;
  for (let o = q, n = 0; o && o.rests && n < 20; o = byId(o.rests), n++) if (o.rests === p.id) return false;
  return true;
}
// Open shelves, where every board counts. Of anything else only the top does.
const racks = (q) => q.kind === "shelving" || q.kind === "shelves" || q.kind === "cabinet" || (q.kind === "block" && /shel(f|ves)|rack|bookcase/i.test(q.name));
// Set up high with nothing under it, a TV on the wall say: it stays at its height when it is moved.
const hung = (p) => !p.rests && p.z >= 0.9;
// The shape of a piece on its own, unturned, to measure.
const measured = new Map(), shaped = (q) => !(q.file || KINDS[q.kind][1]) || curved(q) || kit(q);
function bodyOf(q) {
  const k = [q.kind, q.w, q.d, q.h, q.file || "", kit(q), curved(q), q.shelves, q.cols, q.back, q.corner].join("|"), m = measured.get(q.id);
  if (m?.k === k) return m.g;
  if (m?.own) m.g.traverse((o) => { if (o.isMesh) o.geometry.dispose(); });
  const g = shape(q);
  g.updateMatrixWorld(true);
  measured.set(q.id, { k, g, own: !kit(q) });
  return g;
}
const upward = new THREE.Vector3(0, 1, 0), leaning = new THREE.Vector3();
function faces(q, lx, ly, up) {
  above.set(lx, up ? 30 : -1, ly); probe.set(above, up ? plumb : upward);
  const out = [];
  for (const f of probe.intersectObject(bodyOf(q), true)) {
    if (!f.object.isMesh || f.object.userData.glow) continue;
    const n = leaning.copy(f.face.normal).transformDirection(f.object.matrixWorld).y;
    if ((up ? n : -n) > 0.7 && !out.some((h) => Math.abs(h - f.point.y) < 0.015)) out.push(f.point.y);
  }
  return out.sort((a, b) => a - b);
}
const local = (q, x, y) => { const t = rad(q.turn), dx = x - q.x, dy = y - q.y; return [dx * Math.cos(t) + dy * Math.sin(t), -dx * Math.sin(t) + dy * Math.cos(t)]; };
const roomSpot = (q, lx, ly) => { const t = rad(q.turn); return [q.x + lx * Math.cos(t) - ly * Math.sin(t), q.y + lx * Math.sin(t) + ly * Math.cos(t)]; };
// Where p could stand on q at this spot, from the bottom up, as heights in the room. Only where there is room for it.
function levels(p, q, x, y) {
  const [lx, ly] = local(q, x, y), tops = faces(q, lx, ly, true), unders = faces(q, lx, ly, false);
  const all = tops.map((t) => ({ t, gap: (unders.find((u) => u > t + 0.01) ?? Infinity) - t })).filter((l) => l.gap > 0.03);
  // A face with more of the piece just above it is inside the piece, a bed's frame under its mattress say, not a place to stand.
  return all.filter((l) => !tops.some((t) => t > l.t + 0.01 && t < l.t + Math.max(p.h, 0.05)) && l.gap >= p.h && q.z + l.t + p.h <= state.room.h + 0.001).map((l) => round(q.z + l.t));
}
const nearestTo = (list, v) => list.reduce((b, z, i) => (Math.abs(z - v) < Math.abs(list[b] - v) ? i : b), 0);
// Puts p on q where the pointer is, kept inside its edges, on the shelf pointed at.
function seat(p, on) {
  const { q } = on, a = rad(p.turn - q.turn), c = Math.abs(Math.cos(a)), s = Math.abs(Math.sin(a)), hw = (p.w * c + p.d * s) / 2, hd = (p.w * s + p.d * c) / 2;
  const [lx, ly] = local(q, on.x, on.y), mx = Math.max(0, q.w / 2 - hw - 0.03), my = Math.max(0, q.d / 2 - hd - 0.02);
  const [x, y] = roomSpot(q, Math.max(-mx, Math.min(mx, lx)), Math.max(-my, Math.min(my, ly))), list = levels(p, q, x, y);
  if (!list.length) return false;
  const under = list.filter((z) => z <= on.h + 0.03);
  p.x = round(x); p.y = round(y); p.z = under.length ? under.at(-1) : list[0]; p.rests = q.id;
  return true;
}
// The furniture under the pointer that could carry this, and where on it the pointer is.
function pointedOn(p, pick, ok) {
  const can = state.pieces.filter(ok).map((q) => three.nodes.get(q.id)).filter((g) => g && g.visible && !g.userData.faded);
  const f = pick.intersectObjects(can, true).find((f) => f.object.isMesh);
  if (!f) return null;
  let o = f.object;
  while (o.parent !== three.group) o = o.parent;
  return { q: byId(o.userData.id), x: f.point.x, y: f.point.z, h: f.point.y };
}
// A small thing stands on whatever is under it: the shelf it is on, or the top of what it was moved over. Off the edge, it's on the floor.
function restThing(p) {
  if (!three || hung(p)) return;
  const on = state.pieces.filter((q) => carries(q, p) && over(q, p.x, p.y)).map((q) => ({ q, list: levels(p, q, p.x, p.y) })).filter((o) => o.list.length)
    .sort((a, b) => (b.q.id === p.rests) - (a.q.id === p.rests) || b.list.at(-1) - a.list.at(-1))[0];
  if (on) { p.z = p.rests === on.q.id || p.z > 0.05 ? on.list[nearestTo(on.list, p.z)] : on.list.at(-1); p.rests = on.q.id; return; }
  if (p.rests || (p.kind !== "tv" && p.kind !== "monitor" && p.kind !== "block")) p.z = p.kind === "tv" ? KINDS.tv[5] : 0;
  delete p.rests;
}
// On the floor beside a desk, a plant stands clear of it instead of half in it.
function clearOf(p) {
  if (p.rests || p.z > 0.05) return;
  for (const q of state.pieces) {
    if (q === p || !solid(q) || q.file || q.kind === "corner sofa") continue;
    const [lx, ly] = local(q, p.x, p.y), r = (p.w + p.d) / 4, ox = q.w / 2 + r - Math.abs(lx), oy = q.d / 2 + r - Math.abs(ly);
    if (ox <= 0.01 || oy <= 0.01) continue;
    const [x, y] = ox < oy ? roomSpot(q, lx + (Math.sign(lx) || 1) * ox, ly) : roomSpot(q, lx, ly + (Math.sign(ly) || 1) * oy);
    if (inRoom(x, y)) { p.x = round(x); p.y = round(y); }
  }
}

// The places an LED strip can go on a piece, from the bottom up: under each board of open shelves, or the edges of anything else.
const LEGGED = { desk: 1, "corner desk": 1, table: 1, "coffee table": 1, "round table": 1 };
const takesStrip = (q) => plainly(q) && q.h > 0.15 && !["plant", "small plant", "table lamp", "floor lamp", "keyboard", "books", ...COLLECT].includes(q.kind);
function rowsOf(q) {
  if (q.kind === "shelving") return levelsOf(q).slice(1).map((t) => t - boardOf(q));
  if (racks(q) && three) { const u = faces(q, q.w * 0.23, 0, false).filter((h) => h > 0.15); if (u.length) return u; }
  return LEGGED[q.kind] ? [q.h - 0.04] : [0.06, q.h / 2, q.h - 0.04];
}
const rowSays = (q, i, n) => (racks(q) ? (i === n - 1 ? "Top shelf" : `Shelf ${i + 1}`) : n === 1 ? "The top" : ["Bottom", "Middle", "Top"][i]);
const rowZ = (p, q, row) => round(Math.max(0, q.z + row - p.h));
const rowAt = (p, q, rows = rowsOf(q)) => nearestTo(rows.map((h) => rowZ(p, q, h)), p.z);
const stripsOn = (q) => state.pieces.filter((o) => o.kind === "led strip" && o.fixed === q.id);
// The highest row of a piece with no strip in it yet, or -1.
const freeRow = (q, not) => { const rows = rowsOf(q), full = new Set(stripsOn(q).filter((o) => o !== not).map((o) => rowAt(o, q, rows))); for (let i = rows.length - 1; i >= 0; i--) if (!full.has(i)) return i; return -1; };
function takeOff(p) {
  const q = byId(p.fixed);
  if (!q || fixed(p)) return;
  p.fixed = 0; p.z = 0;
  // On the floor in front of it, or on whichever side there is floor.
  for (const [lx, ly] of [[0, q.d / 2 + 0.35], [0, -q.d / 2 - 0.35], [q.w / 2 + 0.35, 0], [-q.w / 2 - 0.35, 0]]) {
    const [x, y] = roomSpot(q, lx, ly);
    if (inRoom(x, y)) { p.x = round(x); p.y = round(y); p.turn = round((q.turn + (lx ? 90 : 0)) % 360); break; }
  }
  sfx("padlock-opens", 0.7);
  tell(`Off the ${q.name.toLowerCase()}, and on the floor beside it. Drag it to another shelf, or press Delete to be rid of it.`, 4500);
  mark(); draw();
}
// Which shelf or row a piece is on, and how many there are for it.
function placeOf(p) {
  const q = p.kind === "led strip" ? byId(p.fixed) : puts(p) && p.rests ? byId(p.rests) : null;
  if (!q || !three) return null;
  const list = p.kind === "led strip" ? rowsOf(q).map((h) => rowZ(p, q, h)) : levels(p, q, p.x, p.y);
  return list.length > 1 ? { q, list, i: nearestTo(list, p.z), n: list.length } : null;
}
function shiftTo(p, i) {
  const at = placeOf(p), to = at && Math.max(0, Math.min(at.n - 1, i));
  if (!at || to === at.i) return false;
  const ride = riders([p]);
  p.z = at.list[to];
  ride();
  return true;
}
// When furniture changes its size, height or number of shelves, what is on it keeps to its shelf. Taken away, things drop.
const sat = new Map();
function reseat() {
  for (const p of state.pieces) {
    const strip = p.kind === "led strip", id = strip ? p.fixed : puts(p) ? p.rests : 0;
    if (!id) { sat.delete(p.id); continue; }
    const q = byId(id);
    if (!q) { if (!strip) { restThing(p); sat.delete(p.id); } continue; }
    if (!shaped(q) || !three) continue;
    const k = [q.id, q.kind, q.z, q.h, q.w, q.d, q.shelves, q.cols, q.file, q.corner].join("|"), spot = strip ? "" : local(q, p.x, p.y).map((v) => v.toFixed(2)).join(), me = [k, p.z, p.h, spot].join("|"), was = sat.get(p.id);
    if (was?.me === me) continue;
    const list = strip ? rowsOf(q).map((h) => rowZ(p, q, h)) : levels(p, q, p.x, p.y);
    if (!list.length) { if (was && was.k !== k) restThing(p); continue; }
    if (was && was.q === q.id && was.k !== k) p.z = list[was.top ? list.length - 1 : Math.min(was.i, list.length - 1)];
    const i = nearestTo(list, p.z);
    sat.set(p.id, { q: q.id, k, i, top: i === list.length - 1, me: [k, p.z, p.h, spot].join("|") });
  }
}

// ---------- clipping kit together ----------

// The top of the furniture under a spot, if it is low enough to put something on, and whose it is.
function surface(p, x, y) {
  if (!three) return null;
  const can = state.pieces.filter((q) => q !== p && !free(q) && !onWall(q) && q.kind !== "led strip" && !floored(q) && over(q, x, y)).map((q) => three.nodes.get(q.id)).filter((g) => g && g.visible);
  for (const g of can) { const q = byId(g.userData.id); stand(g, q); g.rotation.y = -rad(q.turn); g.updateMatrixWorld(true); }
  above.set(x, 30, y); probe.set(above, plumb);
  const f = probe.intersectObjects(can, true).find((f) => f.object.isMesh);
  if (!f || f.point.y > 1.5) return null;
  let o = f.object;
  while (o.parent !== three.group) o = o.parent;
  return { z: round(f.point.y), id: o.userData.id };
}
// Something with no stand rests on what is under it.
function rest(p) {
  if (puts(p)) { restThing(p); return; }
  if (!p.base) return;
  if (p.base !== "none") { p.z = 0; delete p.rests; return; }
  const on = surface(p, p.x, p.y);
  p.z = on ? on.z : 0;
  if (on) p.rests = on.id; else delete p.rests;
}
// What rests on furniture goes with it. Call before the furniture moves, and what comes back once it has.
function riders(moving) {
  // Things put on furniture before it could carry them join in, if they do stand on it.
  for (const q of moving) if (three && plainly(q) && shaped(q)) for (const o of state.pieces) {
    if (!o.rests && puts(o) && o.z > 0.02 && !moving.includes(o) && carries(q, o) && over(q, o.x, o.y) && levels(o, q, o.x, o.y).some((z) => Math.abs(z - o.z) < 0.05)) o.rests = q.id;
  }
  const under = (o) => { for (let q = byId(o.rests), n = 0; q && n < 20; q = byId(q.rests), n++) if (moving.includes(q)) return q; };
  // A stage takes everything that stands on it along: people, stands, seats and what is held up at their height.
  const aboard = (o) => !o.sat && !o.fixed && moving.find((q) => stageOf(q) && over(q, standsAt(o).x, standsAt(o).y) && o.z >= q.z + q.h - 0.05 && o.z < q.z + q.h + 1.6);
  const all = state.pieces.filter((o) => !moving.includes(o)).map((o) => [o, (o.rests && under(o)) || aboard(o)]).filter(([, q]) => q).map(([o, q]) => ({ o, q, dx: o.x - q.x, dy: o.y - q.y, turn: q.turn, z: q.z }));
  return () => {
    for (const { o, q, dx, dy, turn, z } of all) {
      const by = q.turn - turn, a = rad(by), c = Math.cos(a), s = Math.sin(a);
      o.x = round(num(q.x + dx * c - dy * s, 0, state.room.w, o.x)); o.y = round(num(q.y + dx * s + dy * c, 0, state.room.d, o.y)); o.z = round(Math.max(0, o.z + q.z - z));
      if (by) for (const k of ["turn", "along", "swing"]) if (Number.isFinite(o[k])) o[k] = ((Math.round(o[k] + by) % 360) + 360) % 360;
    }
  };
}
// What a piece would clip to where it is now: the nearest that fits, within reach.
function clipTo(p) {
  if (!p.base) return null;
  return state.pieces.filter((q) => q !== p && !fixed(q) && fitsOn(p, q) && Math.hypot(q.x - p.x, q.y - p.y) < 0.35)
    .sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0] || null;
}
const partsSay = (p) => [p.gimbal && "gimbal", p.slider && "slider", { tripod: "tripod", stand: "light stand", boom: "boom stand" }[p.base]].filter(Boolean).join(", ").replace(/, ([^,]*)$/, " and $1");
// Clips a piece that was just put down to the one it landed on, and says so.
function snapOn(p) {
  const q = clipTo(p);
  if (!q) {
    if (p.kind === "support" && (p.slider || p.gimbal) && state.pieces.some((o) => (o.kind === "light" || (o.kind === "camera" && (o.base === "boom" || o.base === "ceiling"))) && Math.hypot(o.x - p.x, o.y - p.y) < 0.35)) tell(`A ${partsSay({ ...p, base: "" })} holds a camera on a tripod or a light stand, so it can't clip on there.`, 4500);
    return false;
  }
  // The camera or light is what stays, whichever of the two was moved. Two loose supports become one.
  const keep = p.kind === "support" ? q : p, gone = keep === p ? q : p, said = partsSay(gone), at = { x: q.x, y: q.y, z: q.z, rests: q.rests };
  clipOn(keep, gone, keep === p);
  Object.assign(keep, { x: at.x, y: at.y, z: at.z });
  if (at.rests) keep.rests = at.rests; else delete keep.rests;
  keep.h = round(Math.min(keep.h, state.room.h - 0.1));
  if (keep.kind === "support") supportName(keep);
  state.pieces = state.pieces.filter((o) => o !== gone);
  for (const o of state.pieces) if (o.at === gone.id) o.at = 0;
  rest(keep);
  state.more.clear(); state.sel = state.pieces.indexOf(keep);
  if (keep.kind === "camera") state.live = keep.id;
  sfx("metal-latch", 0.9);
  tell(keep.kind === "support" ? "Clipped together. Drop a camera on it next." : `${keep.name} is on the ${said} now. Press Rig on it to change a part.`, 4000);
  return true;
}
// A loose support is called after what it is, unless somebody named it.
function supportName(p) {
  const keys = supportsOf(p), says = keys.length === 1 && [p.slider, p.gimbal, p.base !== "none"].filter(Boolean).length === 1 ? HIRE[keys[0]][0] : partsSay(p);
  p.name = ""; p.name = fresh("support", says[0].toUpperCase() + says.slice(1));
}
// Takes a camera or light off what it is on. That stays where it is, and the camera goes beside it on a plain stand.
function unclip(p) {
  if (!GEAR[p.kind] || p.base === "ceiling" || fixed(p)) return;
  const left = adopt(piece("support", { ...underneath(p), x: p.x, y: p.y, turn: p.along ?? p.turn }));
  left.z = p.z; if (p.rests) left.rests = p.rests;
  supportName(left);
  state.pieces.push(left);
  Object.assign(p, { base: p.kind === "light" ? "stand" : "tripod", baseKit: "", slider: "", gimbal: "", z: 0 }); delete p.rests;
  if (p.h < 0.8) p.h = p.kind === "light" ? 1.8 : 1.4;
  rigged(p, p);
  state.runs.delete(p.id);
  const a = rad(p.turn); p.x = round(num(p.x + Math.cos(a) * 0.7, 0.2, state.room.w - 0.2, p.x)); p.y = round(num(p.y + Math.sin(a) * 0.7, 0.2, state.room.d - 0.2, p.y));
  if (Math.hypot(p.x - left.x, p.y - left.y) < 0.4) p.x = round(left.x > state.room.w / 2 ? left.x - 0.7 : left.x + 0.7);
  bump(p, true);
  sfx("padlock-opens", 0.7);
  tell(`${p.name} is off the ${partsSay(left)}, on a plain ${p.base === "stand" ? "light stand" : "tripod"} beside it.`, 4000);
  mark(); draw();
}
// The real lens on a camera only goes so far. Asked for more than that, it becomes one that does.
function setLens(p, mm) {
  const [lo, hi] = zoomOf(p), want = Math.round(num(mm, 11, 200, p.lens));
  p.lens = Math.min(hi, Math.max(lo, want));
  if (want === p.lens) return;
  const name = p.glass ? HIRE[p.glass][0] : BUILT_IN_SAYS(p) || "This lens";
  tip(`glass-${p.id}-${p.glass}-${lo}-${hi}`, lo === hi ? `${name} doesn't zoom: it is ${lo} mm. Move the camera, or press Rig on it to change the lens.` : `${name} goes from ${lo} to ${hi} mm. Move the camera ${want > hi ? "closer" : "back"}, or press Rig on it to change the lens.`);
}
const BUILT_IN_SAYS = (p) => (OWN_LENS.includes(p.hire) ? `${HIRE[p.hire][0]}'s own lens` : "");
// Makes one part of a piece the thing of GORILLAGEAR's called `k`.
function setPart(p, k) {
  if (GLASS[k]) { p.glass = k; p.lens = Math.min(GLASS[k][1], Math.max(GLASS[k][0], p.lens)); p.stop = Math.max(p.stop, GLASS[k][2]); }
  else if (SOFTS.includes(k)) p.soft = k;
  else if (SUPPORTS[k]) { const [part, base] = SUPPORTS[k]; if (part === "base") { if (p.base === base) p.baseKit = k; } else p[part] = k; }
  else hired(p, k.replace("Kit", ""), p.kind === "camera" ? HIRE_CAMS : HIRE_LIGHTS);
}
// Everything about a piece that is still any make becomes GORILLAGEAR's, as far as there is one left.
function stockParts(p) {
  const get = (keys) => keys.find((k) => IN_STOCK.has(k) && !usedBy(k, p.id)), base = (b) => Object.keys(SUPPORTS).filter((k) => SUPPORTS[k][1] === b);
  if (p.kind === "camera" && p.hire && !p.glass && !OWN_LENS.includes(p.hire)) { const k = get([lensFor(p.lens), ...Object.keys(GLASS)].filter((k) => covers(k, p.lens, p.hire))); if (k) setPart(p, k); }
  if (p.kind === "light" && p.type === "softbox" && /^rc/.test(p.hire) && p.base === "stand" && !p.baseKit && !(SHOP.parts[`${p.hire}Kit`] || []).some((k) => usedBy(k, p.id))) { p.baseKit = "kit"; p.soft = "softbox"; }
  if (p.kind === "light" && p.hire && p.type === "softbox" && !p.soft) p.soft = get(SOFTS) || "";
  if (p.slider === "any") p.slider = get(["shark"]) || "any";
  if (p.gimbal === "any") p.gimbal = get(["rs4"]) || "any";
  if (p.base && !p.baseKit) p.baseKit = get(base(p.base)) || "";
}
// How many parts of a piece are any make, and could be GORILLAGEAR's.
const plainParts = (p) => (!p.base ? 0 : (GEAR[p.kind] && !p.hire ? 1 : 0) + (p.slider === "any" ? 1 : 0) + (p.gimbal === "any" ? 1 : 0) + (["tripod", "stand", "boom"].includes(p.base) && !p.baseKit ? 1 : 0));

// Putting down what came off the shelf.
function land(p) {
  state.carry = false; state.held = 0;
  ring(null);
  p.born = performance.now();
  sfx(p.kind === "person" ? "low-bubble-pop" : free(p) ? "soft-tap" : "book-put-down"); sfx("clean-mouth-pop", 0.5, 0.05);
  settle(p); rest(p); if (!snapOn(p)) bump(p);
  if (p.topMic) topMic(p);
  p = state.pieces.includes(p) ? p : chosen();
  // A slider goes down square to where its camera looks, so the camera slides across the shot.
  if (p.kind === "camera" && p.mount === "slider") { follow(); p.along = Math.round(p.turn) % 360; }
  mark();
  draw();
  if (newest) { newest = 0; score(p); }
  if (p.kind === "support") { tip("clip", "Drop a camera on it, or drop it under one that's in the room, and they clip together."); return; }
  const q = GEAR[p.kind] && byId(p.at);
  if (q) tip("follow", `${p.name} keeps pointing at ${q.name}. Press "→ ${q.name}" on it to pick someone or something else.`);
  else if (GEAR[p.kind] && !state.lock && state.pieces.filter((q) => !free(q)).length > 2) tip("lock", "Tip: lock the furniture, above the room, so only cameras, lights and people move.");
  else if (p.kind === "camera") tip("cam", "Its shot shows in the corner. Click that picture to look through the camera.");
}
function take(kind, label, more = {}) {
  if (state.carry) state.pieces.splice(state.sel, 1);
  const p = adopt(piece(kind, { ...more, name: more.name || fresh(kind, oneOf(more) ? HIRE[oneOf(more)][0] : kind === "support" ? label : "") }));
  state.pieces.push(p);
  state.sel = state.pieces.length - 1;
  state.carry = !!three;
  newest = p.id;
  p.born = performance.now();
  if (GEAR[kind]) p.at = nearest(p)?.id || 0;
  if (kind === "camera") state.live = p.id;
  state.held = kind === "person" && three ? p.id : 0;
  if (puts(p) && kind !== "tv" && kind !== "block") p.z = 0;
  snap(p);
  // Only one of each thing to hire: what is on another piece already isn't on this one.
  if (p.base) spare(p);
  if (state.view === "front" || state.view === "cam") setView("angle");
  sfx("clean-mouth-pop", 0.7);
  draw();
  if (three) tell(`Move over the room and click to put the ${label.toLowerCase()} down.`, 3000); else { mark(); newest = 0; score(p); }
}
function spare(p) {
  const free_ = (k) => !usedBy(k, p.id) && IN_STOCK.has(k);
  if (p.baseKit === "kit" && things(p).some((k) => k !== p.hire && !free_(k))) p.baseKit = "";
  if (p.glass && !free_(p.glass)) p.glass = "";
  if (p.soft && p.baseKit !== "kit" && !free_(p.soft)) p.soft = "";
  if (SUPPORTS[p.slider] && !free_(p.slider)) p.slider = "any";
  if (SUPPORTS[p.gimbal] && !free_(p.gimbal)) p.gimbal = "any";
  if (p.baseKit && p.baseKit !== "kit" && !free_(p.baseKit)) p.baseKit = "";
  if (GEAR[p.kind]) stockLike(p);
}
// A stock camera or light that lost a part to another one gets the next one of GORILLAGEAR's that fits.
function stockLike(p) { if (p.hire) stockParts(p); }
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
    // There is one of each thing to hire, so a copy of it is a plain one.
    if (q.hire) { const was = HIRE[q.hire][0]; q.hire = ""; if (q.kind === "block") q.name = fresh("block", "Case"); else if (q.name.startsWith(was)) q.name = fresh(q.kind, ""); tell(`GORILLAGEAR has one ${was}, so the copy is a plain one.`, 4000); }
    if (q.prompter) q.prompter = false;
    if (q.base) { q.glass &&= ""; q.soft &&= ""; q.baseKit = ""; if (q.slider) q.slider = "any"; if (q.gimbal) q.gimbal = "any"; rigged(q, q); if (q.kind === "support") supportName(q); }
    q.born = performance.now();
    state.pieces.push(q); made.push(q);
    // A strip's copy goes in the next row that has none. With every row full it lies free beside it.
    const host = q.kind === "led strip" && byId(q.fixed);
    if (host) { const i = freeRow(host, q); if (i >= 0) q.z = rowZ(q, host, rowsOf(host)[i]); else { q.fixed = 0; q.z = 0; } }
    else if (puts(q)) rest(q);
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
  // The LED strips fixed to a piece go with it.
  for (const o of state.pieces) if (o.kind === "led strip" && !can.includes(o) && can.some((q) => q.id === o.fixed)) can.push(o);
  state.pieces = state.pieces.filter((p) => !can.includes(p));
  for (const o of state.pieces) { if (can.some((q) => q.id === o.mic)) o.mic = 0; if (can.some((q) => q.id === o.rx)) o.rx = 0; }
  for (const p of can) state.runs.delete(p.id);
  state.sel = -1; state.more.clear(); state.carry = false; state.held = 0;
  sfx("quick-air-whoosh", 0.7); sfx("low-bubble-pop", 0.6, 0.12, 0.8);
  if (can.length > 1) tell(`${can.length} pieces removed${ps.length === 1 ? ", its LED strips too" : ""}. Undo brings them back.`, 3000);
  mark(); draw();
}
function turnBy(p, by) {
  byHand.add(p);
  const ps = picked().filter((q) => !fixed(q) && !onWall(q));
  if (picked().length > 1 && picked().includes(p)) {
    // Several at once turn about their middle, as if they stood on one board.
    if (!ps.length) return;
    const a = rad(by), cs = Math.cos(a), sn = Math.sin(a), { w, d } = state.room;
    const cx = (Math.min(...ps.map((q) => q.x)) + Math.max(...ps.map((q) => q.x))) / 2, cy = (Math.min(...ps.map((q) => q.y)) + Math.max(...ps.map((q) => q.y))) / 2;
    const ride = riders(ps);
    for (const q of ps) {
      const dx = q.x - cx, dy = q.y - cy;
      q.x = round(num(cx + dx * cs - dy * sn, 0, w, q.x)); q.y = round(num(cy + dx * sn + dy * cs, 0, d, q.y));
      q.turn = round(((q.turn + by) % 360 + 360) % 360);
      for (const k of ["along", "swing"]) if (Number.isFinite(q[k])) q[k] = ((Math.round(q[k] + by) % 360) + 360) % 360;
    }
    ride();
    sfx("soft-keyboard-click", 0.5);
    mark(); draw();
    return;
  }
  if (onWall(p)) { tell(`A ${p.kind} stays flat on its wall. Drag it to another wall to turn it.`, 3500); return; }
  const ride = riders([p]);
  if (p.kind === "support" && p.base === "boom") p.swing = ((Math.round(p.swing + by) % 360) + 360) % 360;
  // A slider turns with the camera on it, unless the arrows were switched to the camera alone.
  // A camera that keeps pointing at someone goes on doing so while its rail turns under it.
  const rig = p.kind === "camera" && p.mount === "slider" && state.turns !== "head";
  if (rig) p.along = ((Math.round(p.along + by) % 360) + 360) % 360;
  if (!rig || !p.at) p.turn = round(((p.turn + by) % 360 + 360) % 360);
  if (canPoint(p) && !rig) p.at = 0;
  ride();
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
    if (best) { sit(p, best.q, best.sp); tell(`${p.lying ? "Lying" : "Sitting"} on the ${best.q.name.toLowerCase()}.`, 2500); }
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
  if (micSet(p)) {
    tell(micSet(p) === "clip" ? `Click a person to clip one of ${p.name}'s two mics on them, or a camera for its receiver. Click again to take it off. Esc to leave it.` : `Click a camera or a boom stand to put one of ${p.name}'s two shotgun mics on it. Click again to take it off. Esc to leave it.`, 15000);
    sfx("soft-tap"); return;
  }
  const does = p.kind === "person" ? "look at" : "point at", names = state.pieces.some((q) => q !== p && (q.kind === "person" || (p.kind === "person" && q.kind === "camera")));
  tell(names ? matchMedia("(hover: none)").matches ? `Pick who ${p.name} should ${does}, or tap them in the room.` : `Move over who ${p.name} should ${does}. They light up when you can pick them: click to choose. Esc to leave it.` : `Click what ${p.name} should ${does}, or the floor to turn that way. Esc to leave it.`, 15000);
  sfx("soft-tap");
}
// Type a new name on the piece itself.
// Marking an area: the view goes to the plan from above, and the next drag on the floor draws it.
function marking(on) {
  state.marking = on;
  $("mark-area").setAttribute("aria-pressed", String(on));
  $("view").classList.toggle("marking", on);
  if (!on) return;
  if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.sel = -1; }
  state.sel = -1; state.more.clear();
  if (state.view !== "top") setView("top");
  window.roomPanels?.set(false, false);
  tell("Drag on the floor to mark an area. Esc stops.", 6000); draw();
}
// ---------- the room's shape ----------
// A room need not be a rectangle (Suhail, 1 Jan). From above, every corner is a handle to drag, every wall has a + that
// adds a corner, and a double click takes a corner away. The shape is room.outline, which the walls and floor already follow.
const CORNERS_MOST = 24;
const outlineNow = () => state.room.outline || [[0, 0], [state.room.w, 0], [state.room.w, state.room.d], [0, state.room.d]];
function crossing(o) {
  const n = o.length, side = (a, b, c) => (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]);
  for (let i = 0; i < n; i++) {
    const a = o[i], b = o[(i + 1) % n];
    if (Math.hypot(b[0] - a[0], b[1] - a[1]) < 0.29) return true;
    for (let j = i + 1; j < n; j++) {
      if (j === i + 1 || (i === 0 && j === n - 1)) continue;
      const c = o[j], d = o[(j + 1) % n];
      const s1 = side(a, b, c), s2 = side(a, b, d), s3 = side(c, d, a), s4 = side(c, d, b), on = (p, q, t) => Math.min(p[0], q[0]) - 1e-9 <= t[0] && t[0] <= Math.max(p[0], q[0]) + 1e-9 && Math.min(p[1], q[1]) - 1e-9 <= t[1] && t[1] <= Math.max(p[1], q[1]) + 1e-9;
      if (s1 * s2 < 0 && s3 * s4 < 0) return true;
      // Touching, or lying along each other, counts too. Two walls in one line that don't meet are fine.
      if ((Math.abs(s1) < 1e-9 && on(a, b, c)) || (Math.abs(s2) < 1e-9 && on(a, b, d)) || (Math.abs(s3) < 1e-9 && on(c, d, a)) || (Math.abs(s4) < 1e-9 && on(c, d, b))) return true;
    }
    // A corner folded flat on to its neighbour's wall.
    const p = o[(i + 2) % n];
    if (n > 3 && Math.abs(side(a, b, p)) < 0.02 && (p[0] - b[0]) * (a[0] - b[0]) + (p[1] - b[1]) * (a[1] - b[1]) > 0) return true;
  }
  return false;
}
function reform(o) {
  if (o.length < 3 || o.length > CORNERS_MOST || crossing(o)) return false;
  const w = Math.max(...o.map((c) => c[0])), d = Math.max(...o.map((c) => c[1]));
  if (w < 1.5 || d < 1.5) return false;
  state.room.outline = o; state.room.w = round(w); state.room.d = round(d);
  return true;
}
function shapeTo(kind) {
  const { w, d } = state.room, x = round(w / 2), y = round(d / 2);
  const o = kind === "l" ? [[0, 0], [w, 0], [w, y], [x, y], [x, d], [0, d]] : kind === "cut" ? [[0, 0], [w, 0], [w, round(d - Math.min(1.5, d / 3))], [round(w - Math.min(1.5, w / 3)), d], [0, d]] : [[0, 0], [w, 0], [w, d], [0, d]];
  if (reform(o)) { sfx("soft-keyboard-click", 0.5); draw(); }
}
// Common rooms to start from, then set each wall to match your own. Sizes: UK room guidance (a guest bedroom about
// 3.4 by 3 m, a main bedroom 4 by 4 m), a single garage about 6 by 3 m, and 6 by 6 m (20 by 20 ft) as a small studio.
const ROOMS = [
  ["Box room, 3 × 2 m", 3, 2, 2.4], ["Spare bedroom, 3.4 × 3 m", 3.4, 3, 2.4], ["Main bedroom, 4 × 4 m", 4, 4, 2.4], ["Living room, 5 × 4 m", 5, 4, 2.4],
  ["Room with a chimney breast, 4 × 3.6 m", 4, 3.6, 2.4, "breast"], ["L-shaped living room, 6 × 5 m", 6, 5, 2.4, "l"], ["Loft room, 5 × 3.5 m", 5, 3.5, 2.2],
  ["Single garage, 6 × 3 m", 6, 3, 2.4], ["Double garage, 6 × 6 m", 6, 6, 2.4], ["Garden office, 4 × 3 m", 4, 3, 2.3],
  ["Podcast room, 4 × 3 m", 4, 3, 2.6], ["Small studio, 6 × 6 m", 6, 6, 3], ["Studio, 8 × 6 m", 8, 6, 3.5], ["Large studio, 12 × 8 m", 12, 8, 4.5],
];
function roomTo(i) {
  const [name, w, d, h, kind] = ROOMS[i] || []; if (!name) return;
  const o = kind === "breast" ? [[0, 0], [w / 2 - 0.7, 0], [w / 2 - 0.7, 0.4], [w / 2 + 0.7, 0.4], [w / 2 + 0.7, 0], [w, 0], [w, d], [0, d]]
    : kind === "l" ? [[0, 0], [w, 0], [w, round(d * 0.6)], [round(w * 0.55), round(d * 0.6)], [round(w * 0.55), d], [0, d]] : [[0, 0], [w, 0], [w, d], [0, d]];
  if (!reform(o.map(([x, y]) => [round(x), round(y)]))) return;
  state.room.h = h; $("room-h").value = h;
  sfx("soft-keyboard-click", 0.5); mark(); draw();
  tell(`${name.split(",")[0]}: ${w} m wide, ${d} m deep, ${h} m high. Now set each wall to match yours.`, 4000);
}
function shaping(on) {
  if (!!state.shaping === on) return;
  state.shaping = on;
  $("shape-room").setAttribute("aria-pressed", String(on)); $("shape-bar").hidden = !on; $("corners").hidden = !on;
  if (on) {
    if (state.marking) marking(false);
    if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; }
    state.sel = -1; state.more.clear();
    if (state.view !== "top") setView("top");
    window.roomPanels?.set(false, false);
    state.room.outline = outlineNow().map(([x, y]) => [x, y]);
    state.zoom = Math.min(state.zoom, 0.68);   // a margin, so the corners at the edges can be reached and pulled outwards
    draw(); return;
  }
  // Done: the shape starts at the back left again, and a plain rectangle is just a rectangle.
  shapeHome();
  const o = state.room.outline || [];
  const { w, d } = state.room, same = (c, x, y) => Math.abs(c[0] - x) < 0.01 && Math.abs(c[1] - y) < 0.01;
  if (o.length === 4 && [[0, 0], [w, 0], [w, d], [0, d]].every(([x, y]) => o.some((c) => same(c, x, y)))) delete state.room.outline;
  for (const p of state.pieces) if (onWall(p)) toWall(p);
  $("room-w").value = state.room.w; $("room-d").value = state.room.d;
  const out = state.pieces.filter((p) => !onWall(p) && !inRoom(p.x, p.y)).length;
  mark(); draw();
  tell(out ? `The room has its new shape. ${out} ${out === 1 ? "thing is" : "things are"} outside it now: drag ${out === 1 ? "it" : "them"} back in.` : "The room has its new shape.", out ? 6000 : 2500);
}
// Back to starting at the back left: the shape and everything in it slide together.
function shapeHome() {
  const o = state.room.outline || []; if (!o.length) return;
  const lx = Math.min(...o.map((c) => c[0])), ly = Math.min(...o.map((c) => c[1]));
  if (Math.abs(lx) < 0.001 && Math.abs(ly) < 0.001) return;
  for (const c of o) { c[0] = round(c[0] - lx); c[1] = round(c[1] - ly); }
  for (const p of state.pieces) { p.x = round(p.x - lx); p.y = round(p.y - ly); }
  state.room.w = round(Math.max(...o.map((c) => c[0]))); state.room.d = round(Math.max(...o.map((c) => c[1])));
}
// A wall set to a length, as you would set a dimension in a drawing: it keeps its direction, its far end moves, and the
// wall after it slides along with that end, so only the wall beyond that one gets longer or shorter.
function wallTo(i, len) {
  const o = outlineNow().map((c) => [...c]), n = o.length, a = o[i], b = o[(i + 1) % n], c = o[(i + 2) % n];
  const was = Math.hypot(b[0] - a[0], b[1] - a[1]); if (!(was > 0) || !(len >= 0.3) || len > 20) return false;
  const dx = (b[0] - a[0]) / was * (len - was), dy = (b[1] - a[1]) / was * (len - was);
  b[0] = round(b[0] + dx); b[1] = round(b[1] + dy);
  if (n > 3) { c[0] = round(c[0] + dx); c[1] = round(c[1] + dy); }
  if (!reform(o)) return false;
  shapeHome();
  return true;
}
// The handles and the lengths follow the room as the view moves. Called with the other labels, every picture.
function cornersShow() {
  const box = $("corners"); if (!box || !state.shaping || !three) return;
  const o = outlineNow(), v = $("view"), n = o.length;
  if (box.children.length !== n * 2) {
    box.replaceChildren();
    for (let i = 0; i < n; i++) { const c = document.createElement("button"); c.type = "button"; c.className = "corner"; c.dataset.i = i; c.setAttribute("aria-label", `Corner ${i + 1}: drag to move, click twice to remove`); box.append(c); }
    for (let i = 0; i < n; i++) {
      const w = document.createElement("div"), len = document.createElement("button"), add = document.createElement("button");
      w.className = "wall"; w.dataset.i = i;
      len.type = "button"; len.className = "len"; len.dataset.i = i; len.title = "This wall's length. Click to type it.";
      add.type = "button"; add.className = "add"; add.dataset.i = i; add.textContent = "+"; add.title = "Add a corner in the middle of this wall";
      w.append(len, add); box.append(w);
    }
  }
  const at = (x, y) => { _edge.set(x, 0, y).project(three.camera); return [(_edge.x + 1) / 2 * v.clientWidth, (1 - _edge.y) / 2 * v.clientHeight]; };
  const put = (e, [x, y]) => { e.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px) translate(-50%, -50%)`; };
  o.forEach(([x, y], i) => {
    const [nx, ny] = o[(i + 1) % n], wall = box.children[n + i], long = Math.hypot(nx - x, ny - y), a = at(x, y), b = at(nx, ny);
    put(box.children[i], a); put(wall, [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2]);
    wall.hidden = Math.hypot(b[0] - a[0], b[1] - a[1]) < 46;
    wall.lastChild.hidden = n >= CORNERS_MOST || long < 0.7;
    if (!wall.classList.contains("typing")) { const t = `${Math.round(long * 100) / 100} m`; if (wall.firstChild.textContent !== t) wall.firstChild.textContent = t; }
  });
}
function cornersSet() {
  const box = $("corners"), at = new THREE.Vector2(), hit = new THREE.Vector3(), floor = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0), pick = new THREE.Raycaster();
  let held = null;
  const where = (e) => {
    const r = three.renderer.domElement.getBoundingClientRect();
    at.set((e.clientX - r.left) / r.width * 2 - 1, -(e.clientY - r.top) / r.height * 2 + 1);
    pick.setFromCamera(at, three.camera);
    return pick.ray.intersectPlane(floor, hit) ? [num(Math.round(hit.x * 10) / 10, 0, 20, 0), num(Math.round(hit.z * 10) / 10, 0, 20, 0)] : null;
  };
  // A wall's length, typed.
  const type = (wall) => {
    if (wall.classList.contains("typing")) return;
    const i = Number(wall.dataset.i), len = wall.firstChild, f = document.createElement("input");
    f.type = "number"; f.min = "0.3"; f.max = "20"; f.step = "0.1"; f.value = parseFloat(len.textContent); f.setAttribute("aria-label", "This wall's length, in metres");
    wall.classList.add("typing"); len.replaceChildren(f); f.focus(); f.select();
    let done = false;
    const end = (keep) => {
      if (done) return; done = true; wall.classList.remove("typing"); len.textContent = "";
      if (keep && f.value !== "") {
        if (wallTo(i, Number(f.value))) { sfx("soft-keyboard-click", 0.5); mark(); draw(); }
        else tell("That length doesn't work here: the walls would cross, or the room would be too small or too big.", 3500);
      }
      cornersShow();
    };
    f.addEventListener("keydown", (e) => { e.stopPropagation(); if (e.key === "Enter") end(true); else if (e.key === "Escape") end(false); });
    f.addEventListener("blur", () => end(true));
    f.addEventListener("pointerdown", (e) => e.stopPropagation());
  };
  box.addEventListener("click", (e) => { const len = e.target.closest(".len"); if (len && e.target === len) type(len.parentNode); });
  box.addEventListener("pointerdown", (e) => {
    const b = e.target.closest("button.corner, button.add"); if (!b || e.button) return;
    e.preventDefault();
    let i = Number(b.dataset.i);
    if (b.classList.contains("add")) {
      const o = outlineNow().map((c) => [...c]), a = o[i], n = o[(i + 1) % o.length];
      o.splice(i + 1, 0, [Math.round((a[0] + n[0]) * 5) / 10, Math.round((a[1] + n[1]) * 5) / 10]);
      if (o.length > CORNERS_MOST) return;
      state.room.outline = o; i += 1; sfx("soft-tap", 0.5); draw(); cornersShow();
      held = { i, moved: false, added: true }; box.setPointerCapture(e.pointerId); return;
    }
    held = { i, moved: false }; box.setPointerCapture(e.pointerId);
  });
  box.addEventListener("pointermove", (e) => {
    if (!held) return;
    const to = where(e); if (!to) return;
    const o = outlineNow().map((c) => [...c]);
    if (o[held.i][0] === to[0] && o[held.i][1] === to[1]) return;
    o[held.i] = to;
    if (reform(o)) { held.moved = true; draw(); }
  });
  // Two presses on one corner without moving it take it away. (The handles hold the pointer, so a plain dblclick never names one.)
  let last = { i: -1, at: 0 };
  const away = (i) => {
    const o = outlineNow().map((c) => [...c]);
    if (o.length <= 3) { tell("A room needs at least three corners."); return; }
    o.splice(i, 1);
    if (reform(o)) { sfx("soft-tap", 0.5); mark(); draw(); } else tell("That corner can't go: the walls would cross.");
  };
  const drop = (e) => {
    if (!held) return;
    const { i, moved, added } = held; held = null;
    if (moved || added) { sfx("soft-keyboard-click", 0.4); mark(); last = { i: -1, at: 0 }; return; }
    if (e.type === "pointerup" && last.i === i && e.timeStamp - last.at < 450) { last = { i: -1, at: 0 }; away(i); }
    else last = { i, at: e.timeStamp };
  };
  box.addEventListener("pointerup", drop); box.addEventListener("pointercancel", drop);
  $("shape-room").addEventListener("click", () => shaping(!state.shaping));
  $("shape-done").addEventListener("click", () => shaping(false));
  for (const k of ["l", "cut", "box"]) $(`shape-${k}`).addEventListener("click", () => { shapeTo(k); mark(); });
  ROOMS.forEach(([name], i) => { const o = document.createElement("option"); o.value = i; o.textContent = name; $("shape-rooms").append(o); });
  $("shape-rooms").addEventListener("change", () => { if ($("shape-rooms").value !== "") roomTo(Number($("shape-rooms").value)); $("shape-rooms").value = ""; });
  $("dim-s").addEventListener("click", () => shaping(true));
  addEventListener("keydown", (e) => { if (e.key === "Escape" && state.shaping) shaping(false); });
}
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
let shelfAt = "Cameras", shelfNow = () => {};
function shelf() {
  const box = $("shelf");
  let small = null;
  try { small = new THREE.WebGLRenderer({ antialias: false, alpha: true, preserveDrawingBuffer: true }); small.setSize(48, 48, false); } catch (e) { /* names only */ }
  const make = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; };
  const find = make("input", "find"), none = make("p", "none", "Nothing called that. Try another word."), top = make("div", "shelftop"), heads = make("div", "heads"), rows = make("div", "rows");
  find.type = "search"; find.id = "shelf-find"; find.placeholder = "Search everything"; find.autocomplete = "off";
  find.setAttribute("aria-label", "Search everything you can add");
  heads.setAttribute("role", "group"); heads.setAttribute("aria-label", "Kinds of piece");
  const parts = [], cards = [];
  for (const [heading, real, plain] of SHELF) {
    const stock = HAS.hire === "off" ? [] : real.filter(([, , m]) => IN_STOCK.has(oneOf(m)));
    if (!stock.length && !plain.length) continue;
    const b = make("button", "", heading); b.type = "button"; b.dataset.lot = heading;
    b.addEventListener("click", () => { shelfAt = heading; find.value = ""; rows.scrollTop = 0; show(); });
    heads.append(b);
    const part = { heading, b, lots: [] };
    const kinds = heading === "More kit" ? MORE_KEYS.map((k) => [k, stock.filter((o) => (CASES[k] || []).includes(o))]) : [["In stock at GORILLAGEAR", stock]];
    for (const [says, items] of [...kinds, [stock.length ? "Any make" : "", plain]]) {
      if (!items.length) continue;
      const lot = make("section", items !== plain ? "lot real" : "lot"), grid = make("div", "cards");
      if (says) lot.append(make("h3", "", says));
      lot.append(grid);
      for (const [kind, label = KINDS[kind][0], more] of items) grid.append(card(heading, kind, label, more));
      part.lots.push(lot); rows.append(lot);
    }
    parts.push(part);
  }
  function card(heading, kind, label, more) {
    const b = make("button"), text = make("span", "says"), real = hireOf(piece(kind, more)), one = oneOf(more);
    b.type = "button";
    if (small && !(kind === "block" && more && !(more.hire && kitBox(more.hire)))) {
      const scene = new THREE.Scene(), it = kind === "support" ? shape(piece(kind, more)) : outlined(shape(piece(kind, more))), cam = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.1, 100);
      lit(scene); scene.add(it);
      const size = new THREE.Box3().setFromObject(it), mid = size.getCenter(new THREE.Vector3());
      let r = size.getSize(new THREE.Vector3()).length() / 2 || 1;
      // A camera or light is looked at from close by: on the whole of its stand you can't tell one from another.
      if (GEAR[kind] && more?.type !== "tube") { r = kind === "camera" ? 0.42 : 0.78; if (more?.stand !== "boom") mid.y = size.max.y - r * 0.6; else r = size.getSize(new THREE.Vector3()).length() / 2; }
      cam.left = cam.bottom = -r; cam.right = cam.top = r;
      cam.position.set(mid.x + 20, mid.y + 14.1, mid.z + 20); cam.lookAt(mid); cam.updateProjectionMatrix();
      small.render(scene, cam); sixteen(small);
      // Copied onto a little canvas of its own, which every page's rules allow (a data: picture is refused in Studio).
      const pic = make("canvas", "thumb");  
      pic.width = small.domElement.width; pic.height = small.domElement.height;
      pic.getContext("2d").drawImage(small.domElement, 0, 0);
      b.append(pic); b.className = "pic"; if (!more) b.dataset.kind = kind;
    }
    const cost = make("small");
    text.append(make("b", "", label)); if (one) text.append(cost);
    b.append(text);
    const find = `${label} ${more?.hire && kind === "block" ? Object.keys(CASES).find((k) => CASES[k].some((o) => o[2] === more)) : kind} ${heading} ${real.map((k) => HIRE[k][0]).join(" ")} ${real.length ? "hire gorillagear stock" : "generic"}`.toLowerCase();
    // One of each in stock: once it is in the room, its card finds it instead of adding another.
    const prize = PRIZE_OF[kind];
    if (prize) { b.dataset.prize = prize[0]; const open = prizes.has(prize[0]); b.classList.toggle("locked", !open); b.title = open ? `You won this at pinball: ${prize[1]}.` : `A pinball prize. To win it: ${prize[1]}.`; }
    const pick = () => {
      if (prize && !prizes.has(prize[0])) { sfx("soft-tap", 0.5); tell(`${label} is a pinball prize. To win it: ${prize[1]}. Put a Pinball machine in the room, from Decor, and press Play.`, 6000); return; }
      const has = one && holder(one);
      if (!has) { take(kind, label, more); return; }
      state.more.clear(); state.sel = state.pieces.indexOf(has); if (has.kind === "camera") state.live = has.id; draw();
      tell(`${HIRE[one][0]} is in the room already, and there is only one. This is it.`, 4000);
    };
    dragOut(b, pick);
    b.addEventListener("click", pick);
    cards.push({ b, find, now: () => {
      if (!one) return;
      const has = !!holder(one) && !(state.carry && holder(one) === chosen());
      b.classList.toggle("used", has);
      const says = has ? "In the room" : `${pounds(HIRE[one][1])} a day`;
      if (cost.textContent !== says) cost.textContent = says;
    } });
    return b;
  }
  // One heading at a time. Typing looks through all of them, and Enter takes the first.
  function show() {
    const words = find.value.toLowerCase().split(/\s+/).filter(Boolean);
    for (const c of cards) c.b.hidden = !words.every((w) => c.find.includes(w));
    for (const p of parts) {
      p.b.setAttribute("aria-pressed", String(!words.length && p.heading === shelfAt));
      for (const lot of p.lots) lot.hidden = words.length ? !lot.querySelector("button:not([hidden])") : p.heading !== shelfAt;
    }
    rows.classList.toggle("many", !words.length && ["More kit", "Sound", "Lenses"].includes(shelfAt));
    rows.classList.toggle("found", !!words.length);
    none.hidden = !!rows.querySelector(".lot:not([hidden])");
  }
  find.addEventListener("input", () => { rows.scrollTop = 0; show(); });
  find.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { const b = rows.querySelector(".lot:not([hidden]) button:not([hidden])"); if (b) { b.click(); find.blur(); } }
    else if (e.key === "Escape") { find.value = ""; show(); find.blur(); }
    else return;
    e.preventDefault(); e.stopPropagation();
  });
  const build = make("button", "build", "Build a rig"); build.type = "button"; build.title = "Pick a lens, camera and tripod, or a light and its stand, and place it all in one go";
  build.addEventListener("click", () => builder.open(shelfAt === "Lights" ? "light" : "camera"));
  top.append(heads, build, find); rows.append(none);
  box.replaceChildren(top, rows);
  shelfNow = () => { for (const c of cards) c.now(); };
  shelfNow(); show();
  if (small) { small.dispose(); small.forceContextLoss(); }
}

// ---------- a game controller ----------
// An Xbox controller, or any with the usual layout, does what the keys and the mouse do. The page looks at it once for
// each picture drawn, and only while this window is the one in use.
// data-pad="none" on the page leaves a controller alone: where the page lives beside a prompter, the controller is the presenter's.
const PAD = { was: [], next: 0, at: 0, seen: -1, off: HAS.pad === "none" };
const padKey = (key, more = {}) => keys({ key, target: document.body, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, preventDefault() {}, asIs: true, ...more });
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
  if (!gp) { PADMOVE.fill(0); if (PAD.seen >= 0) { PAD.seen = -1; PAD.was = []; padSays(false); tell("Controller gone. The mouse and keys still work.", 3000); } return; }
  if (PAD.seen !== gp.index) { PAD.seen = gp.index; padSays(true, gp.id.replace(/\s*\(.*$/, "")); tell("Controller connected. Left stick moves the chosen piece, right stick turns the room. Open Keys for the rest.", 6000); rumble(0.5, 120); }
  const dt = Math.min(now - (PAD.at || now), 50) / 1000; PAD.at = now;
  const dead = (v) => (Math.abs(v) < 0.22 ? 0 : (v - Math.sign(v) * 0.22) / 0.78), down = padded(gp.buttons.map((b) => b.pressed || b.value > 0.5)), hit = (i) => down[i] && !PAD.was[i];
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
  if (state.view === "cam") {
    // Looking through a camera, the cross and the left stick move it, and the triggers take it closer and further.
    const v = [(down[15] ? 1 : 0) - (down[14] ? 1 : 0) || lx, (down[12] ? 1 : 0) - (down[13] ? 1 : 0), Math.abs(zoom) > 0.1 ? zoom : -ly];
    if (v.some(Boolean)) hands("pad");
    PADMOVE.splice(0, 3, ...v);
    if (rx || ry) { const c = onAir(); if (c && !fixed(c)) { c.at = 0; c.turn = ((c.turn + rx * dt * 45) % 360 + 360) % 360; c.tilt = num(c.tilt - ry * dt * 35, -90, 60, c.tilt); PADMOVE.aimed = true; pose(); } }
    else if (PADMOVE.aimed) { PADMOVE.aimed = false; mark(); draw(); }
    if (hit(0) || hit(1) || hit(10)) through();
    if (hit(3)) lockNext();
    if (hit(4) || hit(5)) { const cs = cameras(); cut((cs.indexOf(onAir()) + (hit(5) ? 1 : -1) + cs.length) % cs.length); }
    if (hit(8)) travel(-1);
    PAD.was = down;
    return;
  }
  PADMOVE.fill(0);
  const cross = [(down[15] ? 1 : 0) - (down[14] ? 1 : 0), (down[13] ? 1 : 0) - (down[12] ? 1 : 0)], push = Math.hypot(lx, ly);
  if (p && !state.carry && push && now >= PAD.next) { PAD.next = now + 260 - 200 * Math.min(1, push); padMove(lx, ly); }
  if (!push) PAD.next = Math.min(PAD.next, now);
  const n = state.pieces.length;
  if (n && (hit(4) || hit(5))) { state.sel = ((state.sel < 0 ? (hit(5) ? -1 : 0) : state.sel) + (hit(5) ? 1 : -1) + n) % n; state.more = new Set(); sfx("soft-tap", 0.6); draw(); }
  if (hit(0)) {            // A: what the piece does. With nothing chosen, the first piece.
    if (!p) { if (n) { state.sel = 0; draw(); } }
    else if (p.kind === "person") padKey("s");
    else if (p.kind === "camera") { if (state.view !== "cam") cut(cameras().indexOf(p)); through(); }
    else if (switches(p)) flick(p);
    else padKey("r");
  }
  if (hit(1)) padKey("Escape");                                // B: let go, or back out
  if (hit(2) && p) padKey("r", { shiftKey: !GEAR[p.kind] });   // X: turn it a little
  // Y with a mic set chosen clips one of its mics on the next person, camera or boom that has none: there is no pointer to click with.
  if (hit(3) && p && micSet(p)) { const q = state.pieces.find((o) => o !== p && takesMic(p, o) && o.mic !== p.id && !(o.kind === "camera" && MIC_SETS[p.hire] === "clip")) || state.pieces.find((o) => o.kind === "camera" && takesMic(p, o) && o.rx !== p.id); if (q) clipMic(p, q); else tell("Nothing left to clip it to."); }
  else if (hit(3) && p) copy();                                     // Y: another one the same
  if (p && !fixed(p) && (hit(12) || hit(13)) && !push) {       // up and down on the cross: higher and lower
    const by = hit(12) ? 0.05 : -0.05;
    if (p.base) raise(p, p.h + by); else if (p.kind !== "person") p.z = round(num(p.z + by, 0, 6, p.z));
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
  // Keys the person set for themselves are turned back into the usual ones here (binds.js), so the rest reads as it always did.
  const p = chosen(), raw = e.key.length === 1 ? e.key.toLowerCase() : e.key, kd = e.asIs ? raw : usualKey(raw, "drive"), k = e.asIs ? raw : usualKey(raw);
  // A slider you are on keeps its arrow keys.
  if (f.tagName === "INPUT" && f.type === "range" && raw.startsWith("Arrow")) return;
  if (state.view === "cam" && DRIVE[kd]) { drive(kd, true); hands("keys"); }
  else if (!k) return;
  else if (/^[1-9]$/.test(k)) cut(Number(k) - 1);
  else if (k === "c") through();
  else if (k === "l") { $("lock").checked = !state.lock; locked(); }
  else if (k === "m") $("mute").click();
  else if (k === "/") { window.roomPanels?.set(window.roomPanels.shown()[0], true); $("shelf-find")?.focus(); e.preventDefault(); }
  else if (k === "Escape") {
    if (state.aiming) { stopAiming(); tell(""); }
    else if (state.framing) { state.framing = 0; draw(); }
    else if (state.carry) { state.pieces.splice(state.sel, 1); state.sel = -1; state.carry = false; state.held = 0; draw(); }
    else if (state.view === "cam") setView(state.back);
    else if (dressing) { undress(); draw(); }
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
  else if (k === "o" && switches(p) && !fixed(p)) flick(p);
  else if (p.kind === "led strip" && p.fixed && k.startsWith("Arrow")) {
    if (k === "ArrowUp" || k === "ArrowDown") { if (shiftTo(p, (placeOf(p)?.i ?? 0) + (k === "ArrowUp" ? 1 : -1))) { sfx("soft-keyboard-click", 0.3); mark(); draw(); } }
    else tell("It runs the whole width of what it's on. Up and down change the row.", 3000);
  }
  else {
    const sq = free(p) || p.rests ? (e.shiftKey ? 0.01 : 0.05) : square() || 0.05, move = { ArrowLeft: [-sq, 0], ArrowRight: [sq, 0], ArrowUp: [0, -sq], ArrowDown: [0, sq] }[k];
    if (!move) return;
    const ox = p.x, oy = p.y, minds = free(p) && grounded(p) && !(p.kind === "person" && p.sat), inIt = minds ? blocker(p) : null;
    const ride = riders([p]);
    p.x = round(num(p.x + move[0], 0, state.room.w, p.x)); p.y = round(num(p.y + move[1], 0, state.room.d, p.y));
    // The arrows don't walk a tripod or a person into the furniture.
    const hits = minds && blocker(p);
    if (hits && hits !== inIt) { p.x = ox; p.y = oy; blip(160, 0.05); return; }
    sfx("soft-keyboard-click", 0.3);
    settle(p); ride(); rest(p);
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
let note = null;   // the note about hiring the studio, further down
// Little jokes for the curious (Suhail, 1 Jan: "a few lil inside jokes ... rewards the adventurous / curious user"). Each once a visit.
// ---------- The pinball machine, and what it wins you ----------
// The machine in the room is a plain cabinet drawn here. Scores never earn G Coins: the prizes are things to put in the
// room, and nothing else.
const PRIZE_OF = {
  "golden banana": ["pinball-100k", "score 1,000,000"], "prize snail": ["pinball-300k", "score 3,000,000"], "prize drone": ["pinball-750k", "score 8,000,000"],
  "prize raccoon": ["pinball-raccoon", "catch three raccoons in one game"], "jungle palm": ["pinball-king", "win the showdown with the gorilla"],
};
const prizes = new Set((() => { try { const v = JSON.parse(localStorage.getItem("gbpin.prizes") || "[]"); return Array.isArray(v) ? v : []; } catch (e) { return []; } })());
function prizeModels() {
  for (const [kind, [id]] of Object.entries(PRIZE_OF)) {
    const f = KINDS[kind][1];
    if (!models[f] && (prizes.has(id) || state.pieces.some((p) => p.kind === kind))) loadModel(f, () => { draw(); shelf(); });
  }
}
function prizeWon(q) {
  prizes.add(q.id);
  const kind = Object.keys(PRIZE_OF).find((k) => PRIZE_OF[k][0] === q.id);
  prizeModels(); shelf();
  if (kind) { pinWon.push(KINDS[kind][0]); if (!pinOn) pinTell(); }
}
const pinWon = [];
// Said back in the room, after the radio's own line, so it isn't lost behind the game.
function pinTell() { if (!pinWon.length) return; const what = pinWon.splice(0); setTimeout(() => tell(`Prize${what.length > 1 ? "s" : ""} won: ${what.join(", ")}. Yours to put in the room, under Collectibles in the Kit.`, 8000), 600); }
let pinOn = 0, pinMusic = false, pin = null, pinAsked = false, pinLast = 0;
// The cabinet you see is the glowing 3D machine, running its own show with no sound (Suhail, 2 Jan: "was better before, when
// it was glowing"). Only one is built, for the first machine in the room; any other stays the plain cabinet. Play opens the top-down game.
function pinInto(g, p) {
  const first = state.pieces.find((q) => q.kind === "pinball") || p;
  if (first.id !== p.id && !(state.carry && chosen() === p && state.pieces.filter((q) => q.kind === "pinball").length === 1)) return;
  if (!pin) {
    if (pinAsked) return; pinAsked = true;
    import("./pinball3d/show.js").then(({ loadMachine }) => loadMachine({ calm: CALM.matches }))
      .then((m) => { pin = m; pin.at = null; pin.root.traverse((o) => { o.userData.plain = true; }); for (const q of state.pieces) if (q.kind === "pinball") { const n = three.nodes.get(q.id); if (n) n.userData.key = ""; } draw(); })
      .catch((e) => { pinAsked = false; console.warn("The pinball machine didn't load", e); });
    return;
  }
  if (pin.at && pin.at !== g) pin.root.removeFromParent();
  g.userData.body.visible = false; g.add(pin.root); pin.at = g;
}
function pinFrame(now) {
  const dt = Math.min(0.1, Math.max(0, (now - pinLast) / 1000)); pinLast = now;
  if (!pin || !pin.at || pinOn || SHOOT || CALM.matches) return;
  pin.update(dt);
}
function pinShape(p) {
  const g = new THREE.Group(), legs = 0.62, deep = p.d * 0.86, tip = 0.11;
  const box = (w, h, d, c, x, y, z, rx = 0) => { const m = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), flat(c)); m.position.set(x, y, z); m.rotation.x = rx; g.add(m); return m; };
  box(p.w, 0.32, deep, "#2a1c96", 0, legs + 0.2, p.d * 0.07, tip);                                   // the cabinet
  box(p.w - 0.06, 0.02, deep - 0.08, "#1f7a4d", 0, legs + 0.37, p.d * 0.07, tip);                     // the jungle table under the glass
  for (const [x, z, c] of [[-0.12, -0.2, "#ffd93d"], [0.1, -0.05, "#ee8267"], [-0.05, 0.12, "#ffd93d"]]) { const b = new THREE.Mesh(new THREE.CylinderGeometry(0.04, 0.04, 0.03, 10), flat(c)); b.position.set(x, legs + 0.385 - z * tip, p.d * 0.07 + z); g.add(b); }
  box(p.w, p.h - 0.98, 0.18, "#4834e1", 0, 0.98 + (p.h - 0.98) / 2, -p.d / 2 + 0.09);                 // the back box
  box(p.w - 0.1, p.h - 1.12, 0.02, "#ffd93d", 0, 0.98 + (p.h - 0.98) / 2, -p.d / 2 + 0.19);           // its lit glass
  box(p.w - 0.22, 0.12, 0.022, "#15131f", 0, p.h - 0.2, -p.d / 2 + 0.192);                            // the score strip
  for (const x of [-1, 1]) box(0.03, 0.05, 0.05, "#ee8267", x * (p.w / 2 + 0.01), legs + 0.16, p.d / 2 - 0.1);   // flipper buttons
  for (const [x, z] of [[-1, -1], [1, -1], [-1, 1], [1, 1]]) box(0.05, legs + 0.1, 0.05, "#15131f", x * (p.w / 2 - 0.04), (legs + 0.1) / 2, z * (p.d / 2 - 0.06));
  g.userData.stand = true;
  return g;
}
// Playing opens the game's own page in a frame over the room (the game is a page of its own, and says when a prize is won,
// when the player leaves, and takes "mute"). It is only fetched when Play is pressed.
function pinPlay(p) {
  if (!p || p.kind !== "pinball" || SHOOT) return;
  if (hush) { tell("Studio is reading or recording, so the machine stays off for now.", 4000); return; }
  pinOn = p.id;
  pinMusic = $("mute").getAttribute("aria-pressed") === "true"; if (pinMusic) $("mute").click();
  const f = document.createElement("iframe");
  f.id = "pin-frame"; f.title = "Gorilla Box Pinball"; // Inside Studio a controller is the presenter's, for the prompter, so the game leaves it alone there.
  f.src = `${asset("pinball/index.html")}?room${$("sound").checked ? "" : "&quiet"}${HAS.pad === "none" ? "&nopad" : ""}`; f.allow = "fullscreen; gamepad";
  $("pinplay").replaceChildren(f); $("pinplay").hidden = false; document.body.classList.add("pinning");
  f.addEventListener("load", () => f.focus());
}
function pinLeave() {
  if (!pinOn) return;
  pinOn = 0;
  $("pinplay").replaceChildren(); $("pinplay").hidden = true; document.body.classList.remove("pinning");
  if (pinMusic && !hush && $("mute").getAttribute("aria-pressed") !== "true") $("mute").click();
  shade = true; size(); draw(); pinTell();
}
function pinSetUp() {
  window.addEventListener("message", (e) => {
    if (e.origin !== location.origin || !e.data || e.data.gbpin !== true || e.source !== $("pin-frame")?.contentWindow) return;
    if (e.data.event === "leave") pinLeave();
    else if (e.data.event === "prize" && Object.values(PRIZE_OF).some(([id]) => id === e.data.id)) prizeWon({ id: e.data.id });
  });
  // Esc in the room's own page (the frame has its own button) also comes back.
  window.addEventListener("keydown", (e) => { if (pinOn && e.code === "Escape") { e.stopImmediatePropagation(); pinLeave(); } }, true);
}

const eggs = new Set();
// The Gorilla Box's lights: its two side strips, the row under the door and the ring round its badge run through a few
// shows in turn, as the real box does. Colours only, so it costs next to nothing.
const BOX_PURPLE = [170, 60, 255], BOX_BANANA = [255, 217, 61], BOX_GREEN = [0, 255, 70], BOX_RED = [255, 40, 40];
function boxShow(now) {
  if (!three || CALM.matches) return;
  for (const p of state.pieces) {
    if (p.kind !== "gorilla box") continue;
    const g = three.nodes.get(p.id); if (!g) continue;
    let leds = g.userData.leds;
    if (!leds || leds.of !== g.children[0]) { leds = []; g.traverse((o) => { if (o.userData.led) leds.push(o); }); leds.of = g.children[0]; g.userData.leds = leds; }
    const t = now / 1000 + p.id * 1.7, show = Math.floor(t / 8) % 5, u = (t % 8) / 8;
    for (const o of leds) {
      const { at, up, ring } = o.userData.led;
      let c = BOX_PURPLE, k = 1;
      if (show === 0) k = 0.5 + 0.5 * Math.sin(t * 2.2 + (ring ? 1 : 0));
      else if (show === 1) { const fill = Math.min(1, u * 1.6); c = up <= fill ? BOX_BANANA : BOX_PURPLE; k = up <= fill ? 1 : 0.25; if (ring) { c = BOX_BANANA; k = at <= fill ? 1 : 0.2; } }
      else if (show === 2) { o.material.color.setHSL((at + t * 0.25) % 1, 1, 0.5); continue; }
      else if (show === 3) { const far = ((at - t * 0.45) % 1 + 1) % 1; k = 0.22; if (far > 0.82) { c = far > 0.96 ? [255, 255, 255] : BOX_BANANA; k = (far - 0.82) / 0.18; } }
      else { const left = 1 - u; c = left > 0.6 ? BOX_GREEN : left > 0.25 ? BOX_BANANA : BOX_RED; k = (ring ? at : up) <= left ? 1 : 0.08; }
      o.material.color.setRGB(c[0] / 255 * k, c[1] / 255 * k, c[2] / 255 * k, THREE.SRGBColorSpace);
    }
  }
}
// Nothing is made bigger than the room it stands in (Suhail, 1 Jan).
function tooBig(p) {
  if (p.kind === "door" || p.kind === "window") return false;
  const t = rad(p.turn || 0), c = Math.abs(Math.cos(t)), s = Math.abs(Math.sin(t)), r = state.room;
  return p.w * c + p.d * s > r.w + 0.001 || p.w * s + p.d * c > r.d + 0.001 || p.h > r.h + 0.001;
}
// A piece that grows stays inside the room: a side that was against a wall stays there, and the rest comes back in,
// so it grows into the room and never out through the wall. `was` is its footprint before: spanOf(p).
function spanOf(p) {
  const t = rad(p.turn || 0), c = Math.abs(Math.cos(t)), s = Math.abs(Math.sin(t)), hw = (p.w * c + p.d * s) / 2, hd = (p.w * s + p.d * c) / 2;
  return [p.x - hw, p.y - hd, p.x + hw, p.y + hd];
}
function inward(p, was) {
  if (p.kind === "door" || p.kind === "window" || p.fixed || p.rests) return;
  const { w, d } = state.room, now = spanOf(p), near = 0.06;
  let dx = 0, dy = 0;
  if (was[0] < near) dx = was[0] - now[0]; else if (was[2] > w - near) dx = was[2] - now[2];
  if (was[1] < near) dy = was[1] - now[1]; else if (was[3] > d - near) dy = was[3] - now[3];
  if (now[0] + dx < 0) dx = -now[0]; else if (now[2] + dx > w) dx = w - now[2];
  if (now[1] + dy < 0) dy = -now[1]; else if (now[3] + dy > d) dy = d - now[3];
  if (dx || dy) { p.x = round(p.x + dx); p.y = round(p.y + dy); }
}
function egg(id, text, how) {
  if (SHOOT || eggs.has(id)) return;
  eggs.add(id);
  setTimeout(() => { if (guide.quip(text, how)) sfx("low-bubble-pop", 0.3); else eggs.delete(id); }, 350);
}
function eggsNow() {
  const r = state.room, n = (f) => state.pieces.filter(f).length;
  if (r.w >= 20 && r.d >= 20) egg("hangar", "Twenty metres each way! That's not a studio, that's an aircraft hangar. Mind the echo.", "think");
  else if (r.w <= 1.5 && r.d <= 1.5) egg("crate", "Cosy. I've been shipped in bigger crates than this.", "think");
  if (n((p) => p.kind === "camera") >= 10) egg("cams", "Ten cameras? Somebody's got a very long edit coming. Not me.", "camera");
  const boxes = n((p) => p.kind === "gorilla box");
  if (boxes >= 2) egg("boxes", "Two Gorilla Boxes? Twice the kit. Twice the harmonica.", "thumb");
  const pins = n((p) => p.kind === "pinball");
  if (pins > 1) egg("pins", "Two machines? Only the first one's plugged in. I'm a janitor, not an electrician.", "think");
  else if (pins) egg("pinball", "A pinball machine! Choose it and press Play. Mind the raccoon, he's been after my kit for years.", "thumb");
  if (boxes === 1) egg("box", "That's my box! Kit goes in, a PIN gets it out. Three wrong PINs and I end up behind bars with a harmonica. Long story.", "thumb");
  if (n((p) => p.kind === "rubber duck") >= 5) egg("ducks", "Five ducks. At this point it's a pond.", "think");
  if (n((p) => p.kind === "bananas") >= 3) egg("bananas", "Now that's set dressing. Don't count them later.", "thumb");
  if (n((p) => p.kind === "car") && r.w < 6 && r.d < 6) egg("car", "Lovely car. How did you get it through the door?", "think");
  if (n((p) => p.kind === "person" && p.lying) >= 3) egg("nap", "Nobody's filming, then? Lovely. Wake me at wrap.", "thumb");
}
function mark() {
  if (state.carry) return;
  if (SHOOT) { hook.changed?.(); return; }
  eggsNow();   // nothing is kept here: Multicam is told what moved
  const s = whole();
  if (s === past[step]) return;
  note?.did();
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
  // Each wall's colour, and the floor's. A wall may be a list of colours instead: even upright stripes, left to right as you face it.
  const hex = (c) => (typeof c === "string" && /^#[0-9a-f]{6}$/i.test(c) ? c.toLowerCase() : null);
  const paint = (c) => hex(c) || (Array.isArray(c) && c.length >= 2 && c.length <= 16 && c.every(hex) ? c.map(hex) : null);
  for (const side of WALLS) { const c = paint(o?.walls?.[side]); if (c) (r.walls ||= {})[side] = c; }
  if (hex(o?.floor)) r.floor = hex(o.floor);
  return r;
}
// The colour boxes under The room show what each wall and the floor are. A striped wall shows its first stripe.
// Walls and floor are painted from a short row of swatches: pick what to paint, then the colour.
// One family: every colour is muted to the same strength, so any two sit well together and kit still stands out.
const PAINTS = ["#3b3650", "#625a78", "#ece3d2", "#cfc4b0", "#9a938c", "#34323d", "#c9a273", "#8c6246", "#b0604a", "#d98a66", "#dcb45c", "#8faa7e", "#5b9a8f", "#5f86ad", "#34466e", "#5a4bc4", "#8f7ad6", "#c98fa8"];
// Whole rooms in one press: back wall, the two sides, the front, and the floor.
const SCHEMES = [
  ["Midnight", "#34466e", "#3b3650", "#3b3650", "#34323d", "#625a78"],
  ["Warm studio", "#b0604a", "#ece3d2", "#ece3d2", "#cfc4b0", "#c9a273"],
  ["Sage", "#8faa7e", "#ece3d2", "#cfc4b0", "#ece3d2", "#8c6246"],
  ["Seaside", "#5b9a8f", "#ece3d2", "#5f86ad", "#ece3d2", "#c9a273"],
  ["Sunset", "#d98a66", "#dcb45c", "#c98fa8", "#34323d", "#8c6246"],
  ["Gorilla", "#5a4bc4", "#34323d", "#34323d", "#34323d", "#dcb45c"],
];
let painted_ = "back";
const paintOf = (what) => { const c = what === "floor" ? state.room.floor : state.room.walls?.[what]; return (Array.isArray(c) ? c[0] : c) || (what === "floor" ? FLOOR : WALL); };
function paints() {
  if (!$("paint-colours").children.length) return;
  for (const b of document.querySelectorAll("#paint-what button")) b.setAttribute("aria-pressed", String(b.dataset.what === painted_));
  const now = paintOf(painted_);
  for (const b of document.querySelectorAll("#paint-colours button")) b.setAttribute("aria-pressed", String(b.dataset.colour === now));
}
function painting() {
  for (const c of PAINTS) { const b = document.createElement("button"); b.type = "button"; b.dataset.colour = c; b.style.background = c; b.setAttribute("aria-label", c); b.setAttribute("aria-pressed", "false"); $("paint-colours").append(b); }
  for (const [name, back, left, right, front, floor] of SCHEMES) {
    const b = document.createElement("button"); b.type = "button"; b.textContent = name;
    for (const c of [back, left, floor]) { const dot = document.createElement("i"); dot.style.background = c; b.prepend(dot); }
    b.addEventListener("click", () => { state.room.walls = { back, left, right, front }; state.room.floor = floor; sfx("soft-tap", 0.7); paints(); mark(); draw(); });
    $("paint-schemes").append(b);
  }
  $("paint-what").addEventListener("click", (e) => { const b = e.target.closest("button"); if (!b) return; painted_ = b.dataset.what; sfx("soft-tap", 0.5); paints(); });
  $("paint-colours").addEventListener("click", (e) => {
    const b = e.target.closest("button"); if (!b) return;
    if (painted_ === "floor") state.room.floor = b.dataset.colour; else (state.room.walls ||= {})[painted_] = b.dataset.colour;
    sfx("soft-tap", 0.7); paints(); mark(); draw();
  });
  $("room-plain").addEventListener("click", () => { delete state.room.walls; delete state.room.floor; paints(); sfx("soft-tap", 0.6); mark(); draw(); });
  paints();
}
const WALLS = ["back", "left", "right", "front"], WALL = "#3b3650", FLOOR = "#625a78";
// Puts a saved room back. Any model files it names must be loaded already.
function load(o) {
  state.room = roomOf(o.room);
  $("room-w").value = state.room.w; $("room-d").value = state.room.d; $("room-h").value = state.room.h; paints();
  state.pieces = []; sat.clear(); measured.clear();
  for (const q of Array.isArray(o.pieces) ? o.pieces.slice(0, 80) : []) if (q && typeof q === "object") state.pieces.push(adopt(piece(q.kind, q)));
  state.live = Number.isInteger(o.live) ? o.live : 0;
  // 45% was what every room got by itself, so a room saved with it opens with its room lights off.
  state.dim = o.dim === 45 ? 0 : Math.round(num(o.dim, 0, 100, 0));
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
    try {
      const had = await soon(db.doc("sandbox/rigs").get()), all = had.exists ? JSON.parse(had.data().json) : [];
      for (const m of Array.isArray(all) ? all.slice(0, 12) : []) if (typeof m?.name === "string" && GEAR[m.rig?.kind]) mine.push({ name: m.name.slice(0, 40), rig: m.rig });
    } catch (e) { /* no saved rigs */ }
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
    if (p.fixed) p.fixed = ids.get(q.fixed) || 0;
    if (p.rests) { const on = ids.get(q.rests) || (byId(q.rests) && !all ? q.rests : 0); if (on) p.rests = on; else delete p.rests; }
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

// ---------- the rig builder ----------

const mine = [];   // rigs somebody saved: { name, rig }
const rigStore = () => { if (db && stored) db.doc("sandbox/rigs").set({ json: JSON.stringify(mine), at: Date.now() }).catch(() => {}); };
let still = null, stage = null;   // the builder's own small renderer and what is on its turntable, for as long as it is open
// The products there is a drawn picture of, by product id (kit-pictures/).
const KIT_PICTURES = new Set([3628, 5184, 4802, 4725, 3620, 3621, 3619, 4804, 4806, 3613, 4722, 4654, 3653, 3655, 3651, 4780, 4446, 4727, 5116, 5114, 5115, 5117, 3642, 5148, 3640, 3641, 4747, 4749, 4428, 3632, 5359]);
const RIG = ["hire", "prompter", "lens", "range", "stop", "glass", "base", "baseKit", "slider", "gimbal", "h", "tilt", "rail", "reach", "type", "spread", "power", "colour", "soft", "topMic"];
const rigOf = (p) => Object.fromEntries([["kind", p.kind], ...RIG.filter((k) => p[k] !== undefined).map((k) => [k, p[k]])]);
const builder = rigBuilder({
  shop: { items: HIRE, stock: IN_STOCK, off: HAS.hire === "off", used: (k, id) => usedBy(k, id), cams: HIRE_CAMS, lights: HIRE_LIGHTS, ownLens: OWN_LENS, light: (t) => LIGHTS[t] || LIGHTS.softbox, pictures: KIT_PICTURES, spread: (t) => Math.min(LIGHTS[t][1], 120), bundle: (k) => HIRE[`${k}Kit`][1] - HIRE[k][1] },
  room: {
    start: (kind, more) => piece(kind, more),
    ceiling: () => state.room.h,
    keys: hireOf,
    tick: () => { sfx("metal-latch", 0.55); sfx("clean-mouth-pop", 0.35, 0.06, 1.2); },
    asset,
    mine: () => mine,
    save: (rig, called) => { const base = String(called || (rig.hire ? HIRE[rig.hire][0] : rig.kind === "camera" ? "Camera" : "Light")).slice(0, 28), n = mine.filter((m) => m.name.startsWith(base)).length; mine.push({ name: n ? `${base} ${n + 1}` : base, rig: rigOf(rig) }); if (mine.length > 12) mine.shift(); rigStore(); sfx("glockenspiel-chime", 0.6); },
    forget: (m) => { mine.splice(mine.indexOf(m), 1); rigStore(); },
    place: (rig, called) => take(rig.kind, "rig", { ...rigOf(rig), name: fresh(rig.kind, called || (rig.hire ? HIRE[rig.hire][0] : "")) }),
    change: (id, rig, called) => {
      const p = byId(id);
      if (!p) return;
      const wasBase = p.base, was = p.hire;
      state.runs.delete(id);
      Object.assign(p, rigOf(rig));
      if (rig.slider && p.along === undefined) p.along = Math.round(p.turn) % 360;
      if (p.base === "boom" && wasBase !== "boom") p.swing = Math.round(p.turn) % 360;
      if (was !== p.hire) { const v = p.hire, auto = new RegExp(`^(${p.kind}|${(was ? HIRE[was][0] : "-").replace(/[.*+?^${}()|[\]\\]/g, "\\$&")})( \\d+)?$`, "i"); if (auto.test(p.name)) { p.name = ""; p.name = fresh(p.kind, v ? HIRE[v][0] : ""); } }
      if (called) { p.name = ""; p.name = fresh(p.kind, called); }
      rigged(p, p); rest(p); bump(p, true);
      if (p.topMic) topMic(p);
      sfx("metal-latch", 0.8); mark(); draw();
    },
    // The rig on a turntable: it turns slowly, and lands with a bounce when a part changes.
    draw: (canvas, rig, pop) => {
      try { still ||= new THREE.WebGLRenderer({ antialias: false, alpha: true, preserveDrawingBuffer: true }); } catch (e) { return; }
      const W = 176, H = 220, scene = new THREE.Scene(), spin = new THREE.Group(), it = outlined(gearShape({ ...rig, turn: 0, on: true }, state.room.h, rig.kind === "light" ? glow({ ...rig, on: true }) : "")), cam = new THREE.OrthographicCamera(-1, 1, 1, -1, 0.1, 100);
      if (rig.kind === "camera" && rig.topMic && it.userData.head) shotgunOn(it.userData.head, true);
      if (stage) stage.it.traverse((o) => { o.geometry?.dispose(); });
      lit(scene); spin.add(it); scene.add(spin);
      const fill = new THREE.DirectionalLight("#ffffff", 1.5); fill.position.set(-3, 2, 8); scene.add(fill);
      still.setSize(W, H, false);
      it.updateMatrixWorld(true);
      const box = new THREE.Box3().setFromObject(it);
      // Hung from the ceiling, only the end of the pole matters.
      if (rig.base === "ceiling") box.max.y = Math.min(box.max.y, rig.h + 0.5);
      // Framed for every way it can face, so it doesn't swim about as it turns.
      // Close on what tells one rig from another: the camera or lamp, what carries it, and the top of its stand.
      const low = rig.base === "none" || rig.base === "ceiling" ? box.min.y : Math.max(box.min.y, rig.h - lifts(rig) - 0.62), top = rig.base === "ceiling" ? Math.min(box.max.y, rig.h + 0.5) : box.max.y;
      const head = new THREE.Box3().setFromObject(it.userData.head || it), far = Math.max(0.34, Math.hypot(head.min.x, head.min.z), Math.hypot(head.min.x, head.max.z), Math.hypot(head.max.x, head.min.z), Math.hypot(head.max.x, head.max.z), rig.slider ? (rig.rail || 0.46) / 2 + 0.06 : 0);
      const tall = top - low, half = Math.max(tall / 2 * 1.5 + 0.06, far * 1.1 * H / W), mid = (top + low) / 2 - half * 0.14;
      if (rig.base === "none") { const disc = new THREE.Mesh(new THREE.CylinderGeometry(far * 0.95, far * 0.95, 0.03, 40), flat("#4a3d8a")); disc.position.y = -0.016; disc.userData.plain = true; spin.add(disc); }
      cam.top = half; cam.bottom = -half; cam.left = -half * W / H; cam.right = half * W / H;
      cam.position.set(0, mid + 7, 22); cam.lookAt(0, mid, 0); cam.updateProjectionMatrix();
      canvas.width = W; canvas.height = H;
      const going = !!stage;
      stage = { canvas, scene, cam, spin, it, at: performance.now(), pop: pop && !CALM.matches, angle: stage?.angle ?? 0.5, seen: performance.now() };
      const frame = (now) => {
        if (!stage || !still) return;
        const t = (now - stage.at) / 1000, dt = Math.min(0.1, (now - stage.seen) / 1000); stage.seen = now;
        if (!CALM.matches) stage.angle += dt * 0.7;
        const s = stage.pop && t < 0.7 ? 1 - 0.16 * Math.exp(-6 * t) * Math.cos(17 * t) : 1;
        // It sways from one side of its front to the other, so the lens is always in sight.
        stage.spin.rotation.y = 0.15 + 0.85 * Math.sin(stage.angle); stage.spin.scale.set(1 + (1 - s) * 0.5, s, 1 + (1 - s) * 0.5);
        still.render(stage.scene, stage.cam); sixteen(still);
        const c = stage.canvas.getContext("2d"); c.clearRect(0, 0, W, H); c.drawImage(still.domElement, 0, 0);
        stage.raf = CALM.matches ? 0 : requestAnimationFrame(frame);
      };
      if (!going || CALM.matches) frame(performance.now());
    },
    drop: () => { if (stage) { cancelAnimationFrame(stage.raf); stage.it.traverse((o) => { o.geometry?.dispose(); }); stage = null; } if (still) { still.dispose(); still.forceContextLoss(); still = null; } },
  },
});
function editRig(p) {
  if (!GEAR[p.kind]) return;
  if (fixed(p)) { tell(lockedSays(p, "change this one")); return; }
  builder.open(p.kind, { ...bare(p) }, p.id);
}

// ---------- handles beside the chosen piece, and moving a camera while you look through it ----------

// How high something may go, and how low: a rig can't go lower than its parts are tall.
function raise(p, h) {
  if (p.base === "none") { tip("nostand", "It has no stand to raise. Press Rig to put it on a tripod."); return false; }
  const was = p.h;
  p.h = round(num(h, Math.max(0.15, low(p) + (p.base ? 0.12 : 0)), Math.max(0.5, state.room.h - p.z - 0.1), p.h));
  return p.h !== was;
}
// Everything turns to any angle (Suhail, 31 Dec: "I want to rotate a chair at an angle, but I can't"). Furniture
// catches gently at the straight ones and the half way ones as it is dragged round.
const turnsBy = () => 1;
const caught = (p, to) => { if (free(p)) return to; const near = Math.round(to / 45) * 45; return Math.abs(to - near) <= 4 ? near : to; };
// Turns a piece to face this way, with whatever stands on it. A slider's rail turns with the camera on it.
function turnTo(p, to) {
  const by = to - facesAt(p);
  if (!by) return false;
  byHand.add(p);
  const ride = riders([p]);
  if (railed(p)) { p.along = to; if (!p.at) p.turn = ((p.turn + by) % 360 + 360) % 360; }
  else { p.turn = to; if (canPoint(p)) p.at = 0; if (p.kind === "support" && p.base === "boom") p.swing = ((Math.round(p.swing + by) % 360) + 360) % 360; }
  ride();
  return true;
}
// A sofa is as long as its seats: one, two, three. Each cushion keeps its size.
const SOFA_MOST = 26;   // 19.4 m, the widest a piece can be
const seatsOf = (p) => Math.max(1, Math.round((p.w - 2 * Math.min(0.22, p.w * 0.12)) / 0.75));
const TVS = [[32, 0.73, 0.47], [43, 0.97, 0.6], [50, 1.12, 0.69], [55, 1.23, 0.75], [65, 1.45, 0.87], [75, 1.67, 1], [85, 1.89, 1.12]];
const BEDS = [["Single", 0.9, 1.9], ["Double", 1.35, 1.9], ["King", 1.5, 2], ["Super king", 1.8, 2]];
const SIZED = { "corner sofa": 1, bed: 1, desk: 1, "corner desk": 1, table: 1, "coffee table": 1, "round table": 1, bedside: 1, shelves: 1, shelving: 1, cabinet: 1, "tv unit": 1, rug: 1, "round rug": 1, area: 1, block: 1 };
// The few sizes of a piece that can be changed beside it in the room: [what, how it reads now, what a step up or down does].
function sizers(c) {
  if (!c || c.file || fixed(c)) return [];
  const m = (v) => `${v.toFixed(v < 1 ? 2 : 1)} m`, nearest = (list, w) => list.reduce((b, t, i) => (Math.abs(t[1] - w) < Math.abs(list[b][1] - w) ? i : b), 0);
  const grow = (k, lo, hi, by = 0.1) => (n) => { c[k] = round(num(Math.round((c[k] + n * by) / by) * by, lo, hi, c[k])); };
  if (c.kind === "sofa") return [["Seats", String(seatsOf(c)), (n) => { c.w = round(0.44 + Math.max(1, Math.min(SOFA_MOST, seatsOf(c) + n)) * 0.73); }]];
  if (c.kind === "tv") { const i = nearest(TVS, c.w); return [["Size", `${TVS[i][0]} in`, (n) => { const t = TVS[Math.max(0, Math.min(TVS.length - 1, i + n))]; c.w = t[1]; c.h = t[2]; }]]; }
  if (c.kind === "bed") { const i = nearest(BEDS, c.w); return [["Size", BEDS[i][0], (n) => { const t = BEDS[Math.max(0, Math.min(BEDS.length - 1, i + n))]; c.w = t[1]; c.d = t[2]; }]]; }
  if (!SIZED[c.kind]) return [];
  const round1 = c.kind === "round table" || c.kind === "round rug", flat = floored(c);
  const out = round1 ? [["Size", m(c.w), (n) => { grow("w", 0.4, 4)(n); c.d = c.w; }]] : [["Length", m(c.w), grow("w", 0.3, 8)], ["Depth", m(c.d), grow("d", 0.2, 8)]];
  if (!flat) out.push(["Height", m(c.h), grow("h", 0.2, Math.min(3, state.room.h), 0.05)]);
  if (c.kind === "shelving") out.push(["Shelves", String(c.shelves), (n) => { c.shelves = Math.max(1, Math.min(10, c.shelves + n)); }]);
  if (c.kind === "corner desk") out.push(["Corner", c.corner === "left" ? "Left" : "Right", () => { c.corner = c.corner === "left" ? "right" : "left"; }]);
  return out;
}
// Line the chosen piece up in the room: the middle, the middle of a wall, or a corner (Suhail, 1 Jan: "an align button,
// like in Photoshop"). ax and ay are 0, 1 or 2: left, middle, right and back, middle, front. Its turn stays as it is.
function lineUp(p, ax, ay) {
  if (!p || fixed(p)) return;
  const t = rad(p.turn), c = Math.abs(Math.cos(t)), s = Math.abs(Math.sin(t)), hx = (p.w * c + p.d * s) / 2, hy = (p.w * s + p.d * c) / 2, { w, d } = state.room;
  const ride = riders([p]);
  p.x = round([Math.min(hx, w / 2), w / 2, Math.max(w - hx, w / 2)][ax]); p.y = round([Math.min(hy, d / 2), d / 2, Math.max(d - hy, d / 2)][ay]);
  ride(); settle(p, true);
  sfx("soft-keyboard-click", 0.4); mark(); draw();
}
function resize(p, i, by) {
  const z = p && sizers(p)[i];
  if (!z) return;
  const ride = riders([p]), was = JSON.stringify(p), grew = by > 0, span = spanOf(p);
  z[2](by);
  if (grew && tooBig(p)) {
    Object.assign(p, JSON.parse(was));
    tell("That's as big as this room allows.", 1800);
    egg("big", "Any bigger and it won't fit in the room. I've tried that with a sofa once. Never again.", "think");
    return;
  }
  if (p.kind === "sofa") { const n = seatsOf(p); if (n >= SOFA_MOST) egg("sofa-most", "That's as long as they come. Any longer and it needs planning permission.", "think"); else if (n > 6) egg("sofa", `${n} seats? Who's coming round, the whole troop? I'm not carrying that up the stairs.`, "cheer"); }
  inward(p, span);
  ride(); settle(p, true);
  sfx("soft-keyboard-click", 0.4); mark(); draw();
}

// Dragging something out of a menu and into the room: it is picked up once the pointer has moved a little, follows the
// pointer over the room, and is put down where the button is let go. A plain click still picks it up, to be put down by a click.
function dragOut(b, start, when = () => true) {
  let from = null, skip = false;
  const room = () => three?.renderer.domElement, over = (e) => { const c = room(); return !!c && document.elementFromPoint(e.clientX, e.clientY) === c; };
  const send = (e) => room()?.dispatchEvent(new PointerEvent("pointermove", { clientX: e.clientX, clientY: e.clientY, pointerId: e.pointerId, pointerType: e.pointerType, bubbles: true }));
  b.addEventListener("pointerdown", (e) => {
    const t = when(e);
    if (e.button || !t || !three) return;
    from = { x: e.clientX, y: e.clientY, id: e.pointerId, out: false, t };
    try { b.setPointerCapture(e.pointerId); } catch (err) { /* it still works as a click */ }
  });
  b.addEventListener("pointermove", (e) => {
    if (!from || e.pointerId !== from.id) return;
    if (!from.out) {
      if (Math.hypot(e.clientX - from.x, e.clientY - from.y) < 10) return;
      from.out = true;
      start(from.t);
    }
    if (state.carry) send(e);
  });
  const end = (e) => {
    const f = from; from = null;
    if (!f || !f.out) return;
    skip = true; setTimeout(() => { skip = false; }, 0);
    if (!state.carry) return;
    if (e.type === "pointerup" && over(e)) { send(e); land(chosen()); }
    else { state.pieces.splice(state.sel, 1); state.sel = -1; state.carry = false; state.held = 0; draw(); }
  };
  b.addEventListener("pointerup", end);
  b.addEventListener("pointercancel", end);
  b.addEventListener("click", (e) => { if (skip) { e.stopImmediatePropagation(); e.preventDefault(); } }, true);
}

// ---------- filling a set of shelves, close up ----------
// The view turns to face one piece of furniture and fills the screen with it. A tray along the bottom has what goes on it,
// and its sizes. Nothing about it is saved: it is only a way of looking.
const DRESS_WITH = ["led strip", "books", "small plant", "table lamp", "speaker", ...COLLECT];
const dressable = (q) => !!q && !GEAR[q.kind] && q.kind !== "person" && q.kind !== "support" && !puts(q) && q.kind !== "led strip" && !onWall(q) && q.h >= 0.3 && (racks(q) || rowsOf(q).length > 0);
function dress(q) {
  if (!dressable(q) || state.view === "cam") return;
  if (state.carry) { state.pieces.splice(state.sel, 1); state.carry = false; state.held = 0; }
  dressing = q.id; state.sel = state.pieces.indexOf(q); state.more.clear();
  // Shelves are filled from the front. A desk or a table is easier from above.
  dressTop = !racks(q) && rowsOf(q).length <= 1;
  if (state.view !== "angle") state.view = "angle";
  state.zoom = 1; state.pan.x = state.pan.y = 0;
  EYE.glide = true; EYE.at = 0;
  document.body.classList.add("dressing");
  sfx("quick-air-whoosh", 0.35);
  tray(); draw();
}
function undress() {
  if (!dressing) return;
  dressing = 0;
  document.body.classList.remove("dressing");
  $("dress").hidden = true;
  if (three) { EYE.glide = true; EYE.at = 0; }
}
// A short row of colours to press, the same ones as in the Room menu (Suhail, 2 Jan: "i should be able to change the LED strip colours here").
const PAINT_ROW = () => [...document.querySelectorAll("#swatches button")].map((b) => [b.dataset.colour, b.title]);
function colourRow(box, now) {
  if (!box.childElementCount) box.append(...PAINT_ROW().map(([c, says]) => { const b = document.createElement("button"); b.type = "button"; b.dataset.scol = c; b.title = says; b.setAttribute("aria-label", says); b.style.background = c; return b; }));
  for (const b of box.children) { const on = String(b.dataset.scol === now); if (b.getAttribute("aria-pressed") !== on) b.setAttribute("aria-pressed", on); }
}
function tray() {
  const q = byId(dressing), box = $("dress");
  if (!q) { box.hidden = true; return; }
  box.hidden = false;
  const make = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; };
  const sizes = sizers(q), key = `${q.id}|${sizes.map((z) => z[0]).join()}|${fixed(q)}|${dressTop}|${racks(q)}`;
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    const head = make("div", "dresshead"), done = make("button", "primary", "Done"), things = make("div", "dressthings"), dials = make("div", "dressdials");
    done.type = "button"; done.dataset.done = "1";
    const turn = make("button", "plain", dressTop ? "From the front" : "From above");
    turn.type = "button"; turn.dataset.turn = "1";
    head.append(make("b", "dressname"), make("span", "", dressTop ? "Drag something onto it, or click one and then click where it goes." : racks(q) ? "Drag something onto a shelf, or click one and then click the shelf." : "Drag something onto it, or click one and then click where it goes."), turn, done);
    for (const kind of DRESS_WITH) {
      const b = make("button"), from = document.querySelector(`#shelf button[data-kind="${kind}"] canvas`);
      b.type = "button"; b.dataset.take = kind;
      if (from) { const pic = make("canvas", "thumb"); pic.width = from.width; pic.height = from.height; pic.getContext("2d").drawImage(from, 0, 0); b.append(pic); }
      b.append(make("span", "", KINDS[kind][0]));
      things.append(b);
    }
    sizes.forEach(([what], i) => {
      const d = make("div", "dial"), arrow = (by, text, says) => { const a = make("button", "", text); a.type = "button"; a.dataset.dsize = i; a.dataset.by = by; a.setAttribute("aria-label", `${what}: ${says}`); return a; };
      d.append(make("small", "", what), arrow(-1, "−", "less"), make("b"), arrow(1, "+", "more"));
      dials.append(d);
    });
    const cols = make("div", "dresscols"); cols.append(make("small", "", "LED strips"), make("div", "swatches"));
    box.replaceChildren(head, things, cols, dials);
  }
  const lit = stripsOn(q), cols = box.querySelector(".dresscols");
  if (cols.hidden !== !lit.length) cols.hidden = !lit.length;
  if (lit.length) colourRow(cols.querySelector(".swatches"), lit.every((p) => p.colour === lit[0].colour) ? lit[0].colour : "");
  const name = box.querySelector(".dressname"); if (name.textContent !== q.name) name.textContent = q.name;
  sizes.forEach(([, says], i) => { const b = box.querySelectorAll(".dial b")[i]; if (b && b.textContent !== says) b.textContent = says; });
}
let pulling = null;   // a handle being dragged: { what, id, y, x, from }
function handles(c) {
  const box = $("pulls"), knob = $("spin"), many = state.more.size > 1 || (c && picked().length > 1), can = c && !fixed(c) && !many && !state.aiming && !state.naming;
  const row = can ? placeOf(c) : null, lift = can && ((!!c.base && c.base !== "none") || !!row), tilt = can && !!GEAR[c.kind], turn = can && !onWall(c) && state.view !== "front" && state.view !== "cam" && !(c.kind === "led strip" && c.fixed);
  const align = can && !row && !onWall(c) && !c.sat && !(c.kind === "led strip" && c.fixed) && state.view !== "cam";
  const sizes = can ? sizers(c) : [], power = !!c && !many && !state.aiming && !state.naming && switches(c);
  // They step aside while the framing grid is open: it takes the same space beside the piece.
  // Out of the way until Settings is pressed on the piece's bar, and while the framing grid is open.
  const aside = !!c && (state.framing === c.id || state.open !== c.id);
  if (box.hidden !== !((lift || tilt || power || align || sizes.length) && !aside)) box.hidden = !((lift || tilt || power || align || sizes.length) && !aside);
  if ($("pull-a").hidden !== !align) $("pull-a").hidden = !align;
  if (knob.hidden !== !turn) knob.hidden = $("spin-l").hidden = $("spin-r").hidden = !turn;
  if (three.dial) three.dial.visible = !!turn;
  if (!can && !power) return;
  const v = $("view"), W = v.clientWidth, H = v.clientHeight;
  if (lift || tilt || power || align || sizes.length) {
    $("pull-h").hidden = !lift; $("pull-t").hidden = !tilt; $("pull-r").hidden = !turn; $("pull-p").hidden = !power;
    const glows = power && (c.kind === "led strip" || c.kind === "light");
    if ($("pull-c").hidden !== !glows) $("pull-c").hidden = !glows;
    if (glows) colourRow($("pull-c").querySelector(".swatches"), c.colour);
    if (power) {
      const pr = $("pull-p-range"), lit = c.on !== false;
      if (pulling?.what !== "p" && Number(pr.value) !== c.power) pr.value = c.power;
      if ($("pull-p-says").textContent !== `${c.power}%`) $("pull-p-says").textContent = `${c.power}%`;
      if ($("pull-on").getAttribute("aria-pressed") !== String(lit)) $("pull-on").setAttribute("aria-pressed", String(lit));
    }
    // A stepper for each size, made again only when there are other ones to show.
    const held = $("sizes"), key = `${c.id}|${sizes.map((z) => z[0]).join()}`;
    if (held.dataset.key !== key) {
      held.dataset.key = key;
      held.replaceChildren(...sizes.map(([what], i) => {
        const d = document.createElement("div"), t = document.createElement("small"), b = document.createElement("b");
        d.className = "pull size"; t.textContent = what;
        const arrow = (by, text, says) => { const a = document.createElement("button"); a.type = "button"; a.textContent = text; a.dataset.size = i; a.dataset.by = by; a.setAttribute("aria-label", `${what}: ${says}`); return a; };
        d.append(t, arrow(1, what === "Corner" ? "⇄" : "+", what === "Corner" ? "the other side" : "more"), b, ...(what === "Corner" ? [] : [arrow(-1, "−", "less")]));
        return d;
      }));
    }
    sizes.forEach(([, says], i) => { const b = held.children[i].querySelector("b"); if (b.textContent !== says) b.textContent = says; });
    const what = !row ? "Height" : c.kind === "led strip" && !racks(row.q) ? "Row" : "Shelf", label = $("pull-h").querySelector("small");
    if (label.textContent !== what) label.textContent = what;
    const says = row ? `${row.i + 1} of ${row.n}` : `${c.h.toFixed(2)} m`, leans = `${Math.round(c.tilt || 0)}°`, faces = `${Math.round(turn ? facesAt(c) : 0)}°`;
    const put = (id, text) => { const e = $(id); if (document.activeElement !== e && e.value !== text) e.value = text; };
    put("pull-h-says", says); put("pull-t-says", leans); put("pull-r-says", faces);
    // The slider goes as far as the stand does: from as low as it folds to just under the ceiling, or from the bottom shelf to the top.
    const range = $("pull-h-range"), lo = row ? 1 : Math.max(0.15, low(c) + (c.base ? 0.12 : 0)), hi = row ? row.n : Math.max(0.5, state.room.h - c.z - 0.1);
    if (lift && pulling?.what !== "h") { range.min = lo; range.max = hi; range.step = row ? 1 : 0.01; range.value = row ? row.i + 1 : c.h; }
    $("pull-t-dial").style.setProperty("--a", `${-(c.tilt || 0)}deg`); $("pull-r-dial").style.setProperty("--a", `${(turn ? facesAt(c) : 0) - 90}deg`);
    // To the right of what is on the stand, half way up it.
    const g = three.nodes.get(c.id), b = new THREE.Box3().setFromObject(g.userData.body), p = new THREE.Vector3(); let right = -1e9;
    for (const x of [b.min.x, b.max.x]) for (const y of [b.min.y, b.max.y]) for (const z of [b.min.z, b.max.z]) { p.set(x, y, z).project(three.camera); right = Math.max(right, (p.x + 1) / 2 * W); }
    p.set(c.x, c.z + c.h * 0.75, c.y).project(three.camera);
    const wide = box.offsetWidth || 130, x = right + 14 + wide > W - 6 ? 2 * (c.x, (new THREE.Vector3(c.x, c.z + c.h, c.y).project(three.camera).x + 1) / 2 * W) - right - 14 - wide : right + 14;
    if (!pulling) {
      // Beside the piece, and clear of its buttons, the camera's little picture and the row of cameras: on its other
      // side if this one is taken, and above whatever is in the way if both are.
      // In the same one place as the buttons: straight above them.
      const high = box.offsetHeight || 120, bar = boxOf($("tools")) || { l: W / 2, r: W / 2, t: H - 60 };
      const best = { l: Math.max(6, Math.min(W - wide - 6, (bar.l + bar.r) / 2 - wide / 2)), t: Math.max(4, bar.t - 10 - high) };
      box.style.left = `${best.l}px`; box.style.top = `${best.t}px`;
    }
  }
  if (turn) {
    // A ring on the floor round its foot, with a knob on the side it faces. Drag the knob round.
    const r = Math.max(0.42, Math.hypot(c.w, c.d) / 2 * (free(c) ? 0.8 : 1) + 0.16), a = rad(facesAt(c)), f = c.base === "boom" ? { x: c.x, y: c.y } : c;
    if (!three.dial) {
      three.dial = new THREE.Mesh(new THREE.RingGeometry(0.97, 1, 56), new THREE.MeshBasicMaterial({ color: "#d6c9ff", side: THREE.DoubleSide, depthTest: false, transparent: true, opacity: 0.75 }));
      three.dial.rotation.x = -Math.PI / 2; three.dial.renderOrder = 4; three.dial.layers.set(1); three.dial.raycast = () => {};
      three.scene.add(three.dial); three.dial.visible = true;
    }
    three.dial.position.set(f.x, (c.z || 0) + 0.03, f.y); three.dial.scale.set(r, r, 1);
    const at = new THREE.Vector3(f.x - Math.sin(a) * r, (c.z || 0) + 0.03, f.y + Math.cos(a) * r).project(three.camera);
    knob.style.left = `${(at.x + 1) / 2 * W}px`; knob.style.top = `${(1 - at.y) / 2 * H}px`;
    // The turn buttons sit either side of it, by the piece (Suhail, 2 Jan: turning is used a lot).
    const off = knob.offsetWidth / 2 + 20; for (const [id, dx] of [["spin-l", -off], ["spin-r", off]]) { $(id).style.left = `${(at.x + 1) / 2 * W + dx}px`; $(id).style.top = knob.style.top; }
    const says = `${Math.round(facesAt(c))}°`;
    if ($("spin-says").textContent !== says) $("spin-says").textContent = says;
  }
}
// What the ring turns: a slider's rail with the camera on it, unless the arrows are set to the camera alone.
const railed = (p) => p.kind === "camera" && p.mount === "slider" && state.turns !== "head";
const facesAt = (p) => (railed(p) ? p.along : p.turn);
function handling() {
  $("sizes").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-size]");
    if (b) resize(chosen(), Number(b.dataset.size), Number(b.dataset.by));
  });
  // Height is a slider and the angles are dials. All three move the piece as you drag, and a whole drag is one step for Undo.
  // Each has its number under it, which can be typed over.
  const live = () => { follow(); sync(); info(); list(); pose(); };
  const settle = () => { pulling = null; sfx("soft-tap", 0.6); mark(); draw(); };
  const high = (p, v) => { if (placeOf(p)) shiftTo(p, Math.round(v) - 1); else raise(p, v); };
  const lean = (p, v) => { p.tilt = Math.round(num(v, -90, 60, p.tilt)); p.at = 0; };
  // Brightness and the switch, beside a chosen light, lamp or LED strip.
  const bright = $("pull-p-range");
  bright.addEventListener("input", () => { const p = chosen(); if (!p || !switches(p)) return; pulling ||= { what: "p", id: p.id }; p.power = Math.round(num(bright.value, 5, 100, p.power)); if (!p.on) p.on = true; live(); });
  bright.addEventListener("change", settle);
  bright.addEventListener("keydown", (e) => e.stopPropagation());
  $("pull-on").addEventListener("click", () => { const p = chosen(); if (p && switches(p)) flick(p); });
  const range = $("pull-h-range");
  range.addEventListener("pointerdown", () => { const p = chosen(); if (p && !fixed(p)) pulling = { what: "h", id: p.id }; });
  range.addEventListener("input", () => { const p = chosen(); if (!p || fixed(p)) return; pulling ||= { what: "h", id: p.id }; high(p, Number(range.value)); live(); });
  range.addEventListener("change", settle);
  range.addEventListener("keydown", (e) => e.stopPropagation());
  const dial = (id, what, read, apply, keys) => {
    const d = $(id);
    const at = (e) => { const r = d.getBoundingClientRect(); return read(e.clientX - r.left - r.width / 2, e.clientY - r.top - r.height / 2); };
    d.addEventListener("pointerdown", (e) => { const p = chosen(); if (!p || fixed(p)) return; d.setPointerCapture(e.pointerId); d.classList.add("held"); pulling = { what, id: p.id }; apply(p, at(e)); live(); e.preventDefault(); });
    d.addEventListener("pointermove", (e) => { const p = pulling?.what === what && byId(pulling.id); if (!p) return; apply(p, at(e)); live(); });
    const done = () => { if (pulling?.what !== what) return; const p = byId(pulling.id); d.classList.remove("held"); if (p && what === "r") shove([p], [p]); settle(); };
    d.addEventListener("pointerup", done); d.addEventListener("pointercancel", done);
    d.addEventListener("keydown", (e) => { const by = keys[e.key], p = chosen(); if (!by || !p || fixed(p)) return; apply(p, null, by); live(); sfx("soft-keyboard-click", 0.3); mark(); draw(); e.preventDefault(); e.stopPropagation(); });
  };
  // Tilt: the needle points where the lens or lamp does, seen from its side.
  dial("pull-t-dial", "t", (x, y) => deg(Math.atan2(-y, Math.max(4, Math.abs(x)))), (p, v, by) => lean(p, by ? p.tilt + by : v), { ArrowUp: 1, ArrowDown: -1, ArrowRight: 1, ArrowLeft: -1 });
  // Turn: all the way round, seen from above.
  dial("pull-r-dial", "r", (x, y) => deg(Math.atan2(x, -y)), (p, v, by) => { const to = ((Math.round(by ? facesAt(p) + by * (free(p) ? 5 : 15) : caught(p, v)) % 360) + 360) % 360; turnTo(p, to); }, { ArrowRight: 1, ArrowLeft: -1, ArrowUp: 1, ArrowDown: -1 });
  // A number typed in.
  for (const [id, apply] of [["pull-h-says", high], ["pull-t-says", lean], ["pull-r-says", (p, v) => turnTo(p, ((Math.round(v) % 360) + 360) % 360)]]) {
    const e = $(id);
    e.addEventListener("focus", () => e.select());
    e.addEventListener("keydown", (k) => { k.stopPropagation(); if (k.key === "Enter") e.blur(); if (k.key === "Escape") { e.value = ""; e.blur(); } });
    e.addEventListener("change", () => { const p = chosen(), v = parseFloat(e.value.replace(",", ".")); if (p && !fixed(p) && Number.isFinite(v)) { apply(p, placeOf(p) && id === "pull-h-says" ? v : v); if (id === "pull-r-says") shove([p], [p]); live(); mark(); } e.value = ""; draw(); });
  }
  const knob = $("spin"), at = new THREE.Vector2(), hit = new THREE.Vector3(), ray = new THREE.Raycaster();
  knob.addEventListener("pointerdown", (e) => { const p = chosen(); if (!p || fixed(p)) return; knob.setPointerCapture(e.pointerId); knob.classList.add("held"); pulling = { what: "spin", id: p.id }; e.preventDefault(); });
  knob.addEventListener("pointermove", (e) => {
    const p = pulling?.what === "spin" && byId(pulling.id);
    if (!p) return;
    const r = three.renderer.domElement.getBoundingClientRect();
    at.set((e.clientX - r.left) / r.width * 2 - 1, -(e.clientY - r.top) / r.height * 2 + 1); ray.setFromCamera(at, three.camera);
    if (!ray.ray.intersectPlane(new THREE.Plane(new THREE.Vector3(0, 1, 0), -(p.z || 0)), hit) || Math.hypot(hit.x - p.x, hit.z - p.y) < 0.05) return;
    const to = ((Math.round(caught(p, deg(Math.atan2(-(hit.x - p.x), hit.z - p.y)))) % 360) + 360) % 360;
    if (turnTo(p, to)) { follow(); pose(); info(); list(); }
  });
  const done = () => { if (pulling?.what !== "spin") return; const p = byId(pulling.id); pulling = null; knob.classList.remove("held"); if (p) shove([p], [p]); sfx("soft-tap", 0.6); mark(); draw(); };
  knob.addEventListener("pointerup", done); knob.addEventListener("pointercancel", done);
  knob.addEventListener("keydown", (e) => { const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key], p = chosen(); if (by && p) { turnBy(p, by * (free(p) ? 5 : 15)); e.preventDefault(); e.stopPropagation(); } });
  // Moving the camera you are looking through, with a finger or the mouse.
  for (const b of $("drive").querySelectorAll("button[data-key]")) {
    const off = () => { drive(b.dataset.key, false); b.classList.remove("on"); };
    b.addEventListener("pointerdown", (e) => { b.setPointerCapture(e.pointerId); hands(e.pointerType === "touch" ? "touch" : "mouse"); drive(b.dataset.key, true); b.classList.add("on"); e.preventDefault(); });
    b.addEventListener("pointerup", off); b.addEventListener("pointercancel", off); b.addEventListener("lostpointercapture", off);
    b.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { drive(b.dataset.key, true); setTimeout(off, 120); e.preventDefault(); } });
  }
}
// Which way each key moves the camera: to its right, up, and forwards.
const DRIVE = { ArrowLeft: [-1, 0, 0], ArrowRight: [1, 0, 0], ArrowUp: [0, 1, 0], ArrowDown: [0, -1, 0], w: [0, 0, 1], s: [0, 0, -1], a: [-1, 0, 0], d: [1, 0, 0] };
const held_ = new Set(), PADMOVE = [0, 0, 0], driver = { at: 0, going: 0, moved: false };
function drive(k, on) { if (on && state.view === "cam") held_.add(k); else held_.delete(k); }
// The hints show what is in your hand: keys, a controller, or a finger.
let hand = "keys";
function hands(what) {
  if (hand === what) return;
  hand = what;
  $("drive").dataset.hand = what;
}
function driving() {
  const on = state.view === "cam" && !!onAir(), box = $("drive");
  if (box.hidden !== !on) { box.hidden = !on; if (!on) held_.clear(); }
  if (!on) return;
  const c = onAir(), says = fixed(c) ? "Cameras are locked" : byId(c.at) ? (c.kind === "light" ? `Keeps shining on ${byId(c.at).name}` : `Keeps ${byId(c.at).name} in shot`) : c.kind === "light" ? "Move the light" : "Move the camera";
  if ($("drive-says").textContent !== says) $("drive-says").textContent = says;
  const flat = c.base === "none"; for (const b of box.querySelectorAll("[data-key=ArrowUp],[data-key=ArrowDown]")) if (b.disabled !== flat) b.disabled = flat;
}
// One step of the camera's move, each time the picture is drawn. It starts gently, so a tap is a small nudge.
function driven(now) {
  const dt = Math.min(now - (driver.at || now), 60) / 1000; driver.at = now;
  let [x, y, z] = PADMOVE;
  if (state.view === "cam") for (const k of held_) { x += DRIVE[k][0]; y += DRIVE[k][1]; z += DRIVE[k][2]; }
  const c = state.view === "cam" && onAir();
  if (!c || !(x || y || z)) { if (driver.moved) { driver.moved = false; if (c) { c.x = round(c.x); c.y = round(c.y); c.h = round(c.h); } mark(); draw(); } driver.going = 0; return; }
  if (fixed(c)) { tell(lockedSays(c, "move this one")); held_.clear(); return; }
  driver.going = Math.min(1, driver.going + dt * 2.2);
  const v = (0.25 + 0.95 * driver.going) * dt, t = rad(c.turn), minds = grounded(c), inIt = minds ? blocker(c) : null, ox = c.x, oy = c.y;
  // To its right, as the picture shows it, and forwards along the floor.
  const dx = (-Math.cos(t) * num(x, -1, 1, 0) - Math.sin(t) * num(z, -1, 1, 0)) * v, dy = (-Math.sin(t) * num(x, -1, 1, 0) + Math.cos(t) * num(z, -1, 1, 0)) * v;
  // Kept finer than a centimetre while it moves, or slow moves would stick.
  c.x = num(c.x + dx, 0.05, state.room.w - 0.05, c.x); c.y = num(c.y + dy, 0.05, state.room.d - 0.05, c.y);
  const hits = minds && (dx || dy) && blocker(c);
  if (hits && hits !== inIt) { c.x = ox; c.y = oy; tip("tripodstop", `Its stand is against the ${hits.name.toLowerCase()}.`); }
  if (y && c.base !== "none") c.h = num(c.h + num(y, -1, 1, 0) * v * 0.6, Math.max(0.15, low(c) + 0.12), state.room.h - 0.1, c.h);
  rest(c);
  driver.moved = true;
  follow(); if (y) sync(); else pose(); info();
}

// ---------- the list and the fields ----------

// The fields that move a camera or light: these are what its lock switches off.
const MOVERS = ["p-turn", "p-turn-n", "p-up", "p-up-n", "p-tilt", "p-tilt-n", "p-x", "p-y", "p-at", "p-along", "p-rail", "p-swing", "p-reach"];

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
const NEEDS = { a7iv: "hire", a7iii: "hire", fx30: "hire", action5: "hire" };
const hirer = hirePanel({ opener: null, open: $("hire-open"), items: HIRE, shop: SHOP, room: {
  needs: () => {
    const all = state.pieces.flatMap((p) => (state.carry && p === chosen() ? [] : hireOf(p).map((key) => ({ id: `${p.id}-${key}`, piece: p.id, key, who: whoFor(p, key), box: p.kind === "block" }))));
    // A lens or stand put in the room as a case of kit is the one its camera needs, not a second.
    return all.filter((n) => !n.box || !all.some((o) => !o.box && o.key === n.key));
  },
  plain: () => state.pieces.reduce((n, p) => n + (fixed(p) ? 0 : plainParts(p)), 0),
  studio: () => inStudio(), picture: asset("pictures/studio-001.png"),
  left: () => state.pieces.some((p) => {
    if (fixed(p) || !plainParts(p)) return false;
    const has = (keys) => keys.some((k) => IN_STOCK.has(k) && !usedBy(k, p.id));
    return (GEAR[p.kind] && !p.hire && has(p.kind === "camera" ? ["a7iv", "a7iii", "fx30"] : ["rc100c", "rc100b", "mtpro"])) || (p.slider === "any" && has(["shark"])) || (p.gimbal === "any" && has(["rs4"])) || (!p.baseKit && has(Object.keys(SUPPORTS).filter((k) => SUPPORTS[k][1] === p.base)));
  }),
  real: hireSwap,
  add: (kind, more) => { const q = nearest({ x: state.room.w / 2, y: state.room.d / 2 }); state.pieces.push(adopt(piece(kind, { ...more, x: (q ? q.x : 5) - 0.9, y: (q ? q.y : 2) - 0.9, name: fresh(kind, HIRE[more.hire][0]) }))); mark(); draw(); },
  swap: (r, k) => {
    const p = byId(r.piece); if (!p) return;
    setPart(p, k);
    mark(); draw();
  },
} });
// The piece in the room that has this one thing of GORILLAGEAR's already.
function holder(k) { return state.pieces.find((p) => things(p).includes(k)); }
function whoFor(p, key) { return p.kind === "block" || p.kind === "support" ? "In your room" : key.startsWith("lens") ? `The lens on ${p.name}` : p.name === HIRE[p.hire]?.[0] && NEEDS[key] ? "In your room" : NEEDS[key] || /^rc|^mt/.test(key) ? p.name : `For ${p.name}`; }
window.hirer = hirer;
// ---------- "Show me how" ----------
// The gorilla's tour opens by itself the first time, unless something is being recorded, and the button opens it again.
// The last thing it says is about Studio's Room page: data-room="on" on the page shows it as it is, "soon" as a promise.
const guide = tour({
  asset, hire: HAS.hire !== "off",
  real: { on: "One more thing. Build your real room in here and you can use it on Studio's Room page when you shoot for real.", soon: "One more thing. Build your real room in here, because Studio's Room page will use it when you shoot for real. That part is still being made." }[HAS.room] || "",
  // One soft recorded pop as each new line comes up, in place of a beep for every letter.
  keyOf, buttonOf, pad: HAS.pad !== "none" && HAS.pad !== "off",
  speak: () => { if (sound?.state === "running") sfx("low-bubble-pop", 0.3); },
  racks: () => state.pieces.filter(racks), strips: () => state.pieces.filter((p) => p.kind === "led strip" && p.fixed && !(state.carry && p === chosen())), filling: () => !!dressing,
  cheer: () => sfx("glass-ding", 0.5),
  // Opened once, it doesn't open by itself again. Its button stays on the main screen until the tour has been done to the end.
  seen: (done) => { try { localStorage.setItem("room-builder/guide", done ? "done" : localStorage.getItem("room-builder/guide") || "seen"); } catch (e) { /* this visit only */ } db?.doc("sandbox/guide").set({ json: done ? "done" : "true" }).catch?.(() => {}); if (done) $("showme-top").hidden = true; },
  looking: () => state.view === "cam", carrying: () => state.carry && chosen()?.kind, pulling: () => !!pulling, chosen: () => chosen()?.kind === "camera",
  pieces: () => state.pieces, cameras: () => state.pieces.filter((p) => p.kind === "camera" && !(state.carry && p === chosen())), people: () => state.pieces.filter((p) => p.kind === "person" && !(state.carry && p === chosen())),
  piece: () => chosen(), saved: () => $("sets").children.length,
  // The tour builds a shoot from an empty floor. A room that is there already is kept first, as a set-up, and Undo brings it back too.
  fresh: async () => { if (!state.pieces.length) return; try { await store("Before the tour"); } catch (e) { /* Undo still has it */ } state.pieces = []; state.sel = -1; state.carry = false; state.held = 0; if (state.view === "cam") setView("angle"); mark(); draw(); tell("Your room is kept as the set-up Before the tour. Undo brings it back too.", 5000); },
  building: () => $("rigbox").open, hands: () => (hand === "keys" && matchMedia("(pointer:coarse)").matches ? "touch" : hand),
  // For the tour: a camera turned away from who it was following, so aiming it can be learnt.
  unaim: (c) => { if (!c || !c.at) return; c.at = 0; c.turn = (Math.round(c.turn) + 55) % 360; mark(); draw(); },
  aim: () => {
    const c = state.pieces.find((p) => p.kind === "camera"), q = state.pieces.find((p) => p.kind === "person");
    if (!c || !q || c.at) return false;
    c.at = q.id; mark(); draw(); return true;
  },
});
$("showme").addEventListener("click", () => { window.roomPanels?.more(false); guide.open(); });
$("showme-top").addEventListener("click", () => guide.open());
const toured = () => { try { return localStorage.getItem("room-builder/guide"); } catch (e) { return null; } };
$("showme-top").hidden = SHOOT || toured() === "done";
// data-place="soon" on <html>: GORILLAGEAR Studio 001 will be for hire. Off with the rest of the hire links.
const inStudio = () => HAS.place === "soon" && HAS.hire !== "off" && state.pieces.some((p) => p.file?.startsWith("studio/"));
let noteSeen = false;
note = studioNote({
  box: $("view"), here: inStudio, seen: () => noteSeen,
  busy: () => hush || state.carry || !!pulling || state.view === "cam" || $("rigbox").open || !$("guide").hidden || !$("hirebox").hidden || !$("toast").hidden || !$("badge").hidden,
  shown: () => { noteSeen = true; db?.doc("sandbox/studio-note").set({ json: "true" }).catch?.(() => {}); },
});
// For the checks that walk this page in a browser.
window.roomBuilder = { resize, get pinOn() { return pinOn; }, prizeWon, settle, spotsOn, levels, rowsOf, placeOf, shiftTo, takeOff, fixStrip, guide, state, piece, adopt, load, whole, draw, mark, land, take, copy, hireOf, hireList, unclip, snapOn, rest, setPart, blurHold, blurLevel, three: () => three };
function hireBar() {
  const all = hireList(), sum = all.reduce((t, [k, n]) => t + HIRE[k][1] * n, 0), says = all.length ? `Hire this set-up · ${pounds(sum)} a day` : "Hire this set-up";
  if ($("hire-open").textContent !== says) $("hire-open").textContent = says;
  hirer?.show(); shelfNow();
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
    if (fixed(p) || !p.base) continue;
    if (!GEAR[p.kind] || p.hire) { stockParts(p); if (p.kind === "support" && /^(tripod|light stand|boom stand|slider|gimbal|stand)( \d+)?$/i.test(p.name)) supportName(p); continue; }
    const want = p.kind === "camera" ? ["a7iv", "a7iii", "fx30"] : p.type === "tube" ? ["mtpro", "rc100c", "rc100b"] : ["rc100c", "rc100b", "mtpro"], k = want.find((o) => !holder(o) && IN_STOCK.has(o));
    if (!k) { stockParts(p); continue; }
    hired(p, k, p.kind === "camera" ? HIRE_CAMS : HIRE_LIGHTS);
    stockParts(p);
    if (/^(camera|light) \d+$/i.test(p.name)) p.name = fresh(p.kind, HIRE[p.hire][0]);
  }
  sfx("glockenspiel-chime", 0.7);
  mark(); draw();
}
function hired(p, v, list) {
  const was = p.hire ? HIRE[p.hire][0] : "";
  p.hire = list.includes(v) ? v : "";
  if (p.kind === "camera" && (!p.hire || OWN_LENS.includes(p.hire))) p.glass = "";
  if (p.hire === "mtpro") { p.type = "tube"; p.spread = Math.min(LIGHTS.tube[1], 120); }
  else if (p.kind === "light" && p.hire && p.type === "tube") { p.type = "softbox"; p.spread = Math.min(LIGHTS.softbox[1], 120); }
  if (p.base) rigged(p, p);
  if (p.kind === "camera" && p.hire && !p.glass && !OWN_LENS.includes(p.hire)) { const k = [lensFor(p.lens), ...Object.keys(GLASS)].find((k) => covers(k, p.lens, p.hire) && IN_STOCK.has(k) && !usedBy(k, p.id)); if (k) setPart(p, k); }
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
    const kind = fixed(p) ? "Locked" : hireOf(p).length ? "To hire" : p.kind === "camera" ? "Camera" : p.kind === "light" ? "Light" : p.kind === "person" ? "Person" : p.kind === "support" ? "Stand" : "";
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
  $("one-title").textContent = cam ? "Camera" : light ? LIGHTS[p.type][0] : who ? "Person" : p.kind === "support" ? "Stand, with nothing on it" : p.file ? "From your model" : KINDS[p.kind][0];
  // Locked furniture can't be changed at all. A locked camera or light only stays where it is.
  const stays = fixed(p);
  $("p-move").disabled = stays && !gear;
  for (const id of MOVERS) $(id).disabled = stays && gear;
  for (const b of document.querySelectorAll("[data-dial]")) b.disabled = stays && gear;
  show("p-locked", stays);
  if (stays) $("p-locked").textContent = gear ? `The ${lockOf(p)[1]} are locked, so this one stays where it is. Its other settings still work.` : "The furniture is locked. Unlock it above the room to change this.";
  set("p-name", p.name);
  show("f-kind", !free(p) && (!p.file || p.kind === "block")); set("p-kind", p.kind);
  show("f-size", !gear && p.kind !== "support"); set("p-w", p.w); set("p-d", p.d); set("p-h", p.h);
  set("p-z", p.z);
  $("p-turn").step = $("p-turn-n").step = free(p) ? 1 : 15; $("p-turn").max = free(p) ? 359 : 345;
  set("p-turn", Math.round(p.turn)); set("p-turn-n", Math.round(p.turn));
  $("p-x").max = state.room.w; $("p-y").max = state.room.d;
  $("p-x").step = $("p-y").step = free(p) ? 0.01 : square() || 0.05;
  set("p-x", p.x.toFixed(2)); set("p-y", p.y.toFixed(2));
  show("f-gear", gear); show("f-up", gear || p.kind === "support"); show("f-tilt", gear);
  if (p.kind === "support") { $("p-up").max = $("p-up-n").max = Math.max(0.5, round(state.room.h - 0.5)); set("p-up", p.h); set("p-up-n", p.h.toFixed(2)); }
  if (p.base) for (const id of ["p-up", "p-up-n"]) { $(id).disabled = p.base === "none" || (stays && gear); $(id).title = p.base === "none" ? "It has no stand to raise. Give it one below." : ""; }
  show("f-rig", !!p.base);
  if (p.base) {
    const opts = (id, value, list) => {
      const el = $(id), key = JSON.stringify(list);
      if (el.dataset.key !== key) { el.dataset.key = key; el.replaceChildren(...list.map(([k, says]) => new Option(says, k))); }
      set(id, value);
    };
    const real = (keys) => (HAS.hire === "off" ? [] : keys.filter((k) => IN_STOCK.has(k) && !usedBy(k, p.id)).map((k) => [k, HIRE[k][0]]));
    opts("p-base", `${p.base}/${p.baseKit}`, [...(light && /^rc/.test(p.hire) && p.type === "softbox" ? [["stand/kit", "The stand in its bundle"]] : []), ...Object.entries(BASES).filter(([b]) => (b !== "ceiling" || gear) && (b !== "none" || !light || p.type === "tube")).flatMap(([b, says]) => [...real(Object.keys(SUPPORTS).filter((k) => SUPPORTS[k][1] === b)).map(([k, n]) => [`${b}/${k}`, n]), [`${b}/`, ["none", "ceiling"].includes(b) ? says : `${says}, any make`]])]);
    show("f-parts", !light && p.base !== "boom" && p.base !== "ceiling");
    opts("p-slider", p.slider, [["", "None"], ...real(["shark"]), ["any", "Any make"]]);
    opts("p-gimbal", p.gimbal, [["", "None"], ...real(["rs4"]), ["any", "Any make"]]);
    $("p-base").disabled = $("p-slider").disabled = $("p-gimbal").disabled = stays;
    show("p-unclip", gear && !stays && p.base !== "ceiling" && !!(p.slider || p.gimbal || p.baseKit)); show("p-build", gear && !stays);
    boomFields(p, p.base === "boom", $("p-base"));
  }
  if (gear) {
    $("p-up").max = $("p-up-n").max = Math.max(0.5, round(state.room.h - p.z - 0.1));
    set("p-up", p.h); set("p-up-n", p.h.toFixed(2));
    $("p-tilt").min = $("p-tilt-n").min = -90;
    set("p-tilt", Math.round(p.tilt)); set("p-tilt-n", Math.round(p.tilt));
    $("p-tilt-says").textContent = p.tilt > 0.5 ? "° up" : p.tilt < -0.5 ? "° down" : "° level";
    const others = state.pieces.filter((q) => q !== p), key = JSON.stringify([p.id, p.at, others.map((q) => [q.id, q.name, q.w, q.d, q.h])]);
    if (key !== atKey && document.activeElement !== $("p-at")) {
      atKey = key;
      const people = others.filter((q) => q.kind === "person" && (lockable(q) || q.id === p.at)), main = others.filter((q) => q.kind !== "person" && (lockable(q) || q.id === p.at)), rest = others.filter((q) => !people.includes(q) && !main.includes(q));
      const more = document.createElement("optgroup"); more.label = "Something else"; more.append(...rest.map((q) => new Option(q.name, q.id)));
      $("p-at").replaceChildren(new Option("Nothing. I'll aim it myself", 0), ...people.map((q) => new Option(q.name, q.id)), ...main.map((q) => new Option(q.name, q.id)), ...(rest.length ? [more] : []));
    }
    set("p-at", p.at || 0);
    show("f-frame", cam && !!byId(p.at));
    if (cam) framed($("p-grid"), p);
  }
  show("f-cam", cam);
  if (cam) { set("p-hire-cam", p.hire); set("p-prompter", p.prompter); }
  if (p.kind === "light") set("p-hire-light", p.hire);
  if (cam) {
    const [lo, hi] = zoomOf(p);
    $("p-lens").min = lo; $("p-lens").max = hi; $("p-lens").disabled = lo === hi;
    set("p-lens", p.lens); $("p-lens-says").textContent = `${p.lens} mm${CROP[p.hire] ? `, looks like ${Math.round(looksLike(p))} mm` : ""}`;
    for (const b of document.querySelectorAll("#lenses button")) { const mm = Number(b.dataset.mm); b.setAttribute("aria-pressed", String(mm === p.lens)); b.hidden = mm < lo || mm > hi; }
    $("lens-hint").textContent = `${p.glass ? HIRE[p.glass][0] : BUILT_IN_SAYS(p) || (lo === hi ? `A ${lo} mm prime` : `A ${lo}-${hi} mm zoom`)}${lo === hi ? " doesn't zoom." : ` goes from ${lo} to ${hi} mm.`} Press Rig on the camera to change the lens.${CROP[p.hire] ? ` The ${HIRE[p.hire][0]} has a smaller sensor, so its picture is tighter.` : ""}`;
    $("p-look").textContent = state.view === "cam" ? "Back to the room" : "Look through it";
    show("f-stop", softens(p) || !$("depth").checked);
    for (const o of $("p-stop").options) o.disabled = !!p.glass && Number(o.value) < GLASS[p.glass][2];
    set("p-stop", p.stop);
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
    set("p-type", p.type); set("p-on", p.on);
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
  const shelves = p.kind === "shelving", lampy = isLamp(p) && !p.file, led = p.kind === "led strip" || lampy;
  show("f-built", shelves);
  if (shelves) { set("p-shelves", p.shelves); set("p-cols", p.cols); set("p-back", p.back); }
  show("f-led", led || (shelves && p.led !== "none"));
  if (led || shelves) {
    show("f-led-on", led); show("f-glow", shelves || lampy); show("f-side", led && !lampy && !!byId(p.fixed));
    if (led) { set("p-led-on", p.on); if (!lampy) set("p-side", p.side); }
    set("p-led-power", p.power); $("p-led-power-says").textContent = `${p.power}%`;
    $("p-led-power-what").textContent = lampy ? "Brightness" : "LED brightness"; $("f-glow-what").textContent = lampy ? "Light colour" : "LED colour";
    for (const b of document.querySelectorAll("#glows button")) b.setAttribute("aria-pressed", String(b.dataset.colour === p.glow));
    const host = led && byId(p.fixed);
    $("led-hint").textContent = lampy ? "Press O, or On in the bar above it, to switch it. Only the first four lamps that are on light the room. The rest still glow." : shelves ? "The LED strips are part of these shelves and go where they go."
      : host ? `Fixed to the ${host.name.toLowerCase()}, and as long as it is wide. The arrows beside it in the room change the row. Take it off, or drag it away, to free it.`
      : "Drop it on shelves, a desk, a TV or a cabinet and it fixes along the edge. Near a wall it lies flat on the wall. Its width is its length.";
  }
  const strips = takesStrip(p) && !!three;
  show("f-strips", strips);
  if (strips) {
    const rows = rowsOf(p), on = new Set(stripsOn(p).map((o) => rowAt(o, p, rows))), key = [p.id, rows.length, [...on].join(), p.name].join("|");
    if ($("strip-rows").dataset.key !== key) {
      $("strip-rows").dataset.key = key;
      $("strip-rows").replaceChildren(...rows.map((_, i) => {
        const l = document.createElement("label"), b = document.createElement("input");
        l.className = "tick"; b.type = "checkbox"; b.dataset.row = i; b.checked = on.has(i);
        l.append(b, ` ${rowSays(p, i, rows.length)}`);
        return l;
      }).reverse());
    }
  }
  show("f-colour", tinted(p)); set("p-colour", p.colour);
  show("f-main", !gear && !floored(p) && p.kind !== "door" && p.kind !== "window" && p.kind !== "led strip"); set("p-main", p.main === true);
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
    // A block out of somebody's own 3D model keeps its place and size, and becomes that thing.
    const mine = !!p.file;
    if (p.name === was[0] || mine) { p.name = ""; p.name = fresh(v, k[0]); }
    Object.assign(p, mine ? { kind: v, colour: k[6] } : { kind: v, w: k[2], d: k[3], h: k[4], z: k[5], colour: k[6] });
    delete p.file; delete p.rests;
    if (v === "corner desk") p.corner = "right";
    if (v === "shelving") built(p, p); else if (v === "led strip") stripped(p, p);
  });
  $("p-hire-cam").replaceChildren(new Option("Any camera", ""), ...HIRE_CAMS.map((k) => new Option(`${HIRE[k][0]}, to hire`, k)));
  for (const id of ["p-hire-cam", "p-hire-light"]) $(id).addEventListener("pointerdown", () => { for (const o of $(id).options) o.disabled = !!o.value && (!IN_STOCK.has(o.value) || (holder(o.value) || chosen()) !== chosen()); });
  $("p-hire-light").replaceChildren(new Option("Any light", ""), ...HIRE_LIGHTS.map((k) => new Option(`${HIRE[k][0]}, to hire`, k)));
  change("p-hire-cam", (p, v) => { hired(p, v, HIRE_CAMS); mark(); });
  change("p-hire-light", (p, v) => { hired(p, v, HIRE_LIGHTS); mark(); });
  change("p-prompter", (p, v) => { p.prompter = v; mark(); });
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
  change("p-main", (p, v) => { if (v) p.main = true; else delete p.main; mark(); });
  change("p-led-on", (p, v) => { p.on = v; sfx("light-switch-click"); mark(); });
  change("p-led-power", (p, v) => { p.power = Math.round(num(v, 5, 100, p.power)); });
  change("p-side", (p, v) => { p.side = v === "back" ? "back" : "front"; mark(); });
  $("glows").replaceChildren(...GLOWS.map(([colour, name]) => {
    const b = document.createElement("button");
    b.type = "button"; b.dataset.colour = colour; b.title = name; b.setAttribute("aria-label", name); b.style.background = colour;
    return b;
  }));
  change("p-w", (p, v) => { const was = p.w, span = spanOf(p); p.w = num(v, 0.02, 20, p.w); if (p.w > was && tooBig(p)) { p.w = was; tell("That's as big as this room allows.", 1800); } inward(p, span); });
  change("p-d", (p, v) => { const was = p.d, span = spanOf(p); p.d = num(v, 0.02, 20, p.d); if (p.d > was && tooBig(p)) { p.d = was; tell("That's as big as this room allows.", 1800); } inward(p, span); });
  change("p-h", (p, v) => { p.h = num(v, 0.01, 6, p.h); });
  change("p-z", (p, v) => { p.z = num(v, 0, 6, p.z); if (puts(p)) delete p.rests; });
  // Each of turn, height and tilt has a slider for the rough setting and a number for the exact one.
  const turned = (p, v) => { p.turn = ((Math.round(num(v, -3600, 3600, p.turn)) % 360) + 360) % 360; if (canPoint(p)) p.at = 0; };
  const raised = (p, v) => { raise(p, num(v, 0, 9, p.h)); };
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
  const placed = (p) => { if (p.kind === "person") { p.sat = 0; settle(p, true); } else if (puts(p)) rest(p); };
  change("p-x", (p, v) => { p.x = round(num(v, 0, state.room.w, p.x)); placed(p); if (GEAR[p.kind]) award("exact"); });
  change("p-y", (p, v) => { p.y = round(num(v, 0, state.room.d, p.y)); placed(p); if (GEAR[p.kind]) award("exact"); });
  change("p-at", (p, v) => { p.at = Number(v) || 0; });
  change("p-lens", (p, v) => { setLens(p, v); });
  change("p-stop", (p, v) => { p.stop = Number(v); blurAgain(); mark(); });
  $("p-stop").replaceChildren(...STOPS.map((f) => new Option(`f/${f}`, f)));
  // A new base, slider or gimbal under what is on it. What is on top keeps its height, unless it had none.
  const based = (p, base, baseKit) => {
    const was = p.base;
    if (!BASES[base]) return;
    Object.assign(p, { base, baseKit });
    state.runs.delete(p.id);
    if (base === "boom" && was !== "boom") { p.swing = Math.round(p.turn) % 360; if (p.h < 1) p.h = 1.8; }
    if (base === "ceiling" && was !== "ceiling") { p.h = round(Math.max(p.h, state.room.h - (p.kind === "light" ? 0.6 : 0.5))); if (!p.at) p.tilt = Math.min(p.tilt, p.kind === "light" ? -45 : -30); }
    if (was === "none" && base !== "none" && p.h < 1) p.h = p.kind === "light" ? 1.8 : p.kind === "support" ? 1.3 : 1.4;
    rigged(p, p); rest(p); bump(p, true);
    if (p.kind === "support") supportName(p);
  };
  change("p-base", (p, v) => { const [b, k] = v.split("/"); based(p, b, k); mark(); });
  for (const part of ["slider", "gimbal"]) change(`p-${part}`, (p, v) => {
    const had = p[part], t = p.h - (p.slider ? 0.13 : 0) - (p.gimbal ? 0.33 : 0);
    if (p.kind === "support" && !v && p.base === "none" && !(part === "slider" ? p.gimbal : p.slider)) return;
    p[part] = v; state.runs.delete(p.id);
    if (part === "slider" && v && !had) { p.along = Math.round(p.turn) % 360; p.slide = 50; }
    if (p.base !== "none") p.h = round(Math.min(state.room.h - 0.2, t + lifts(p)));
    rigged(p, p);
    if (p.kind === "support") supportName(p);
    mark();
  });
  $("p-unclip").addEventListener("click", () => { const p = chosen(); if (p) unclip(p); });
  $("p-build").addEventListener("click", () => { const p = chosen(); if (p) editRig(p); });
  $("t-rig").addEventListener("click", () => { const p = chosen(); if (p) editRig(p); });
  $("depth").addEventListener("change", () => { blurAgain(); draw(); });
  change("p-slide", (p, v) => { state.runs.delete(p.id); p.slide = Math.round(num(v, 0, 100, p.slide)); });
  change("p-along", (p, v) => { p.along = ((Math.round(num(v, -3600, 3600, p.along)) % 360) + 360) % 360; });
  change("p-rail", (p, v) => { p.rail = round(num(v, 0.3, 2, p.rail)); });
  $("p-run").addEventListener("click", () => { const p = chosen(); if (p && p.kind === "camera" && p.mount === "slider") runSlider(p); });
  change("p-type", (p, v) => {
    if (!LIGHTS[v]) return;
    p.type = v;
    p.spread = Math.min(LIGHTS[v][1], 120);
    if (v === "tube" && p.base === "stand") { p.base = "none"; p.baseKit = ""; } else if (v !== "tube" && p.base === "none") { p.base = "stand"; p.h = 1.8; }
    rigged(p, p); rest(p);
  });
  change("p-on", (p, v) => { p.on = v; sfx("light-switch-click"); });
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
  press("#lenses button", (p, b) => { setLens(p, Number(b.dataset.mm)); sfx("soft-tap", 0.7); });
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
      if (key !== "h") { if (state.shaping) shaping(false); delete state.room.outline; }
      $(id).value = state.room[key];
      for (const p of state.pieces) { p.x = Math.min(p.x, state.room.w); p.y = Math.min(p.y, state.room.d); if (onWall(p)) toWall(p); }
      mark(); draw();
    });
  }
  $("pull-a").addEventListener("click", (e) => { const b = e.target.closest("[data-to]"); if (!b) return; const [x, y] = b.dataset.to.split(",").map(Number); lineUp(chosen(), x, y); });
  $("mark-area").addEventListener("click", () => { if (state.shaping) shaping(false); marking(!state.marking); });
  cornersSet();
  for (const b of document.querySelectorAll("#locks-top [data-lock]")) b.addEventListener("click", () => { $(b.dataset.lock).click(); sfx("soft-tap", 0.5); tell(`${b.dataset.what} ${$(b.dataset.lock).checked ? "locked: it stays put and clicks go past it" : "unlocked"}.`, 2200); });
  addEventListener("keydown", (e) => { if (e.key === "Escape" && state.marking) marking(false); });
  for (const [id, box, what, key] of [["dim-w", "room-w", "wide", "w"], ["dim-d", "room-d", "deep", "d"], ["dim-h", "room-h", "high", "h"]]) {
    const b = $(id); if (!b) continue;
    const val = b.querySelector(".val"), said = () => tell(`The room is ${state.room.w} m wide, ${state.room.d} m deep and ${state.room.h} m high now.`, 2500);
    val.title = `How ${what} the room is. Double-click to type it.`;
    const edit = () => {
      if (b.classList.contains("typing")) return;
      const f = document.createElement("input"); f.type = "number"; f.min = $(box).min; f.max = $(box).max; f.step = "0.1"; f.value = $(box).value; f.setAttribute("aria-label", `How ${what} the room is, in metres`);
      b.classList.add("typing"); val.replaceChildren(f); f.focus(); f.select();
      let done = false;
      const end = (keep) => { if (done) return; done = true; b.classList.remove("typing"); if (keep && f.value !== "" && Number(f.value) !== state.room[key]) { $(box).value = f.value; $(box).dispatchEvent(new Event("change")); sfx("soft-keyboard-click", 0.5); said(); } val.textContent = ""; sizes(); };
      f.addEventListener("keydown", (e) => { e.stopPropagation(); if (e.key === "Enter") end(true); else if (e.key === "Escape") end(false); });
      f.addEventListener("blur", () => end(true));
      f.addEventListener("dblclick", (e) => e.stopPropagation());
      f.addEventListener("click", (e) => e.stopPropagation());
    };
    val.addEventListener("dblclick", edit);
    val.addEventListener("keydown", (e) => { if (e.key === "Enter" && !b.classList.contains("typing")) { e.preventDefault(); edit(); } });
    // − and +: half a metre, or 10 cm with Shift.
    for (const [cls, way] of [["less", -1], ["more", 1]]) b.querySelector(`.${cls}`).addEventListener("click", (e) => {
      const was = state.room[key];
      $(box).value = Math.round((was + way * (e.shiftKey ? 0.1 : 0.5)) * 10) / 10; $(box).dispatchEvent(new Event("change"));
      if (state.room[key] !== was) { sfx("soft-keyboard-click", 0.4); said(); } else tell(way > 0 ? "That's as big as a room goes." : "That's as small as a room goes.", 1800);
    });
    b.addEventListener("pointerenter", () => { state.dimOver = key; });
    b.addEventListener("pointerleave", () => { if (state.dimOver === key) state.dimOver = ""; });
    b.addEventListener("focusin", () => { state.dimOver = key; });
    b.addEventListener("focusout", () => { if (state.dimOver === key) state.dimOver = ""; });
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
  for (const id of ["aims", "person", "shadows", "grid"]) $(id).addEventListener("change", draw);
  $("shadows").addEventListener("change", lights);
  $("thirds").addEventListener("change", () => $("view").classList.toggle("thirds", $("thirds").checked));
  $("view").classList.toggle("thirds", $("thirds").checked);
  $("tall").addEventListener("change", () => $("view").classList.toggle("tall", $("tall").checked));
  // A menu's choice shouldn't swallow the keys afterwards.
  for (const s of document.querySelectorAll("select")) s.addEventListener("change", () => s.blur());
  addEventListener("pointerdown", (e) => { for (const m of document.querySelectorAll("details.menu[open]")) if (!m.contains(e.target) && !m.closest("#more")) m.open = false; });
  // The buttons that sit on the chosen piece.
  // By the piece, the turn buttons act as they are pressed: the room's own handling of a press would take the click away.
  for (const [id, way] of [["spin-l", -1], ["spin-r", 1]]) {
    const go = (e) => { const p = chosen(); if (p && !fixed(p)) turnBy(p, way * (GEAR[p.kind] ? (e.shiftKey ? 1 : 5) : e.shiftKey ? 1 : 15)); };
    $(id).addEventListener("pointerdown", (e) => { if (e.button) return; e.preventDefault(); e.stopPropagation(); go(e); });
    $(id).addEventListener("click", (e) => { if (e.detail === 0) go(e); });
  }
  for (const [id, way] of [["t-left", -1], ["t-right", 1]]) {
    $(id).addEventListener("click", (e) => { const p = chosen(); if (p && !fixed(p)) turnBy(p, way * (GEAR[p.kind] ? (e.shiftKey ? 1 : 5) : e.shiftKey ? 1 : 15)); });
  }
  $("checks").addEventListener("click", (e) => { const b = e.target.closest("button"); if (!b) return; if (b.id === "check-solo") { state.solo = !state.solo; if (state.solo && !soloing()) tell("Choose a light, and only that one will count."); } else { const to = Number(b.dataset.check); state.check = state.check === to ? 0 : to; } sfx("soft-tap", 0.6); checks(); shade = true; draw(); });
  $("t-at").addEventListener("click", () => { const p = chosen(); if (p && canPoint(p)) pointAt(p); });
  $("t-off").addEventListener("click", () => { const p = chosen(); if (p) takeOff(p); });
  $("t-on").addEventListener("click", () => { const p = chosen(); if (p && switches(p)) flick(p); });
  $("t-dress").addEventListener("click", () => dress(chosen()));
  $("t-play").addEventListener("click", () => pinPlay(chosen()));
  pinSetUp();
  dragOut($("dress"), (kind) => take(kind, KINDS[kind][0]), (e) => e.target.closest("button[data-take]")?.dataset.take);
  $("dress").addEventListener("click", (e) => {
    const b = e.target.closest("button");
    if (!b) return;
    if (b.dataset.done) { undress(); draw(); }
    else if (b.dataset.turn) { dressTop = !dressTop; EYE.glide = true; EYE.at = 0; sfx("quick-air-whoosh", 0.35); draw(); }
    else if (b.dataset.take) take(b.dataset.take, KINDS[b.dataset.take][0]);
    else if (b.dataset.dsize) resize(byId(dressing), Number(b.dataset.dsize), Number(b.dataset.by));
    else if (b.dataset.scol) { for (const p of stripsOn(byId(dressing))) { p.colour = b.dataset.scol; p.on = true; } sfx("soft-tap", 0.7); mark(); draw(); }
  });
  $("pull-c").addEventListener("click", (e) => { const b = e.target.closest("button[data-scol]"), p = chosen(); if (!b || !p || fixed(p)) return; p.colour = b.dataset.scol; sfx("soft-tap", 0.7); mark(); draw(); });
  for (const type of ["pointerdown", "wheel", "dblclick"]) $("dress").addEventListener(type, (e) => e.stopPropagation());
  $("t-group").addEventListener("click", group);
  $("strip-rows").addEventListener("change", (e) => {
    const q = chosen(), i = Number(e.target.dataset.row);
    if (!q || fixed(q) || !takesStrip(q)) return;
    const rows = rowsOf(q), here = stripsOn(q);
    if (e.target.checked) {
      const like = here[0], p = adopt(piece("led strip", { name: fresh("led strip"), x: q.x, y: q.y, fixed: q.id, side: like?.side || (BACKED[q.kind] ? "back" : "front"), colour: like?.colour, power: like?.power }));
      p.z = rowZ(p, q, rows[i]); p.born = performance.now();
      state.pieces.push(p); sfx("light-switch-click");
    } else { state.pieces = state.pieces.filter((o) => !here.includes(o) || rowAt(o, q, rows) !== i); state.sel = state.pieces.indexOf(q); sfx("padlock-opens", 0.7); }
    mark(); draw();
  });
  $("t-rest-open").addEventListener("click", () => { const p = chosen(); state.rest = p && state.rest !== p.id ? p.id : 0; draw(); });
  // The menus start put away, so the room has the whole screen, and each comes out over the room when asked for (Suhail, 1 Jan:
  // "You got to bring out the menu when you want to do stuff ... it's more like an overlay"). K is the kit, I the room's panel,
  // H puts every one away or brings the two back, and Esc shuts the Menu.
  const panels = (side, shelf) => {
    document.body.classList.toggle("no-side", !side); document.body.classList.toggle("no-shelf", !shelf);
    $("show-side").setAttribute("aria-pressed", String(side)); $("show-shelf").setAttribute("aria-pressed", String(shelf));
    document.documentElement.style.setProperty("--lift", `${lift()}px`);
    try { localStorage.setItem("room-builder/panels-2", JSON.stringify([side, shelf])); } catch (e) { /* private window */ }
    if (three) draw();
  };
  const more = (on) => { $("more").hidden = !on; $("show-more").setAttribute("aria-pressed", String(on)); };
  const shown = () => [!document.body.classList.contains("no-side"), !document.body.classList.contains("no-shelf")];
  $("show-side").addEventListener("click", () => { const [a, b] = shown(); panels(!a, b); sfx("soft-tap", 0.6); });
  $("show-shelf").addEventListener("click", () => { const [a, b] = shown(); panels(a, !b); sfx("soft-tap", 0.6); });
  $("show-more").addEventListener("click", () => { more($("more").hidden); sfx("soft-tap", 0.6); });
  $("more-x").addEventListener("click", () => more(false));
  $("side-x").addEventListener("click", () => panels(false, shown()[1]));
  addEventListener("keydown", (e) => {
    const k = e.key === "Escape" ? "escape" : usualKey(e.key);
    if (k === "escape" && !$("more").hidden && !document.querySelector("dialog[open]")) { more(false); return; }
    if (!["h", "k", "i"].includes(k) || e.ctrlKey || e.metaKey || e.altKey || e.repeat || /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "") || document.querySelector("dialog[open]")) return;
    const [a, b] = shown();
    if (k === "h") { if (a || b || !$("more").hidden) { panels(false, false); more(false); } else panels(true, true); }
    else if (k === "k") panels(a, !b); else panels(!a, b);
  });
  new ResizeObserver(() => { document.documentElement.style.setProperty("--lift", `${lift()}px`); }).observe($("shelf"));
  window.roomKeys = binder($("binds"), { says: (t) => tell(t, 4000), pad: HAS.pad !== "none" && HAS.pad !== "off" });
  window.roomPanels = { set: panels, shown, more, flip: () => { const [a, b] = shown(); panels(!(a || b), !(a || b)); } };
  panels(false, false);
  if (new URLSearchParams(location.search).get("panels")) panels(true, true);   // for the checks, which click in both
  else
  try { const was = JSON.parse(localStorage.getItem("room-builder/panels-2")); if (Array.isArray(was)) panels(was[0] === true, was[1] === true); } catch (e) { /* private window */ }
  $("t-set").addEventListener("click", () => { const p = chosen(); state.open = p && state.open !== p.id ? p.id : 0; if (state.open) state.framing = 0; sfx("soft-tap", 0.6); draw(); });
  $("t-see").addEventListener("click", through);
  $("t-more").addEventListener("click", () => {
    state.rest = 0;
    state.adding = !state.adding;
    if (state.adding) tell("Click the other pieces that should move with it. Then drag any of them, and they all go.", 6000);
    draw();
  });
  $("t-frame").addEventListener("click", () => { const p = chosen(); if (p) { stopAiming(); state.framing = state.framing === p.id ? 0 : p.id; draw(); } });
  framer($("framing")); framer($("p-grid"));
  $("who").addEventListener("click", (e) => {
    const b = e.target.closest("button"), p = byId(state.aiming);
    const q = b && byId(Number(b.dataset.id));
    if (b && p && micSet(p)) { if (q) clipMic(p, q); }
    else if (b && p) pointed(p, q || null);
  });
  $("t-sit").addEventListener("click", () => { const p = chosen(); if (p && p.kind === "person") sitOrStand(p); });
  // The mannequin maker: dress the chosen person, and the look is saved on them. Things you win go by the room's own badges and level.
  const wear = () => { const p = chosen(); if (!p || p.kind !== "person") return;
    openDresser({ look: p.look, colour: p.colour, name: p.name, height: p.h / 1.7, won: [...won], level: levelOf(points), onSave: (o) => { const q = byId(p.id); if (!q) return;
      const l = cleanLook(o.look); if (l) q.look = l; else delete q.look; if (/^#[0-9a-f]{6}$/i.test(o.colour)) q.colour = o.colour; q.name = String(o.name || q.name).slice(0, 40); if (o.height) q.h = round(num(o.height * 1.7, 0.01, 6, q.h)); mark(); draw(); } }); };
  $("t-wear").addEventListener("click", wear); $("p-dress").addEventListener("click", wear);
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
  addEventListener("keyup", (e) => { const k = usualKey(e.key, "drive"); if (DRIVE[k]) drive(k, false); });
  addEventListener("blur", () => { held_.clear(); });
  handling(); painting();
  $("examples").replaceChildren(...EXAMPLES.map((e) => {
    const b = document.createElement("button"), pic = document.createElement("img"), name = document.createElement("b"), says = document.createElement("span");
    b.type = "button";
    pic.src = asset(`pictures/example-${e.id}.png`); pic.alt = ""; pic.loading = "lazy"; pic.width = 248; pic.height = 200;
    name.textContent = e.name; says.textContent = e.says;
    b.append(pic, name, says);
    b.addEventListener("click", () => openExample(e));
    return b;
  }));
  // GORILLAGEAR's own studio is one of the studios to open, and the first (Suhail, 1 Jan: "should be in the example studios").
  if ("studio" in HAS) {
    const b = document.createElement("button"), pic = document.createElement("img"), name = document.createElement("b"), says = document.createElement("span");
    b.type = "button"; b.id = "example-studio";
    pic.src = asset("pictures/studio-001.png"); pic.alt = ""; pic.loading = "lazy"; pic.width = 248; pic.height = 200;
    name.textContent = HAS.studio || "GORILLAGEAR Studio 001"; says.textContent = "GORILLAGEAR's own studio, from its 3D model, with the furniture where the model has it. Bring your own cameras, lights and people.";
    b.append(pic, name, says);
    b.addEventListener("click", studio);
    $("examples").prepend(b);
  }
  // The example studios open from the top row, in a window over the room (Suhail, 1 Jan: "Needs to be more obvious").
  const gallery = (on) => { $("gallery").hidden = !on; $("show-examples").setAttribute("aria-pressed", String(on)); if (on) { more(false); sfx("soft-tap", 0.5); } };
  window.roomGallery = gallery;
  $("show-examples").addEventListener("click", () => gallery($("gallery").hidden));
  $("gallery-x").addEventListener("click", () => gallery(false));
  $("examples").addEventListener("click", (e) => { if (e.target.closest("button")) gallery(false); });
  addEventListener("keydown", (e) => { if (e.key === "Escape" && !$("gallery").hidden) gallery(false); });
  $("show-examples").hidden = SHOOT;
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

// One of the example studios: a whole room, with its kit and its people. Undo brings back the room that was there before.
function openExample(e) {
  if (state.carry) { state.pieces.splice(state.sel, 1); state.sel = -1; state.carry = false; state.held = 0; }
  $("unsure").replaceChildren();
  mark();   // whatever isn't a step yet becomes one, so Undo finds it
  for (const k in LOCKS) { state[k] = false; $(LOCKS[k][0]).checked = false; }
  state.runs.clear();
  state.angle = Math.PI / 4; state.side = 0; state.zoom = 1;
  load(e);
  state.dim = 0; lights();   // an example shows its own lights, with the room's off
  walls();
  // The set is there at once. The kit and the people drop in.
  const now = performance.now();
  state.pieces.filter(free).forEach((p, i) => { p.born = now + 250 + i * 110; sfx("clean-mouth-pop", 0.6, 0.25 + i * 0.11, 0.9 + (i % 8) * 0.06); });
  setView("angle");
  mark(); draw();
  say(`${e.name}: ${state.pieces.length} pieces.`);
  const n = cameras().length;
  tell(`${e.name}. ${e.says} Press ${n > 2 ? "1, 2 and 3" : "1 and 2"} to cut between the cameras. Move anything you like: Undo brings it back.`, 9000);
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
    state.dim = 0; lights();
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
    if (p.kind === "support") o.isA = partsSay(p);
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
  const lots = moves.slice(0, 80).map((m) => (Number.isInteger(m?.id) ? byId(m.id) : null)).filter((p) => p && !free(p) && !fixed(p)), ride = riders(lots);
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
  ride();
  for (const p of [...lots, ...fresh_.map(([p]) => p)]) if (puts(p)) rest(p);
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
if (SHOOT) import("./shoot.js");
else claude();
if (!SHOOT) storage().then(async () => {
  try { noteSeen = noteSeen || !!(await db?.doc("sandbox/studio-note").get())?.exists; } catch (e) { /* it may show once more */ }
  if (hush || new URLSearchParams(location.search).get("guide") === "0") return;
  // The first time, the tour opens by itself, on a screen that can't keep things too (Suhail, 1 Jan).
  let had = toured();
  if (db && stored) try { const doc = await db.doc("sandbox/guide").get(); if (doc.exists) had = doc.data()?.json === "done" ? "done" : had || "seen"; } catch (e) { return; }
  if (had === "done") $("showme-top").hidden = true;
  if (had) return;
  guide.open();
});

export { THREE, hook, state, three, piece, adopt, byId, free, roomOf, need, lights, setView, settle, draw, top, asset, look, solidly };
