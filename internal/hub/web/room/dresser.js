import * as THREE from "./vendor/three.module.min.js";
import * as M from "./crew.js";
import { person } from "./mover.js";
import { toy, BITS } from "./toy.js";
import { sixteen } from "./bits.js";
// The mannequin maker, as a dialog the 3D room opens on one person.
//   openDresser({ look, colour, name, height, won, level, onSave }) -> { el, close }
//   look: an outfit id or a look object (see LOOK_KEYS in crowd.js), or nothing for a plain figure. height: 1 is 1.7 m.
//   won: the room's badge ids that are earned. level: the room's level, counted from 0. Nothing here is tied to hiring.
//   onSave({ look, colour, name, height }) is called once, on Save. Locked things that are still on are taken off first.
import { LOOK_KEYS } from "./crowd.js";
// What the sillier bits are earned with: [what it is called, how, the room's badge id or the level to reach].
export const EARN = {
  "hat/cone": ["Moving in", "Put something in the room", "first"],
  "hold/clapper": ["Lights, camera", "Have a camera and a light in the room", "crew"],
  "hat/beret": ["Director's chair", "Look through a camera", "look"],
  "hat/cans": ["Vision mixer", "Cut from one camera to another", "cut"],
  "hold/boom": ["Puppet master", "Pick a person up", "lift"],
  "hat/popcorn": ["Take a seat", "Sit someone on a sofa or chair", "sit"],
  "hat/cowboy": ["On target", "Make a camera or light keep pointing at a person", "aim"],
  "specs/shades": ["Three-point", "Light one person with three lights", "three"],
  "extra/float": ["Mood lighting", "Turn the room lights right down, with a coloured light on", "mood"],
  "hold/camera": ["Smooth operator", "Run a slider while you look through it", "slide"],
  "hat/chef": ["Shelfie", "Put five things on one piece of furniture", "shelfie"],
  "hat/space": ["Collector", "Have three different collectibles in the room", "collector"],
  "top/hivis": ["Roadie", "Group some pieces", "group"],
  "hat/hard": ["Stunt double", "Knock someone over with furniture", "tumble"],
  "hold/trophy": ["In the can", "Save a set-up", "saved"],
  "extra/cape": ["Level 5", "Get to level 5", 5],
  "hat/gorilla": ["Level 7", "Get to level 7", 7],
  "top/space": ["Level 10", "Get to level 10", 10],
  "hat/crown": ["Level 12", "Get to level 12", 12],
};
const how = (e) => `${e[0]}: ${e[1].toLowerCase()}`;
function stage(canvas) {
  const r = new THREE.WebGLRenderer({ canvas, antialias: false, preserveDrawingBuffer: true }); r.shadowMap.enabled = true; r.shadowMap.type = THREE.PCFSoftShadowMap; r.toneMapping = THREE.NeutralToneMapping; r.toneMappingExposure = 1.12;
  const scene = new THREE.Scene(), hemi = new THREE.HemisphereLight("#eef0ff", "#8d7a9c", 2.1), key = new THREE.DirectionalLight("#fff0dc", 2.5), rim = new THREE.DirectionalLight("#a9b4ff", 1.5); key.position.set(-3, 5.2, 4.2); rim.position.set(3.5, 3, -4);
  key.castShadow = true; key.shadow.mapSize.set(1024, 1024); key.shadow.bias = -0.0004; key.shadow.normalBias = 0.025; key.shadow.radius = 5; Object.assign(key.shadow.camera, { left: -3, right: 3, top: 3, bottom: -3, near: 0.5, far: 16 }); scene.add(hemi, key, rim); return { r, scene };
}
const KEPT = "room-builder/kept-looks", had = new Map();   // small pictures made so far, kept between openings
const HTML = `<main><section id="mm-stage"><canvas id="mm-view" aria-label="This person. Drag to spin."></canvas>
 <input id="mm-name" aria-label="Name" maxlength="40" autocomplete="off"><p id="mm-says" role="status"></p>
 <div class="bar"><button id="mm-undo" type="button">Undo</button><button id="mm-zoom" type="button" aria-pressed="false">Close up</button><button id="mm-wild" type="button">Surprise me</button></div></section>
<section id="mm-panel"><nav id="mm-tabs" role="tablist"></nav><div id="mm-opts"></div>
 <footer><button id="mm-cancel" type="button">Cancel</button><button id="mm-save" type="button" class="main">Save this look</button></footer></section></main>`;
