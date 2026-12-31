// What the sandbox draws itself: people, cameras and lights. Furniture comes from model files.
// Everything here faces +z and stands on y = 0.

import * as THREE from "./vendor/three.module.min.js";

// Light in three hard steps, not a smooth fade: the shading of an old console game.
export const ramp = new THREE.DataTexture(new Uint8Array([120, 190, 255]), 3, 1, THREE.RedFormat);
ramp.minFilter = ramp.magFilter = THREE.NearestFilter;
ramp.needsUpdate = true;
export const flat = (colour, more = {}) => new THREE.MeshToonMaterial({ color: colour, gradientMap: ramp, ...more });

// A dark line along every hard edge, one pixel wide: the outline that pixel art has.
export const INK = new THREE.LineBasicMaterial({ color: "#2a2233" });
export const FAINT = new THREE.LineBasicMaterial({ color: "#a39db5", transparent: true, opacity: 0.5, depthWrite: false });
export function outlined(thing) {
  const meshes = [];
  thing.traverse((o) => { if (o.isMesh && !o.userData.plain) meshes.push(o); });
  for (const m of meshes) {
    m.geometry.userData.edges ||= new THREE.EdgesGeometry(m.geometry, 35);
    m.add(new THREE.LineSegments(m.geometry.userData.edges, INK));
  }
  return thing;
}

function part(g, geometry, colour, x, y, z, scale, turn) {
  const m = new THREE.Mesh(geometry, typeof colour === "string" ? flat(colour) : colour);
  m.position.set(x, y, z);
  if (scale) m.scale.set(...scale);
  if (turn) m.rotation.set(...turn);
  g.add(m);
  return m;
}
const ball = (r) => new THREE.SphereGeometry(r, 20, 14);
const limb = (r, len) => new THREE.CapsuleGeometry(r, len, 5, 12);
const pivot = (parent, x, y, z) => { const g = new THREE.Group(); g.position.set(x, y, z); parent.add(g); return g; };

// ---------- people ----------
// All 1.7 m tall before scaling. The jointed ones bend at the hip, knee, shoulder and elbow,
// so they can sit down, and dangle when you pick them up.

const PALE = "#f1eef8", DARK = "#2a2733", WOOD = "#d8c3a0";
const HIP = 0.8;

function jointed(look) {
  const root = new THREE.Group(), body = pivot(root, 0, 0, 0), legs = [], arms = [];
  look.trunk(body);
  for (const s of [-1, 1]) {
    const thigh = pivot(body, s * 0.09, HIP, 0), knee = pivot(thigh, 0, -0.39, 0);
    look.thigh(thigh); look.shin(knee);
    legs.push({ thigh, knee });
    const shoulder = pivot(body, s * 0.235, 1.29, 0), elbow = pivot(shoulder, 0, -0.3, 0);
    look.upper(shoulder); look.fore(elbow);
    arms.push({ shoulder, elbow, side: s });
  }
  root.userData.rig = { body, legs, arms };
  return root;
}

export const PEOPLE = {
  // An artist's wooden mannequin: jointed, one colour, no face.
  mannequin() {
    return jointed({
      trunk(g) {
        part(g, ball(0.13), WOOD, 0, 1.55, 0, [1, 1.2, 1.05]);
        part(g, new THREE.CylinderGeometry(0.04, 0.045, 0.1, 12), WOOD, 0, 1.38, 0);
        part(g, ball(0.2), WOOD, 0, 1.19, 0, [1, 0.95, 0.62]);
        part(g, ball(0.12), WOOD, 0, 0.98, 0, [1, 0.9, 0.85]);
        part(g, ball(0.17), WOOD, 0, 0.84, 0, [1, 0.6, 0.72]);
      },
      thigh(g) { part(g, limb(0.062, 0.26), WOOD, 0, -0.19, 0); part(g, ball(0.062), WOOD, 0, -0.39, 0); },
      shin(g) { part(g, limb(0.05, 0.26), WOOD, 0, -0.19, 0); part(g, ball(0.07), WOOD, 0, -0.37, 0.05, [0.9, 0.55, 1.7]); },
      upper(g) { part(g, ball(0.06), WOOD, 0, 0, 0); part(g, limb(0.042, 0.2), WOOD, 0, -0.15, 0); part(g, ball(0.047), WOOD, 0, -0.3, 0); },
      fore(g) { part(g, limb(0.038, 0.2), WOOD, 0, -0.14, 0); part(g, ball(0.05), WOOD, 0, -0.3, 0, [0.8, 1.2, 1]); },
    });
  },
  // Like a character you make on a games console: round head with hair, arms and legs.
  figure(c) {
    return jointed({
      trunk(g) {
        part(g, new THREE.CylinderGeometry(0.2, 0.15, 0.52, 20), c, 0, 1.05, 0, [1, 1, 0.62]);
        part(g, ball(0.2), c, 0, 1.3, 0, [1, 0.3, 0.62]);
        part(g, new THREE.CylinderGeometry(0.05, 0.05, 0.1, 12), PALE, 0, 1.36, 0);
        part(g, ball(0.17), PALE, 0, 1.52, 0);
        part(g, new THREE.SphereGeometry(0.178, 20, 10, 0, Math.PI * 2, 0, Math.PI * 0.5), DARK, 0, 1.53, -0.005, null, [-0.45, 0, 0]);
        for (const s of [-1, 1]) part(g, ball(0.02), DARK, s * 0.06, 1.52, 0.158);
      },
      thigh(g) { part(g, limb(0.075, 0.24), DARK, 0, -0.19, 0); },
      shin(g) { part(g, limb(0.068, 0.24), DARK, 0, -0.19, 0); part(g, ball(0.085), DARK, 0, -0.37, 0.05, [1, 0.6, 1.6]); },
      upper(g) { part(g, limb(0.055, 0.2), c, 0, -0.15, 0); },
      fore(g) { part(g, limb(0.05, 0.18), c, 0, -0.13, 0); part(g, ball(0.06), PALE, 0, -0.29, 0); },
    });
  },
  // A board-game piece: one smooth body and a head, with a visor to show which way it faces.
  pawn(c) {
    const root = new THREE.Group(), body = pivot(root, 0, 0, 0);
    const profile = [[0, 0], [0.24, 0], [0.25, 0.04], [0.21, 0.1], [0.12, 0.5], [0.085, 1.0], [0.1, 1.22], [0.13, 1.27], [0, 1.3]].map(([x, y]) => new THREE.Vector2(x, y));
    part(body, new THREE.LatheGeometry(profile, 28), c, 0, 0, 0);
    part(body, ball(0.2), PALE, 0, 1.5, 0);
    part(body, ball(0.13), DARK, 0, 1.52, 0.1, [1.1, 0.4, 1]);
    root.userData.rig = { body, legs: [], arms: [] };
    return root;
  },
};

