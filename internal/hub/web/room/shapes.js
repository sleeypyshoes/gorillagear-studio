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
function tripod(g, top, spread) {
  const up = new THREE.Vector3(0, 1, 0), head = new THREE.Vector3(0, top, 0);
  for (let i = 0; i < 3; i++) {
    const a = i * Math.PI * 2 / 3 + Math.PI / 6, foot = new THREE.Vector3(Math.sin(a) * spread, 0, Math.cos(a) * spread);
    const leg = part(g, new THREE.CylinderGeometry(0.02, 0.02, head.distanceTo(foot), 6), STAND, 0, 0, 0);
    leg.position.copy(head).add(foot).multiplyScalar(0.5);
    leg.quaternion.setFromUnitVectors(up, head.clone().sub(foot).normalize());
  }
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
function boomArm(g, H, reach, above) {
  const b = pivot(g, 0, 0, 0), r = reach || 1.2, up = new THREE.Vector3(0, 1, 0);
  const top = Math.max(0.5, H + above - Math.min(0.6, r * 0.3)), legs = Math.min(0.8, top * 0.45), foot = pivot(b, -r, 0, 0);
  tripod(foot, legs, 0.42);
  part(foot, new THREE.CylinderGeometry(0.022, 0.022, Math.max(0.02, top - legs), 8), STAND, 0, (legs + top) / 2, 0);
  const tip = new THREE.Vector3(0, H + above, 0), turn = new THREE.Vector3(-r, top, 0), way = tip.clone().sub(turn).normalize();
  const tail = turn.clone().addScaledVector(way, -Math.min(0.6, 0.25 + r * 0.25));
  const arm = part(b, new THREE.CylinderGeometry(0.016, 0.016, tip.distanceTo(tail), 8), STAND, 0, 0, 0);
  arm.position.copy(tip).add(tail).multiplyScalar(0.5); arm.quaternion.setFromUnitVectors(up, way);
  part(b, new THREE.BoxGeometry(0.07, 0.07, 0.07), BODY, turn.x, turn.y, turn.z);
  const weight = part(b, new THREE.CylinderGeometry(0.055, 0.055, 0.13, 10), BLACK, 0, 0, 0);
  weight.position.copy(tail).addScaledVector(way, 0.05); weight.quaternion.setFromUnitVectors(up, way);
  part(b, new THREE.CylinderGeometry(0.012, 0.012, above, 6), STAND, 0, H + above / 2, 0);
  g.userData.boom = b;
}

// p.h is how high the lens or lamp is. `ceiling` is how far above the piece's foot the ceiling is, for a hung light.
// `glow` is the colour its lit face shows.
export function gearShape(p, ceiling, glow) {
  const g = new THREE.Group(), H = p.h, head = pivot(g, 0, H, 0);
  if (p.kind === "camera" && p.mount === "slider") {
    // A motorised slider: a rail on a tripod, and a carriage that carries the camera along it.
    // The rail keeps its own direction while the camera turns, so it is a part of its own.
    const base = pivot(g, 0, 0, 0), rail = Math.max(0.1, H - 0.2), top = Math.max(0.06, rail - 0.03), long = p.rail || 0.46;
    tripod(base, top, Math.min(0.34, 0.1 + top * 0.22));
    part(base, new THREE.CylinderGeometry(0.035, 0.035, 0.03, 10), STAND, 0, rail - 0.03, 0);
    part(base, new THREE.BoxGeometry(long, 0.035, 0.1), BLACK, 0, rail, 0);
    for (const z of [-0.035, 0.035]) part(base, new THREE.BoxGeometry(long, 0.012, 0.014), STAND, 0, rail + 0.022, z);
    for (const s of [-1, 1]) part(base, new THREE.BoxGeometry(0.035, 0.065, 0.125), BODY, s * (long / 2 + 0.0175), rail, 0);
    const carriage = pivot(base, 0, rail, 0);
    part(carriage, new THREE.BoxGeometry(0.15, 0.04, 0.135), BODY, 0, 0.045, 0);
    part(carriage, new THREE.CylinderGeometry(0.04, 0.045, 0.05, 12), STAND, 0, 0.09, 0);
    base.userData.carriage = carriage;
    g.userData.base = base;
  } else if (p.kind === "camera" && p.mount === "gimbal") {
    // A gimbal on a tripod: a grip, and an arm that comes round the side of the camera to hold it level.
    const grip = Math.max(0.1, H - 0.43);
    tripod(g, grip, Math.min(0.3, 0.1 + grip * 0.2));
    part(g, new THREE.CylinderGeometry(0.026, 0.03, 0.21, 12), BLACK, 0, grip + 0.105, 0);
    part(g, new THREE.CylinderGeometry(0.042, 0.042, 0.05, 14), BODY, 0, H - 0.195, 0);
    part(g, new THREE.BoxGeometry(0.21, 0.032, 0.05), BLACK, 0.095, H - 0.16, 0);
    part(g, new THREE.BoxGeometry(0.032, 0.2, 0.05), BLACK, 0.19, H - 0.075, 0);
    part(g, new THREE.CylinderGeometry(0.042, 0.042, 0.05, 14), BODY, 0.16, H, 0, null, [0, 0, Math.PI / 2]);
    part(head, new THREE.BoxGeometry(0.24, 0.018, 0.13), BLACK, 0.02, -0.095, 0);
  } else if (p.kind === "camera" && p.mount === "boom") {
    boomArm(g, H, p.reach, 0.17);
  } else if (p.kind === "camera" && p.mount === "ceiling") {
    // A pole down from a plate on the ceiling, with the camera on its end.
    const drop = Math.max(0.05, ceiling - H - 0.085);
    part(g, new THREE.CylinderGeometry(0.02, 0.02, drop, 6), STAND, 0, H + 0.085 + drop / 2, 0);
    part(g, new THREE.BoxGeometry(0.3, 0.03, 0.3), STAND, 0, ceiling - 0.015, 0);
  } else if (p.kind === "camera") {
    const top = Math.max(0.12, H - 0.3);
    tripod(g, top, Math.min(0.34, 0.1 + top * 0.22));
    part(g, new THREE.CylinderGeometry(0.03, 0.03, Math.max(0.02, H - 0.1 - top), 8), STAND, 0, (top + H - 0.1) / 2, 0);
  }
  if (p.kind === "camera") {
    part(head, new THREE.BoxGeometry(0.22, 0.17, 0.26), BODY, 0, 0, 0);
    part(head, new THREE.CylinderGeometry(0.065, 0.075, 0.18, 12), BLACK, 0, 0, 0.21, null, along);
    part(head, new THREE.CylinderGeometry(0.052, 0.052, 0.02, 12), "#8fd3ff", 0, 0, 0.305, null, along);
    part(head, new THREE.BoxGeometry(0.08, 0.05, 0.1), BODY, 0, 0.1, -0.04);
    if (p.prompter) {
      // A teleprompter: a hood in front of the lens, with the glass the words are read from.
      part(head, new THREE.BoxGeometry(0.44, 0.34, 0.26), BLACK, 0, 0.02, 0.45);
      part(head, new THREE.BoxGeometry(0.38, 0.25, 0.012), "#4a3d8a", 0, 0.02, 0.586);
    }
  } else {
    const type = LIGHTS[p.type] ? p.type : "softbox";
    if (p.stand === "boom") {
      boomArm(g, H, p.reach, 0.14);
    } else if (type === "tube" && !p.hang && H <= 0.5) {
      // A tube light is small enough to stand on a shelf by itself, on a little foot.
      part(g, new THREE.CylinderGeometry(0.06, 0.07, 0.02, 12), STAND, 0, 0.01, 0);
    } else if (p.hang) {
      const drop = Math.max(0.05, ceiling - H - 0.12);
      part(g, new THREE.CylinderGeometry(0.02, 0.02, drop, 6), STAND, 0, H + 0.12 + drop / 2, 0);
      part(g, new THREE.BoxGeometry(0.3, 0.03, 0.3), STAND, 0, ceiling - 0.015, 0);
    } else {
      const top = Math.min(0.8, H * 0.45);
      tripod(g, top, Math.min(0.36, 0.12 + top * 0.3));
      part(g, new THREE.CylinderGeometry(0.022, 0.022, Math.max(0.02, H - 0.1 - top), 8), STAND, 0, (top + H - 0.1) / 2, 0);
    }
    const lit = new THREE.MeshBasicMaterial({ color: glow });
    if (type === "tube") {
      part(head, new THREE.CylinderGeometry(0.02, 0.02, 0.3, 10), lit, 0, 0, 0);
      for (const y of [-0.16, 0.16]) part(head, new THREE.CylinderGeometry(0.022, 0.022, 0.02, 10), BODY, 0, y, 0);
    } else if (type === "panel") {
      part(head, new THREE.BoxGeometry(0.52, 0.38, 0.08), BODY, 0, 0, 0);
      part(head, new THREE.BoxGeometry(0.46, 0.32, 0.03), lit, 0, 0, 0.045);
    } else {
      // The COB itself: a short fat tube with a yoke under it.
      part(head, new THREE.CylinderGeometry(0.085, 0.085, 0.24, 12), BODY, 0, 0, -0.1, null, along);
      part(head, new THREE.BoxGeometry(0.06, 0.12, 0.08), STAND, 0, -0.1, -0.1);
      if (type === "cob") {
        part(head, new THREE.CylinderGeometry(0.15, 0.085, 0.14, 16, 1, true), flat("#d9d6e6", { side: THREE.DoubleSide }), 0, 0, 0.09, null, along);
        part(head, new THREE.CylinderGeometry(0.075, 0.075, 0.01, 12), lit, 0, 0, 0.03, null, along);
      } else if (type === "lantern") {
        part(head, ball(0.3), lit, 0, 0, 0.3, [1, 0.8, 1]);
      } else {
        part(head, new THREE.CylinderGeometry(0.45, 0.09, 0.36, 8, 1, true), flat(BLACK, { side: THREE.DoubleSide }), 0, 0, 0.2, null, [Math.PI / 2, Math.PI / 8, 0]);
        part(head, new THREE.CylinderGeometry(0.45, 0.45, 0.012, 8), lit, 0, 0, 0.385, null, [Math.PI / 2, Math.PI / 8, 0]);
      }
    }
  }
  g.userData.head = head;
  return g;
}