const names = (o) => Object.entries(o).map(([k, v]) => [k, Array.isArray(v) ? v[0] : v]);
const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
const NAMES = ["Mike Stand", "Ray Flector", "Jen Erator", "Claire Filter", "Dolly Grip", "Iris Wide", "Gaffer Gav", "Tina Tripod", "Phil Light", "Gimbal Lee", "Bo Keh", "Lens Flair", "Cue Carter", "Roland Sound", "Exposure Joe", "Penny Pan", "Tilt Tony", "Anna Morphic", "Hugh Ditty", "Rhoda Mic"];
// Each tab: groups of [heading, what it changes, what kind of choice, the choices, close up?].
const TABS = {
  Body: [["Body", "sex", "tile", names(M.SEXES)], ["Sizes", null, "slide", [["Height", "height", 0.85, 1.15], ["Weight", "weight", -1, 1], ["Shoulders", "shoulders", -0.6, 1], ["Hips", "hips", -0.6, 1]]], ["Colour", "colour", "dot", M.BODIES], ["Hair", "hair", "tile", names(M.HAIR), 1], ["Hair colour", "hairColour", "dot", [...M.HAIRS, ...M.COLOURS.slice(4, 8)]]],
  Outfits: [["One press, whole outfit", "outfit", "tile", names(M.OUTFITS)]],
  Clothes: [["Top", "top", "tile", names(M.TOPS)], ["Top colour", "topColour", "dot", M.COLOURS], ["Bottoms", "legs", "tile", names(M.LEGS)], ["Bottoms colour", "legColour", "dot", M.COLOURS], ["Shoes", "shoes", "tile", names(M.SHOES)], ["Shoe colour", "shoeColour", "dot", M.COLOURS]],
  Hats: [["Hats", "hat", "tile", names(M.HATS), 1], ["Hat colour", "hatColour", "dot", M.COLOURS], ["Glasses", "specs", "tile", names(M.SPECS), 1]],
  Bits: [["Wearing", "extra", "tile", names(M.EXTRAS)], ["Holding", "hold", "tile", names(M.HOLDS)]],
  Moves: [["Fidgets", "bit", "word", Object.entries(BITS).filter(([k]) => !["trip", "dizzy", "nod"].includes(k)).map(([k, v]) => [k, v[0]])], ["Things to do", "act", "word", [["", "Nothing"], ["yoga", "Yoga"], ["workout", "Workout"], ["guitar", "Guitar"], ["keys", "Keyboard"], ["sing", "Sing"], ["crowd", "In a crowd"], ["dj", "DJ"], ["dance", "Dance"], ["cook", "Cook"], ["bench", "Workbench"], ["mirror", "Make-up"], ["hair", "Do hair"]]]],
};
export function openDresser(o = {}) {
  const dlg = document.createElement("dialog"); dlg.className = "mm"; dlg.setAttribute("aria-label", "Change their look"); dlg.innerHTML = HTML; document.body.append(dlg); dlg.showModal();
  const $ = (id) => dlg.querySelector("#mm-" + id), won = new Set(o.won || []), level = o.level || 0;
  const start = typeof o.look === "string" ? M.OUTFITS[o.look]?.[1] || {} : o.look || {}, BARE = Object.fromEntries(LOOK_KEYS.map((k) => [k, M.DEFAULT[k]]));
  let spec = { ...M.DEFAULT, ...start, colour: o.colour || M.DEFAULT.colour, name: o.name || "Person", height: Math.min(1.15, Math.max(0.85, o.height || 1)) }, shut = false, kept = [];
  const first = { ...spec }, bare = () => Object.fromEntries(LOOK_KEYS.filter((k) => spec[k] !== undefined && spec[k] !== M.DEFAULT[k]).map((k) => [k, spec[k]])), store = () => { try { localStorage.setItem(KEPT, JSON.stringify(kept)); } catch {} };
  try { const k = JSON.parse(localStorage.getItem(KEPT)); if (Array.isArray(k)) kept = k.filter((q) => q && typeof q.look === "object").slice(0, 12); } catch {}
  let act = "", past = [], tab = "Body", who = null, spin = 0, near1 = false, pop = 0, all = false, posed = null, posedAt = 0;
  const s = stage($("view")), cam = new THREE.PerspectiveCamera(24, 1, 0.1, 40), eye = { y: 0.98, d: 6.4 };
  const floor = new THREE.Mesh(new THREE.CircleGeometry(6, 48), new THREE.ShadowMaterial({ opacity: 0.4, color: "#0a0618" })); floor.rotation.x = -Math.PI / 2; floor.receiveShadow = true; s.scene.add(floor);
  const clean = (g) => { g.root.removeFromParent(); g.root.traverse((o) => o.geometry?.dispose()); };
  const world = () => ({ seats: [], cams: [], lights: [], people: [], spots: [] });
  const make = (look, cell) => { const p = toy(person({ ...look, cell }), { x: 0, z: 0, yaw: 0 }); p.wall = 99; p.zlo = -99; p.zhi = 99; p.scene = world(); p.root = p.P.root; return p; };
  function show() { const old = who; who = make(spec, 0.024); who.act = act || null; if (old) { clean(old); who.gap = 2.5; who.P.D.st.v += 1.6; who.P.D.haty.v += 0.6; } s.scene.add(who.root); $("name").value = spec.name; $("undo").disabled = !past.length; }
  const locked = (k, v) => { const e = EARN[`${k}/${v}`]; return !!e && first[k] !== v && (typeof e[2] === "number" ? level < e[2] : !won.has(e[2])); };   // what they came in wearing is theirs to keep
  function change(more, remember = true) { if (remember) { past.push({ ...spec }); if (past.length > 60) past.shift(); } spec = { ...spec, ...more }; pop = performance.now(); show(); }
  function tell() {
    const on = ["hat", "top", "specs", "extra", "hold"].find((k) => locked(k, spec[k]));
    $("says").textContent = on ? `Trying it on. To keep it, earn ${how(EARN[`${on}/${spec[on]}`])}.` : "";
  }
  // One small picture of each choice, drawn a few at a time so the page stays quick.
  const tiny = document.createElement("canvas"), t = stage(tiny), tc = new THREE.PerspectiveCamera(20, 1, 0.1, 40); t.r.setPixelRatio(1); t.r.setSize(200, 200, false); t.r.shadowMap.enabled = false;
  s.scene.background = new THREE.Color("#3a3552"); t.scene.background = new THREE.Color("#2c2745"); floor.material = new THREE.MeshStandardMaterial({ color: "#5a5273", roughness: 0.9 });
  let queue = [];
  function picture(k, v, near) {
    const look = { ...spec, height: 1, ...(k === "outfit" ? M.OUTFITS[v][1] : k === "kept" ? { ...BARE, ...kept[v].look, colour: kept[v].colour } : { [k]: v }) }; if (k !== "hold" && k !== "outfit" && k !== "kept") look.hold = "none";
    if (k === "hair" || k === "specs" || k === "sex") look.hat = "none"; if (["top", "sex"].includes(k)) look.extra = "none"; if (k === "extra" && v !== "none" && look.top === "space") look.top = "tee";
    const id = `${k}${near}` + JSON.stringify({ ...look, name: 0 }); if (had.has(id)) return had.get(id);
    const g = make(look, 0.034); g.auto = false; g.yaw = g.face = k === "shoes" ? 0.5 : 0.3; if (look.hold && look.hold !== "none") { g.P.D.sx1.x = -0.5; g.P.D.ex1.x = -1.3; } for (let i = 0; i < 3; i++) g.tick(0.016); if (look.hold && look.hold !== "none") { g.P.D.sx1.x = -0.5; g.P.D.ex1.x = -1.3; g.P.step(0); } t.scene.add(g.root);
    const at = (y, d) => { tc.position.set(0, y + 0.05, d); tc.lookAt(0, y, 0); };
    if (k === "shoes") at(0.12, 1.7); else if (k === "legs") at(0.5, 3.1); else if (near) at(k === "hat" ? 1.67 : 1.58, k === "hat" ? 1.78 : 1.35); else if (k === "top") at(1.12, 2.7); else if (k === "pose") { at(1, 6.4); } else at(0.95, 5.8);
    t.r.render(t.scene, tc); sixteen(t.r); clean(g); const u = tiny.toDataURL("image/webp", 0.85); had.set(id, u); if (had.size > 400) had.delete(had.keys().next().value); return u;
  }
  function draw() {
    for (const b of $("tabs").children) b.setAttribute("aria-selected", b.textContent === tab);
    const box = $("opts"), keep = box.dataset.tab === tab ? box.scrollTop : 0; box.dataset.tab = tab; box.replaceChildren(); queue = [];
    for (const [title, k, kind, list, near] of TABS[tab]) {
      const h = document.createElement("h2"); h.textContent = title; box.append(h);
      const w = document.createElement("div"); w.className = kind === "tile" ? "tiles" : kind === "dot" ? "dots" : ""; box.append(w);
      if (kind === "slide") for (const [label, key, a, b] of list) { const l = document.createElement("label"), i = document.createElement("input"); l.className = "sl"; l.append(label, i); Object.assign(i, { type: "range", min: a, max: b, step: 0.01, value: spec[key], id: "s-" + key }); let first = true; i.oninput = () => { change({ [key]: +i.value }, first); first = false; pop = 0; }; i.onchange = () => { first = true; }; w.append(l); }
      if (kind === "dot") for (const c of list) { const b = document.createElement("button"); b.style.setProperty("--c", c); b.setAttribute("aria-label", `${title} ${c}`); b.setAttribute("aria-pressed", spec[k] === c); b.onclick = () => { change({ [k]: c }); draw(); }; w.append(b); }
      if (kind === "word") { w.className = "words"; for (const [v, name] of list) { const b = document.createElement("button"); b.textContent = name; if (k === "act") b.setAttribute("aria-pressed", act === v); b.onclick = () => { if (k === "bit") { act = ""; who.act = null; who.hand = Math.random() < 0.5 ? 0 : 1; who.set(v); } else { act = v; who.act = v || null; who.set("stand"); } draw(); }; w.append(b); } }
      if (kind === "tile") for (const [v, name] of list) {
        const b = document.createElement("button"), sp = document.createElement("span"), ph = document.createElement("div"), lock = locked(k, v); ph.className = "ph"; b.className = "tile" + (lock ? " lock" : ""); sp.textContent = name; b.append(ph, sp); b.setAttribute("aria-pressed", k === "outfit" ? Object.entries(M.OUTFITS[v][1]).every(([a, c]) => spec[a] === c) : spec[k] === v); b.dataset.v = `${k}/${v}`;
        if (EARN[`${k}/${v}`]) b.title = how(EARN[`${k}/${v}`]); if (lock) { b.append(document.createElement("b")); b.setAttribute("aria-label", `${name}. Locked. ${how(EARN[`${k}/${v}`])}`); }
        b.onclick = () => { const m = k === "outfit" ? { ...M.OUTFITS[v][1] } : { [k]: v }, h = m.hold ?? (k === "pose" ? null : spec.hold);
          change(m); for (const o of w.children) o.setAttribute("aria-pressed", o === b); tell(); }; w.append(b); queue.push(() => { const i = new Image(); i.alt = ""; i.src = picture(k, v, near); ph.replaceWith(i); });
      }
    }
    if (tab === "Outfits") {   // looks kept from other people, to put on this one
      const h = document.createElement("h2"), w = document.createElement("div"), ws = document.createElement("div"), add = document.createElement("button"); h.textContent = "Looks you kept"; w.className = "tiles"; ws.className = "words"; ws.style.marginTop = "10px"; add.type = "button"; add.textContent = "Keep this look"; add.id = "mm-keep";
      add.onclick = () => { kept.unshift({ name: spec.name, colour: spec.colour, look: bare() }); kept.length = Math.min(kept.length, 12); store(); draw(); $("says").textContent = "Kept. Open anyone else and it is under Outfits."; }; ws.append(add);
      kept.forEach((q, n) => { const b = document.createElement("button"), sp = document.createElement("span"), ph = document.createElement("div"), same = JSON.stringify(q.look) === JSON.stringify(bare()) && q.colour === spec.colour; ph.className = "ph"; b.type = "button"; b.className = "tile"; sp.textContent = q.name; b.append(ph, sp); b.setAttribute("aria-pressed", same);
        b.onclick = () => { change({ ...BARE, ...q.look, colour: q.colour }); draw(); }; w.append(b); queue.push(() => { const i = new Image(); i.alt = ""; i.src = picture("kept", n, 0); ph.replaceWith(i); });
        if (same) { const x = document.createElement("button"); x.type = "button"; x.textContent = `Forget ${q.name}`; x.onclick = () => { kept.splice(n, 1); store(); draw(); }; ws.append(x); } });
      box.append(h, w, ws);
    }
    box.scrollTop = keep; tell();
  }
  for (const n of Object.keys(TABS)) { const b = document.createElement("button"); b.textContent = n; b.setAttribute("role", "tab"); b.onclick = () => { tab = n; draw(); }; $("tabs").append(b); }
  const any = (a) => a[Math.floor(Math.random() * a.length)], few = (k, o, none = 0.4) => { if (Math.random() < none) return Object.keys(o)[0]; return any(Object.keys(o).filter((v) => !locked(k, v))); };
  $("wild").onclick = () => {
    const r = (a, b) => a + Math.random() * (b - a), hold = few("hold", M.HOLDS, 0.6);
    change({ name: any(NAMES), sex: any(["none", "man", "woman"]), height: r(0.9, 1.1), weight: Math.random() < 0.6 ? r(-0.4, 0.4) : r(0.4, 1), shoulders: r(-0.2, 0.5), hips: r(-0.2, 0.5), colour: any(M.BODIES), hair: any(Object.keys(M.HAIR)), hairColour: any(M.HAIRS), top: few("top", M.TOPS, 0), topColour: any(M.COLOURS), legs: any(Object.keys(M.LEGS).slice(1)), legColour: any(M.COLOURS), shoes: any(Object.keys(M.SHOES).slice(1)), shoeColour: any(M.COLOURS), hat: few("hat", M.HATS, 0.35), hatColour: any(M.COLOURS), specs: few("specs", M.SPECS, 0.6), extra: few("extra", M.EXTRAS, 0.5), hold });
    if (spec.top === "none") change({ top: "tee" }, false); draw();
  };
  $("undo").onclick = () => { if (past.length) { spec = past.pop(); show(); draw(); } };
  $("zoom").onclick = () => { near1 = !near1; $("zoom").setAttribute("aria-pressed", near1); };
  $("name").onchange = (e) => { change({ name: e.target.value.trim().slice(0, 40) || spec.name }); };
  let from = null; const v = $("view");
  v.onpointerdown = (e) => { from = [e.clientX, spin, e.clientY]; v.setPointerCapture(e.pointerId); }; v.onpointermove = (e) => { if (from) spin = from[1] + (e.clientX - from[0]) * 0.011; }; v.onpointerup = (e) => { if (from && Math.abs(e.clientX - from[0]) + Math.abs(e.clientY - from[2]) < 6) who.poke(performance.now() / 1000); from = null; }; v.onpointercancel = () => { from = null; };
  s.r.setPixelRatio(1); const size = () => { const b = $("stage").getBoundingClientRect(); s.r.setSize(Math.round(b.width / 2), Math.round(b.height / 2), false); cam.aspect = b.width / b.height; cam.updateProjectionMatrix(); }; const sizer = new ResizeObserver(size); sizer.observe($("stage")); size();
  function frame(now) {
    if (shut) return; requestAnimationFrame(frame); if (!who) return;
    const dt = Math.min(0.05, (now - (frame.last || now)) / 1000); frame.last = now; who.yaw = who.face = spin + 0.12; who.x = who.z = 0; if (spec.hold && spec.hold !== "none" && who.mode === "stand" && !who.act) { who.P.D.sx1.to = -0.5; who.P.D.ex1.to = -1.3; } who.tick(still ? 0.0001 : dt);

    const wide = Math.min(1, cam.aspect / 0.62), y = near1 ? 1.56 * spec.height : 0.98, d = (near1 ? 2.5 : 5.7) / wide, e = still ? 1 : 0.14; eye.y += (y - eye.y) * e; eye.d += (d - eye.d) * e; cam.position.set(0, eye.y + 0.12, eye.d); cam.lookAt(0, eye.y, 0);
    s.r.render(s.scene, cam); sixteen(s.r); if (queue.length) queue.shift()();
  }
    function close() { if (shut) return; shut = true; sizer.disconnect(); for (const n of KEYS) removeEventListener(n, hush, true); if (who) clean(who); for (const x of [s, t]) { x.r.dispose(); x.r.forceContextLoss(); } dlg.close(); dlg.remove(); o.onClose?.(); }
    const hush = (e) => e.stopPropagation(), KEYS = ["keydown", "keyup", "keypress"]; for (const n of KEYS) addEventListener(n, hush, true);   // the room's own keys (Delete, S, arrows) stay asleep while this is open
  $("cancel").onclick = close; dlg.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
    $("save").onclick = () => { const off = {}; for (const k of ["hat", "top", "specs", "extra", "hold"]) if (locked(k, spec[k])) off[k] = k === "top" ? "tee" : "none"; spec = { ...spec, ...off }; const out = { look: bare(), colour: spec.colour, name: spec.name }; if (spec.height !== first.height) out.height = spec.height; close(); o.onSave?.(out); };
    show(); draw(); requestAnimationFrame(frame);
    return { el: dlg, close, who: () => who, left: () => queue.length, set: (x, tb) => { change(x); if (tb) tab = tb; draw(); } };
  }