// How high the top of the head is, for a person this tall who stands, or sits on a seat this high.
export const headOf = (h, seat) => (seat == null ? h : seat + 0.07 * h / 1.7 + (1.7 - HIP) * h / 1.7);

// Stand, or sit with the hips on a seat. `seat` is the seat's height in the person's own units (1.7 tall), or null.
export function setPose(rig, seat) {
  const sit = seat != null;
  rig.body.rotation.set(0, 0, 0);
  if (!rig.legs.length) {   // the game piece just gets shorter
    rig.body.position.y = 0;
    rig.body.scale.y = sit ? (seat + 0.07 + 1.7 - HIP) / 1.7 : 1;
    return;
  }
  rig.body.position.y = sit ? seat + 0.07 - HIP : 0;
  for (const l of rig.legs) { l.thigh.rotation.set(sit ? -Math.PI / 2 : 0, 0, 0); l.knee.rotation.set(sit ? Math.PI / 2 : 0, 0, 0); }
  for (const a of rig.arms) { a.shoulder.rotation.set(sit ? -0.55 : 0, 0, a.side * 0.07); a.elbow.rotation.set(sit ? -0.85 : 0, 0, 0); }
}

// Picked up: it hangs from your hand, arms loose, legs trailing behind the way it is carried.
// `k` runs from 0 (on the floor) to 1 (fully lifted); `fore` and `side` are how far it swings, in radians.
export function dangle(rig, t, k, fore = 0, side = 0) {
  rig.body.position.y = 0;
  rig.body.scale.y = 1;
  rig.body.rotation.set(0, 0, 0);
  rig.legs.forEach((l, i) => {
    l.thigh.rotation.set((0.12 + fore * 0.9 + Math.sin(t * 0.004 + i * 2.4) * 0.07) * k, 0, (side * 0.5) * k);
    l.knee.rotation.set((0.3 + Math.abs(fore) * 0.5 + Math.sin(t * 0.005 + i * 1.3) * 0.08) * k, 0, 0);
  });
  rig.arms.forEach((a, i) => {
    a.shoulder.rotation.set((fore * 0.7 + Math.sin(t * 0.0035 + i) * 0.06) * k, 0, (a.side * 0.42 + side * 0.6) * k);
    a.elbow.rotation.set(-0.25 * k, 0, 0);
  });
}

// ---------- cameras and lights ----------

const STAND = "#b9b5c9", BODY = "#5a5870", BLACK = "#1b1a23";
const CARBON = "#35333f", STEEL = "#dcdae6", ORANGE = "#ee7a2c", SILVER = "#c9c9d6";
// What tells one maker's stand from another's: the colour of its legs, how thick they are, how far they spread, and wheels.
// What each real stand and tripod looks like, from its photo: tube colour and width, how wide the legs go, the braces
// from the hub to each leg, the rings on its collars, and what sets it apart.
const RED = "#d8323c", TUBE = "#2b2c33", RUBBER = "#1b1a20";
const LEGS = {
  tribex: { colour: TUBE, thick: 0.024, head: "fluid", feet: RUBBER },
  treeroot: { colour: TUBE, thick: 0.026, taper: 0.55, wide: 0.72, head: "ball", collars: "#3a3b44", feet: RUBBER, flat: true },
  standC: { colour: CARBON },
  stand220: { colour: TUBE, thick: 0.015, legThick: 0.011, wide: 1.35, low: 0.6, brace: RED, hub: RED, spigot: true },
  stand300: { colour: "#c9cad2", thick: 0.028, legThick: 0.016, wide: 1.3, low: 0.5, wheels: RED, brace: RED, hub: RED, grip: true, bag: true },
  standA: { head: "ball" }, standB: { head: "ball" },
  ls285: { colour: "#3a3b44", thick: 0.02, legThick: 0.02, brace: "#c99a6b", ring: "#d9b24c", post: true, feet: RUBBER, spigot: true },
  boom: { arm: BLACK, wheel: "#d9d6e2", bag: true },
};
const rod = (g, a, b, r0, r1, colour) => {
  const m = part(g, new THREE.CylinderGeometry(r0, r1, a.distanceTo(b), 6), colour, 0, 0, 0);
  m.position.copy(a).add(b).multiplyScalar(0.5); m.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), a.clone().sub(b).normalize());
  return m;
};
function tripod(g, top, spread, look = {}) {
  const lift = look.wheels ? 0.07 : 0, head = new THREE.Vector3(0, top, 0), t = look.legThick || look.thick || 0.02, wide = spread * (look.wide || 1);
  for (let i = 0; i < 3; i++) {
    const a = i * Math.PI * 2 / 3 + Math.PI / 6, foot = new THREE.Vector3(Math.sin(a) * wide, lift, Math.cos(a) * wide), at = (k) => head.clone().lerp(foot, k);
    rod(g, head, foot, t, t * (look.taper || 1), look.colour || STAND);
    // Twist collars bunched towards the foot, a rubber foot, a brace in from the hub, and a castor with a coloured rim.
    if (look.collars && top > 0.3) for (const k of [0.62, 0.74, 0.86]) rod(g, at(k - 0.03), at(k + 0.03), t * 0.95, t * 0.85, look.collars);
    if (look.feet) part(g, ball(t * 0.9), look.feet, foot.x, Math.max(lift, t * 0.5), foot.z);
    if (look.brace && top > 0.12) rod(g, new THREE.Vector3(0, top * 0.42, 0), at(0.55), 0.006, 0.006, look.brace);
    if (look.wheels) { part(g, ball(0.04), BLACK, foot.x, 0.04, foot.z); part(g, new THREE.TorusGeometry(0.036, 0.008, 6, 14), typeof look.wheels === "string" ? look.wheels : BLACK, foot.x, 0.04, foot.z, null, [0, a, 0]); }
  }
  if (look.brace && top > 0.12) part(g, new THREE.CylinderGeometry(0.03, 0.03, 0.035, 10), look.hub || BLACK, 0, top * 0.42, 0);
}
const along = [Math.PI / 2, 0, 0];   // turns a cylinder to lie along z

// The kinds of light, and what each does to the light it gives: [label, usual spread, softness of its edge, strength]
export const LIGHTS = {
  softbox: ["COB with a softbox", 90, 0.85, 1],
  cob: ["COB spotlight, bare reflector", 55, 0.2, 1.35],
  lantern: ["COB with a lantern", 360, 1, 0.8],
  panel: ["LED panel", 100, 0.6, 0.9],
  tube: ["Small tube light", 360, 1, 0.3],
};
// The ones that shine all round, not in a beam.
export const ROUND = { lantern: true, tube: true };

// A stand with a boom arm: the stand is off to one side, and the arm carries the lamp or camera out over the set.
// The arm keeps its own direction while what hangs from it turns, so it is a part of its own, like a slider's rail.
// `above` is how far over the lens or lamp the arm's tip is.
function boomArm(g, H, reach, above, look = {}) {
  const b = pivot(g, 0, 0, 0), r = reach || 1.2, up = new THREE.Vector3(0, 1, 0), STAND = look.colour || "#b9b5c9";
  const top = Math.max(0.5, H + above - Math.min(0.6, r * 0.3)), legs = Math.min(0.8, top * 0.45), foot = pivot(b, -r, 0, 0);
  tripod(foot, legs, 0.42, look);
  part(foot, new THREE.CylinderGeometry(0.022, 0.022, Math.max(0.02, top - legs), 8), STAND, 0, (legs + top) / 2, 0);
  const tip = new THREE.Vector3(0, H + above, 0), turn = new THREE.Vector3(-r, top, 0), way = tip.clone().sub(turn).normalize();
  const tail = turn.clone().addScaledVector(way, -Math.min(0.6, 0.25 + r * 0.25));
  const arm = part(b, new THREE.CylinderGeometry(0.016, 0.016, tip.distanceTo(tail), 8), look.arm || STAND, 0, 0, 0);
  arm.position.copy(tip).add(tail).multiplyScalar(0.5); arm.quaternion.setFromUnitVectors(up, way);
  part(b, new THREE.BoxGeometry(0.07, 0.07, 0.07), look.arm ? BLACK : BODY, turn.x, turn.y, turn.z);
  if (look.wheel) part(b, new THREE.CylinderGeometry(0.04, 0.04, 0.02, 12), look.wheel, turn.x, turn.y, turn.z + 0.045, null, along);
  if (look.bag) {
    // A sandbag hangs off the short end.
    const end = tail.clone().addScaledVector(way, 0.03);
    part(b, new THREE.CylinderGeometry(0.004, 0.004, 0.1, 5), BLACK, end.x, end.y - 0.05, end.z);
    part(b, new THREE.BoxGeometry(0.16, 0.12, 0.09), BLACK, end.x, end.y - 0.15, end.z);
  } else {
    const weight = part(b, new THREE.CylinderGeometry(0.055, 0.055, 0.13, 10), BLACK, 0, 0, 0);
    weight.position.copy(tail).addScaledVector(way, 0.05); weight.quaternion.setFromUnitVectors(up, way);
  }
  part(b, new THREE.CylinderGeometry(0.012, 0.012, above, 6), STAND, 0, H + above / 2, 0);
  g.userData.boom = b;
}

// A light stand, this high: short legs low down, and a long thin pole.
function standing(g, up, look = {}) {
  const legs = Math.min(0.8, (up + 0.1) * 0.45) * (look.low || 1), t = (look.thick || 0.02) + 0.002;
  tripod(g, legs, Math.min(0.36, 0.12 + legs * 0.3 / (look.low || 1)), look);
  part(g, new THREE.CylinderGeometry(t * 0.8, t, Math.max(0.02, up - legs), 8), look.colour || STAND, 0, (legs + up) / 2, 0);
  // The collars where it telescopes, and a ball head on the ones that have one.
  for (const k of [0.45, 0.75]) if (up - legs > 0.5) {
    const y = legs + (up - legs) * k;
    part(g, new THREE.CylinderGeometry(t + 0.008, t + 0.008, 0.04, 8), BLACK, 0, y, 0);
    if (look.ring) part(g, new THREE.CylinderGeometry(t + 0.01, t + 0.01, 0.008, 8), look.ring, 0, y - 0.024, 0);
  }
  // The column carries on down to the floor as a fourth foot, with a measuring scale printed on it.
  if (look.post && legs > 0.1) {
    part(g, new THREE.CylinderGeometry(t, t, legs, 8), look.colour || STAND, 0, legs / 2, 0);
    for (let y = 0.06; y < legs - 0.04; y += 0.05) part(g, new THREE.BoxGeometry(0.012, 0.004, 0.003), "#f3f1fa", 0, y, t);
  }
  if (look.grip && up - legs > 0.5) part(g, new THREE.CylinderGeometry(t + 0.006, t + 0.006, 0.16, 8), BLACK, 0, legs + (up - legs) * 0.25, 0);
  if (look.bag && legs > 0.1) { part(g, new THREE.BoxGeometry(0.2, 0.09, 0.12), BLACK, 0.11, 0.1, 0); part(g, new THREE.BoxGeometry(0.2, 0.012, 0.03), RED, 0.11, 0.146, 0); }
  if (look.spigot) part(g, new THREE.CylinderGeometry(0.009, 0.009, 0.04, 8), "#9c9ca8", 0, up + 0.01, 0);
  if (look.head === "ball" && !headOn(g, look.real || "treeroot", up)) part(g, ball(0.032), BLACK, 0, up - 0.02, 0);
}
// A model of a real tripod head, stood so that its plate is at `up`. Says how far below `up` its base is, or 0 with no model.
function headOn(g, key, up) {
  const k = KIT.get(key);
  if (!k || k.part !== "head" || up < 0.3) return 0;
  const tall = (k.joints?.plate?.[1] || 0.08) * KIT_SCALE;
  kitPart(g, key, 0, up - tall, 0);
  return tall;
}

// Models of the real kit, by what the room calls each thing ("a7iv", "lens35", "rc100c"). One that is here is drawn in
// place of the shape made in code; the rest keep their drawing. See kit/README.md for what a model has to be.
// The room draws kit about twice life size, so that a camera can be seen across a room. Real-size models are scaled to match.
export const KIT = new Map(), KIT_SCALE = 2;
function kitPart(parent, key, x, y, z, scale, which = "model") {
  const k = KIT.get(key);
  if (!k || !k[which]) return null;
  const m = k[which].clone(true);
  m.scale.set(...(scale || [KIT_SCALE, KIT_SCALE, KIT_SCALE])); m.position.set(x, y, z);
  m.traverse((o) => { o.userData.plain = true; });
  parent.add(m);
  return { ...k, at: (name) => (k.joints?.[name] || [0, 0, 0]).map((v) => v * KIT_SCALE) };
}

// How much height a gimbal takes between what it stands on and the camera's foot: a real one's model says.
// Kit is drawn twice life size so it reads in the room, but a gimbal's height is all grip: at that size it stood 61 cm
// over a slider, where a real RS 4 is 31 cm (Suhail, 31 Dec: "way too tall"). It is drawn just big enough to hold the camera.
export const GIMBAL_SCALE = 1.4;
export const gimbalLift = (name) => { const k = KIT.get(name); return k?.joints?.plate && !k.part ? k.joints.plate[1] * GIMBAL_SCALE : 0.33; };

// Each camera body: how big, what colour, and what sets it apart. `own` ones have their lens built in.
const BODIES = {
  "": { w: 0.22, h: 0.17, d: 0.26, colour: BODY, hump: true },
  a7iv: { w: 0.23, h: 0.17, d: 0.26, colour: "#454356", hump: true, grip: true, ring: ORANGE, dial: "#c9c9d6" },
  a7iii: { w: 0.21, h: 0.16, d: 0.24, colour: "#5d5b70", hump: true, grip: true, ring: SILVER },
  fx30: { w: 0.2, h: 0.15, d: 0.3, colour: "#8a889c", handle: true, grip: true, ring: ORANGE, tally: true },
  action5: { w: 0.15, h: 0.1, d: 0.07, colour: "#2c2b36", own: "action", x: 0.03, y: -0.012 },
  osmo360: { w: 0.1, h: 0.17, d: 0.06, colour: "#3a3947", own: "dome", y: -0.045 },
  x5: { w: 0.075, h: 0.22, d: 0.05, colour: "#22212b", own: "dome", y: -0.07 },
};
// Each lens: how long, how wide at the mount and at the front, its colour, and the colour of its ring.
const BARRELS = {
  lens35: [0.2, 0.07, 0.08, BLACK, SILVER], lens1625: [0.15, 0.06, 0.066, BLACK, ORANGE], lens2450: [0.18, 0.062, 0.07, BLACK, ORANGE],
  lens70200: [0.38, 0.06, 0.076, "#ebe8f2", ORANGE, true], lens11: [0.1, 0.05, 0.056, BLACK, SILVER], lens1770: [0.24, 0.058, 0.07, BLACK, "#d9b95c"],
};
// A lens of any make is as long as its focal length makes it.
const barrelOf = (p) => BARRELS[p.glass] || [0.1 + Math.min(200, Math.max(11, p.lens || 35)) / 200 * 0.26, 0.06, (p.lens || 35) < 24 ? 0.075 : 0.068, BLACK, ""];
function camera(head, p) {
  const b = BODIES[p.hire] || BODIES[""], x = b.x || 0, y = b.y || 0, front = b.d / 2;
  const real = kitPart(head, p.hire, 0, 0, front);
  if (!real) {
    part(head, new THREE.BoxGeometry(b.w, b.h, b.d), b.colour, x, y, 0);
    if (b.hump) part(head, new THREE.BoxGeometry(0.08, 0.05, 0.1), b.colour, 0, b.h / 2 + 0.015, -0.04);
    if (b.grip) part(head, new THREE.BoxGeometry(0.05, b.h * 0.86, 0.09), BLACK, -b.w / 2 + 0.015, -0.008, front + 0.03);
    if (b.dial) for (const dx of [0.07, -0.075]) part(head, new THREE.CylinderGeometry(0.022, 0.022, 0.022, 10), b.dial, dx, b.h / 2 + 0.011, -0.02);
    if (b.handle) {
      for (const z of [-0.09, 0.09]) part(head, new THREE.BoxGeometry(0.03, 0.07, 0.03), BLACK, 0, b.h / 2 + 0.035, z);
      part(head, new THREE.BoxGeometry(0.04, 0.03, 0.26), BLACK, 0, b.h / 2 + 0.08, 0);
    }
    if (b.tally) part(head, new THREE.BoxGeometry(0.03, 0.015, 0.006), new THREE.MeshBasicMaterial({ color: "#ff4d4d" }), b.w / 2 - 0.04, b.h / 2 - 0.02, front + 0.003);
    // A small camera needs something between it and the plate it stands on.
    if (y - b.h / 2 > -0.08) part(head, new THREE.CylinderGeometry(0.014, 0.014, y - b.h / 2 + 0.09, 6), STAND, x, (y - b.h / 2 - 0.09) / 2, 0);
  }
  let end = front;
  if (b.own === "action") {
    if (!real) { part(head, new THREE.CylinderGeometry(0.036, 0.04, 0.03, 14), BLACK, 0, 0, front + 0.015, null, along); part(head, new THREE.CylinderGeometry(0.026, 0.026, 0.01, 12), "#8fd3ff", 0, 0, front + 0.032, null, along); part(head, new THREE.BoxGeometry(0.05, 0.04, 0.004), "#4a3d8a", 0.07, y, front + 0.002); }
    end = front + 0.035;
  } else if (b.own === "dome") {
    if (!real) for (const s of [-1, 1]) part(head, ball(0.036), "#8fd3ff", 0, 0, s * (front - 0.008), [1, 1, 0.6]);
    end = front + 0.02;
  } else if (!kitPart(head, p.glass, 0, 0, front)) {
    const [len, back, wide, colour, ring, foot] = barrelOf(p);
    part(head, new THREE.CylinderGeometry(wide, back, len, 16), colour, 0, 0, front + len / 2, null, along);
    // The ring you focus with, the maker's coloured ring by the mount, and the glass.
    part(head, new THREE.CylinderGeometry((back + wide) / 2 + 0.006, (back + wide) / 2 + 0.006, len * 0.22, 16), colour === BLACK ? "#34323f" : "#2a2933", 0, 0, front + len * 0.6, null, along);
    if (ring) part(head, new THREE.CylinderGeometry(back + 0.005, back + 0.005, 0.012, 16), ring, 0, 0, front + 0.02, null, along);
    if (b.ring && !ring) part(head, new THREE.CylinderGeometry(back + 0.005, back + 0.005, 0.012, 16), b.ring, 0, 0, front + 0.008, null, along);
    part(head, new THREE.CylinderGeometry(wide * 0.8, wide * 0.8, 0.014, 16), "#8fd3ff", 0, 0, front + len + 0.004, null, along);
    // A long lens has a collar and a foot of its own.
    if (foot) { part(head, new THREE.CylinderGeometry(back + 0.012, back + 0.012, 0.04, 16), "#2a2933", 0, 0, front + len * 0.3, null, along); part(head, new THREE.BoxGeometry(0.04, 0.05, 0.07), "#2a2933", 0, -back - 0.03, front + len * 0.3); }
    end = front + len;
  } else end = front + (KIT.get(p.glass).joints?.front?.[2] || 0.1) * KIT_SCALE;
  if (p.prompter) {
    // A teleprompter: a hood in front of the lens, with the glass the words are read from.
    part(head, new THREE.BoxGeometry(0.44, 0.34, 0.26), BLACK, 0, 0.02, end + 0.15);
    part(head, new THREE.BoxGeometry(0.38, 0.25, 0.012), "#4a3d8a", 0, 0.02, end + 0.286);
  }
}
// Each softbox: how wide, how deep, and how many sides. The lamp inside lights the room the same whichever it is.
const BOXES = { "": [0.45, 0.36, 8], softbox: [0.47, 0.42, 16], ps30: [0.27, 0.24, 8], fs40: [0.36, 0.26, 4] };
const LAMPS = { rc100c: "#8b6cf0", rc100b: "#f2a94e" };

// p.h is how high the lens or lamp is. `ceiling` is how far above the piece's foot the ceiling is, for a hung light.
// `glow` is the colour its lit face shows.
export function gearShape(p, ceiling, glow) {
  const g = new THREE.Group(), H = p.h, head = pivot(g, 0, H, 0);
  // What it stands on, from the floor up: the base, then a slider, then a gimbal, then the camera.
  const support = p.kind === "support";
  if (p.base === "boom" && p.kind !== "light") {
    boomArm(g, H, p.reach, support ? 0.02 : 0.17, LEGS[p.baseKit]);
  } else if (p.kind === "camera" && p.mount === "ceiling") {
    // A pole down from a plate on the ceiling, with the camera on its end.
    const drop = Math.max(0.05, ceiling - H - 0.085);
    part(g, new THREE.CylinderGeometry(0.02, 0.02, drop, 6), STAND, 0, H + 0.085 + drop / 2, 0);
    part(g, new THREE.BoxGeometry(0.3, 0.03, 0.3), STAND, 0, ceiling - 0.015, 0);
  } else if (p.kind !== "light") {
    // The base turns with the slider's rail, which keeps its own direction while the camera on it turns.
    const lens = support ? H + 0.1 : H, gim = p.gimbal ? gimbalLift(p.gimbal) : 0, up = Math.max(0, lens - 0.1 - (p.slider ? 0.13 : 0) - gim), foot = pivot(g, 0, 0, 0), ride = pivot(g, 0, 0, 0);
    const look = LEGS[p.baseKit] || {};
    if (p.base === "stand") standing(foot, up, look);
    else if (p.base !== "none") {
      const legs = Math.max(0.06, up - (look.head === "ball" ? 0.34 : 0.2));
      tripod(foot, legs, Math.min(0.34, 0.1 + legs * 0.22), look);
      const col = look.head === "ball" ? (look.flat ? 0.03 : 0.016) : 0.03, realHead = headOn(foot, p.baseKit, up), colTop = realHead ? up - realHead : up;
      part(foot, new THREE.CylinderGeometry(col, col, Math.max(0.02, colTop - legs), 8), look.colour || STAND, 0, (legs + colTop) / 2, 0);
      // A fluid head has a block and a handle to pan with. A travel tripod has a ball.
      if (realHead) { /* its own model */ } else if (look.head === "fluid" && up > 0.3) { part(foot, new THREE.BoxGeometry(0.1, 0.07, 0.1), BLACK, 0, up - 0.045, 0); part(foot, new THREE.CylinderGeometry(0.01, 0.012, 0.3, 6), BLACK, 0.06, up - 0.1, -0.13, null, [0.95, -0.4, 0]); }
      else if (look.head === "ball" && up > 0.3) part(foot, ball(0.034), BLACK, 0, up - 0.03, 0);
      if (support && !p.slider && !p.gimbal) part(foot, new THREE.CylinderGeometry(0.05, 0.05, 0.025, 12), BODY, 0, up, 0);
    }
    if (p.slider) {
      // A motorised slider: a rail, and a carriage that carries the camera along it.
      const rail = up + 0.03, long = p.rail || 0.46, realRail = KIT.get(p.slider)?.carriage ? kitPart(foot, p.slider, 0, up, 0, [long / (KIT.get(p.slider).size?.[0] || 0.46), 1.5, 1.5]) : null;
      if (realRail) {
        const carriage = pivot(foot, 0, up + (realRail.joints?.top?.[1] || 0.048) * 1.5, 0);
        kitPart(carriage, p.slider, 0, 0, 0, [1.5, 1.5, 1.5], "carriage");
        foot.userData.carriage = carriage;
      } else {
      part(foot, new THREE.BoxGeometry(long, 0.035, 0.1), BLACK, 0, rail, 0);
      for (const z of [-0.035, 0.035]) part(foot, new THREE.BoxGeometry(long, 0.012, 0.014), STAND, 0, rail + 0.022, z);
      for (const s of [-1, 1]) part(foot, new THREE.BoxGeometry(0.035, 0.065, 0.125), BODY, s * (long / 2 + 0.0175), rail, 0);
      const carriage = pivot(foot, 0, rail, 0);
      part(carriage, new THREE.BoxGeometry(0.15, 0.04, 0.135), BODY, 0, 0.045, 0);
      part(carriage, new THREE.CylinderGeometry(0.04, 0.045, 0.05, 12), STAND, 0, 0.09, 0);
      if (p.slider === "shark") { part(foot, new THREE.BoxGeometry(0.07, 0.06, 0.07), "#3d8bd6", long / 2 - 0.02, rail - 0.045, 0.02); for (const s of [-1, 1]) part(foot, new THREE.CylinderGeometry(0.012, 0.016, 0.035, 8), STAND, s * (long / 2 - 0.03), rail - 0.035, -0.02); }
      foot.userData.carriage = carriage;
      }
      g.userData.base = foot;
    }
    if (p.gimbal) {
      // A gimbal: a grip, and an arm that comes round the side of the camera to hold it level.
      const grip = lens - 0.43, realGim = gim !== 0.33 ? kitPart(ride, p.gimbal, 0, lens - 0.1 - gim, -(KIT.get(p.gimbal).joints.plate[2] || 0) * GIMBAL_SCALE, [GIMBAL_SCALE, GIMBAL_SCALE, GIMBAL_SCALE]) : null;
      if (!realGim) {
      part(ride, new THREE.CylinderGeometry(0.026, 0.03, 0.21, 12), BLACK, 0, grip + 0.105, 0);
      part(ride, new THREE.CylinderGeometry(0.042, 0.042, 0.05, 14), BODY, 0, lens - 0.195, 0);
      part(ride, new THREE.BoxGeometry(0.21, 0.032, 0.05), BLACK, 0.095, lens - 0.16, 0);
      part(ride, new THREE.BoxGeometry(0.032, 0.2, 0.05), BLACK, 0.19, lens - 0.075, 0);
      part(ride, new THREE.CylinderGeometry(0.042, 0.042, 0.05, 14), BODY, 0.16, lens, 0, null, [0, 0, Math.PI / 2]);
      part(support ? ride : head, new THREE.BoxGeometry(0.24, 0.018, 0.13), BLACK, 0.02, support ? lens - 0.095 : -0.095, 0);
      if (p.gimbal === "rs4") { part(ride, new THREE.BoxGeometry(0.03, 0.05, 0.006), "#8fd3ff", 0, grip + 0.15, 0.027); }
      }
      if (!realGim && p.gimbal === "rs4") { part(ride, new THREE.CylinderGeometry(0.012, 0.012, 0.012, 8), new THREE.MeshBasicMaterial({ color: "#ff4d4d" }), 0, grip + 0.09, 0.028, null, along); }
      g.userData.ride = ride;
    } else if (!support) part(ride, new THREE.CylinderGeometry(0.035, 0.035, 0.02, 10), STAND, 0, lens - 0.095, 0);
    if (p.slider) g.userData.ride = ride;
  }
  if (support) return g;
  if (p.kind === "camera") {
    camera(head, p);
  } else {
    const type = LIGHTS[p.type] ? p.type : "softbox", look = LEGS[p.baseKit] || {};
    if (p.stand === "boom") {
      boomArm(g, H, p.reach, 0.14, look);
    } else if (p.base === "none") {
      // A tube light is small enough to stand on a shelf by itself, on a little foot.
      part(g, new THREE.CylinderGeometry(0.06, 0.07, 0.02, 12), STAND, 0, 0.01, 0);
    } else if (p.hang) {
      const drop = Math.max(0.05, ceiling - H - 0.12);
      part(g, new THREE.CylinderGeometry(0.02, 0.02, drop, 6), STAND, 0, H + 0.12 + drop / 2, 0);
      part(g, new THREE.BoxGeometry(0.3, 0.03, 0.3), STAND, 0, ceiling - 0.015, 0);
    } else {
      if (p.base === "tripod") { const legs = Math.max(0.12, H - 0.3); tripod(g, legs, Math.min(0.34, 0.1 + legs * 0.22), look); part(g, new THREE.CylinderGeometry(0.03, 0.03, Math.max(0.02, H - 0.1 - legs), 8), look.colour || STAND, 0, (legs + H - 0.1) / 2, 0); }
      else standing(g, H - 0.1, look);
    }
    const lit = new THREE.MeshBasicMaterial({ color: glow });
    if (type === "tube") {
      const long = p.hire === "mtpro" ? 0.34 : 0.3, fat = p.hire === "mtpro" ? 0.026 : 0.02;
      part(head, new THREE.CylinderGeometry(fat, fat, long, 10), lit, 0, 0, 0);
      for (const y of [-1, 1]) part(head, new THREE.CylinderGeometry(fat + 0.002, fat + 0.002, p.hire === "mtpro" ? 0.05 : 0.02, 10), p.hire === "mtpro" ? BLACK : BODY, 0, y * (long / 2 + 0.01), 0);
    } else if (type === "panel") {
      part(head, new THREE.BoxGeometry(0.52, 0.38, 0.08), BODY, 0, 0, 0);
      part(head, new THREE.BoxGeometry(0.46, 0.32, 0.03), lit, 0, 0, 0.045);
    } else {
      // The COB itself: a short fat tube with a yoke under it.
      const real = kitPart(head, p.hire, 0, 0, 0.02);
      if (!real) {
        part(head, new THREE.CylinderGeometry(0.085, 0.085, 0.24, 12), BODY, 0, 0, -0.1, null, along);
        // GORILLAGEAR's two lamps are told apart by the band round the back: purple for the colour one, amber for the white one.
        if (LAMPS[p.hire]) { part(head, new THREE.CylinderGeometry(0.089, 0.089, 0.035, 12), LAMPS[p.hire], 0, 0, -0.19, null, along); for (const a of [-0.5, 0, 0.5]) part(head, new THREE.BoxGeometry(0.012, 0.004, 0.12), BLACK, Math.sin(a) * 0.086, Math.cos(a) * 0.086, -0.09, null, [0, 0, -a]); }
      }
      part(head, new THREE.BoxGeometry(0.06, 0.12, 0.08), STAND, 0, -0.1, -0.1);
      if (type === "cob" && real?.reflector) {
        // Its own reflector, which a softbox takes the place of.
        const cone = real.reflector.clone(true); cone.scale.setScalar(KIT_SCALE); cone.position.set(0, 0, 0.02); cone.traverse((o) => { o.userData.plain = true; }); head.add(cone);
        part(head, new THREE.CylinderGeometry(0.06, 0.06, 0.01, 12), lit, 0, 0, 0.035, null, along);
      } else if (type === "cob") {
        part(head, new THREE.CylinderGeometry(0.15, 0.085, 0.14, 16, 1, true), flat("#d9d6e6", { side: THREE.DoubleSide }), 0, 0, 0.09, null, along);
        part(head, new THREE.CylinderGeometry(0.075, 0.075, 0.01, 12), lit, 0, 0, 0.03, null, along);
      } else if (type === "lantern") {
        part(head, ball(0.3), lit, 0, 0, 0.3, [1, 0.8, 1]);
      } else {
        const [wide, deep, sides] = BOXES[p.soft] || BOXES[""], twist = [Math.PI / 2, Math.PI / sides, 0];
        part(head, new THREE.CylinderGeometry(wide, 0.09, deep, sides, 1, true), flat(BLACK, { side: THREE.DoubleSide }), 0, 0, 0.02 + deep / 2, null, twist);
        part(head, new THREE.CylinderGeometry(wide, wide, 0.012, sides), lit, 0, 0, 0.025 + deep, null, twist);
        // The square one has a grid across its face.
        if (sides === 4) for (const k of [-0.5, 0, 0.5]) { const run = wide * 1.36; part(head, new THREE.BoxGeometry(run, 0.012, 0.03), BLACK, 0, k * run / 1.5, 0.04 + deep); part(head, new THREE.BoxGeometry(0.012, run, 0.03), BLACK, k * run / 1.5, 0, 0.04 + deep); }
      }
    }
  }
  g.userData.head = head;
  return g;
}
