// Designs for the people, drawn in code: jointed like the ones in shapes.js, with a dark line round them.
// Each is 1.7 m tall, faces +z and stands on y = 0.

import * as THREE from "./vendor/three.module.min.js";
import { flat, INK } from "./shapes.js";

// The dark line: each part again, a touch fatter, drawn inside out.
const hull = new THREE.MeshBasicMaterial({ color: INK.color, side: THREE.BackSide });
hull.onBeforeCompile = (s) => { s.vertexShader = s.vertexShader.replace("#include <begin_vertex>", "#include <begin_vertex>\n\ttransformed += normalize( normal ) * 0.011;"); };

function part(g, geometry, colour, x = 0, y = 0, z = 0, turn = null, line = true) {
  const m = new THREE.Mesh(geometry, typeof colour === "string" ? flat(colour) : colour);
  m.position.set(x, y, z);
  if (turn) m.rotation.set(...turn);
  m.userData.plain = true;
  if (line) { const l = new THREE.Mesh(geometry, hull); l.userData.plain = l.userData.line = true; l.raycast = () => {}; m.add(l); }
  g.add(m);
  return m;
}
// A ball squashed or stretched, with the shading of its real shape.
function egg(r, sx = 1, sy = 1, sz = 1) {
  const g = new THREE.SphereGeometry(r, 32, 20), p = g.attributes.position, n = g.attributes.normal, v = new THREE.Vector3();
  for (let i = 0; i < p.count; i++) {
    v.fromBufferAttribute(p, i);
    p.setXYZ(i, v.x * sx, v.y * sy, v.z * sz);
    v.set(v.x / sx, v.y / sy, v.z / sz).normalize();
    n.setXYZ(i, v.x, v.y, v.z);
  }
  return g;
}
// A limb that hangs down from its joint: `a` thick at the top, `b` at the bottom.
const taper = (a, b, len) => new THREE.CylinderGeometry(a, b, len, 16).translate(0, -len / 2, 0);
// A rounded limb that hangs down from its joint, `len` long between the middles of its round ends.
const tube = (r, len) => new THREE.CapsuleGeometry(r, len, 8, 24).translate(0, -len / 2, 0);
const pivot = (parent, x, y, z) => { const g = new THREE.Group(); g.position.set(x, y, z); parent.add(g); return g; };
// A body turned on a lathe from an outline, then flattened front to back.
function turned(points, flatness) {
  const g = new THREE.LatheGeometry([...points].sort((a, b) => a[1] - b[1] || b[0] - a[0]).map(([x, y]) => new THREE.Vector2(x, y)), 48), p = g.attributes.position, n = g.attributes.normal, v = new THREE.Vector3();
  for (let i = 0; i < p.count; i++) {
    p.setZ(i, p.getZ(i) * flatness);
    v.fromBufferAttribute(n, i); v.z /= flatness; v.normalize();
    n.setXYZ(i, v.x, v.y, v.z);
  }
  return g;
}

// The joints every design shares. `d` says where they are.
function jointed(d, look) {
  // The head turns on the neck, so somebody can look at whoever is talking.
  const root = new THREE.Group(), body = pivot(root, 0, 0, 0), head = pivot(body, 0, d.neck, 0), legs = [], arms = [];
  look.trunk(body, head, d.neck);
  for (const s of [-1, 1]) {
    const thigh = pivot(body, s * d.hipX, d.hip, 0), knee = pivot(thigh, 0, -d.thigh, 0);
    look.thigh(thigh, s); look.shin(knee, s);
    legs.push({ thigh, knee, side: s });
    const shoulder = pivot(body, s * d.shoulderX, d.shoulder, 0), elbow = pivot(shoulder, 0, -d.upper, 0);
    look.upper(shoulder, s); look.fore(elbow, s);
    arms.push({ shoulder, elbow, side: s });
  }
  root.userData.rig = { body, head, legs, arms, hip: d.hip, pad: d.pad ?? 0.07, loose: d.loose ?? 1 };
  return root;
}

// Light fades smoothly into shade on these, with no hard steps, so you can read how a light falls on a person.
const two = new THREE.DataTexture(new Uint8Array([70, 255]), 2, 1, THREE.RedFormat);
two.minFilter = two.magFilter = THREE.LinearFilter;
two.needsUpdate = true;
const smooth = (colour) => new THREE.MeshToonMaterial({ color: colour, gradientMap: two });

const WOOD = "#dcc49b", KNOT = "#b08a5e", PALE = "#f1eef8", DARK = "#2a2733", BONE = "#eceaf3", SHADE = "#c9c6d6";

export const FIGURES = {
  // An artist's wooden mannequin, made with more care: an egg head, a chest, a waist ball, darker joints.
  wooden() {
    const d = { hip: 0.86, hipX: 0.085, thigh: 0.4, shin: 0.4, shoulder: 1.36, shoulderX: 0.215, upper: 0.29, fore: 0.26, neck: 1.47 };
    return jointed(d, {
      trunk(g, h, n) {
        part(h, egg(0.105, 0.9, 1.22, 1), WOOD, 0, 1.578 - n, 0.005);
        part(g, taper(0.034, 0.04, 0.09), WOOD, 0, 1.47, 0);
        part(g, egg(0.045), KNOT, 0, 1.415, 0);
        part(g, egg(0.17, 1.08, 0.92, 0.66), WOOD, 0, 1.27, 0);
        part(g, egg(0.085, 1, 0.95, 0.9), KNOT, 0, 1.085, 0);
        part(g, egg(0.15, 1.02, 0.66, 0.74), WOOD, 0, 0.93, 0);
      },
      thigh(g) { part(g, egg(0.064), KNOT); part(g, taper(0.062, 0.047, 0.4), WOOD); },
      shin(g) {
        part(g, egg(0.05), KNOT);
        part(g, taper(0.046, 0.034, 0.36), WOOD);
        part(g, egg(0.036), KNOT, 0, -0.355, 0);
        part(g, egg(0.058, 0.82, 0.62, 1.9), WOOD, 0, -0.364, 0.055);
      },
      upper(g) { part(g, egg(0.056), KNOT); part(g, taper(0.042, 0.034, 0.29), WOOD); },
      fore(g) {
        part(g, egg(0.038), KNOT);
        part(g, taper(0.034, 0.027, 0.24), WOOD);
        part(g, egg(0.029), KNOT, 0, -0.245, 0);
        part(g, egg(0.05, 0.5, 1.25, 0.95), WOOD, 0, -0.31, 0);
      },
    });
  },
  // A shop-window mannequin: one smooth body, slim, no face. It wears the person's colour as a top.
  shop(c) {
    const d = { hip: 0.9, hipX: 0.08, thigh: 0.42, shin: 0.42, shoulder: 1.39, shoulderX: 0.2, upper: 0.3, fore: 0.27, neck: 1.5 };
    return jointed(d, {
      trunk(g, h, n) {
        part(h, egg(0.098, 0.88, 1.24, 1), BONE, 0, 1.578 - n, 0.008);
        part(g, taper(0.036, 0.046, 0.12), BONE, 0, 1.5, 0);
        part(g, turned([[0, 1.445], [0.07, 1.44], [0.15, 1.415], [0.2, 1.37], [0.195, 1.3], [0.165, 1.18], [0.14, 1.08], [0.152, 0.98], [0.17, 0.9], [0.165, 0.86], [0, 0.855]], 0.6), c, 0, 0, 0);
        part(g, egg(0.13, 1.1, 0.6, 0.72), BONE, 0, 0.85, 0);
      },
      thigh(g) { part(g, egg(0.07), BONE); part(g, taper(0.07, 0.05, 0.42), BONE); },
      shin(g) {
        part(g, egg(0.05), BONE);
        part(g, taper(0.05, 0.033, 0.38), BONE);
        part(g, egg(0.055, 0.8, 0.6, 1.95), BONE, 0, -0.385, 0.05);
      },
      upper(g) { part(g, egg(0.052), c); part(g, taper(0.05, 0.038, 0.16), c); part(g, taper(0.038, 0.034, 0.14), BONE, 0, -0.16, 0); },
      fore(g) {
        part(g, egg(0.034), BONE);
        part(g, taper(0.034, 0.024, 0.25), BONE);
        part(g, egg(0.045, 0.45, 1.3, 0.9), BONE, 0, -0.31, 0);
      },
    });
  },
  // A soft little character: a round head with eyes, a bean body in the person's colour, and hands and feet that float.
  soft(c) {
    const d = { hip: 0.6, hipX: 0.11, thigh: 0.27, shin: 0.27, shoulder: 1.02, shoulderX: 0.27, upper: 0.16, fore: 0.14, pad: 0.1, loose: 0.6, neck: 1.25 };
    return jointed(d, {
      trunk(g, h, n) {
        part(h, egg(0.235, 1, 0.96, 0.98), PALE, 0, 1.47 - n, 0);
        for (const s of [-1, 1]) part(h, egg(0.027, 0.8, 1.35, 0.5), DARK, s * 0.08, 1.47 - n, 0.218, null, false);
        part(g, new THREE.CapsuleGeometry(0.19, 0.3, 8, 20), c, 0, 0.92, 0);
      },
      thigh() {},
      shin(g) { part(g, egg(0.1, 0.9, 0.62, 1.5), DARK, 0, -0.27, 0.04); },
      upper() {},
      fore(g) { part(g, egg(0.078, 0.85, 1, 0.9), PALE, 0, -0.14, 0); },
    });
  },
  // The person from a door sign, in 3D: a head that floats, a slim body and four plain limbs, all one colour.
  sign(c) {
    const d = { hip: 0.86, hipX: 0.072, thigh: 0.41, shin: 0.4, shoulder: 1.365, shoulderX: 0.183, upper: 0.29, fore: 0.26, loose: 0.8, neck: 1.45 }, m = smooth(c);
    return jointed(d, {
      trunk(g, h, n) {
        part(h, egg(0.112, 0.96, 1.06, 1), m, 0, 1.582 - n, 0);
        part(g, turned([[0, 1.44], [0.06, 1.436], [0.115, 1.42], [0.15, 1.385], [0.158, 1.33], [0.148, 1.22], [0.126, 1.08], [0.118, 0.98], [0.126, 0.9], [0.13, 0.85], [0.105, 0.8], [0, 0.79]], 0.6), m, 0, 0, 0);
      },
      thigh(g) { part(g, tube(0.057, 0.41), m); },
      shin(g) { part(g, tube(0.049, 0.351), m); },
      upper(g) { part(g, tube(0.041, 0.29), m); },
      fore(g) { part(g, tube(0.036, 0.25), m); },
    });
  },
};

// How high the top of the head is, for a figure this tall that stands, or sits on a seat this high.
const SITS = { wooden: 0.86, shop: 0.9, soft: 0.6, sign: 0.86 };
export const topOf = (id, h, seat) => (seat == null ? h : seat + ((id === "soft" ? 0.1 : 0.07) + 1.7 - (SITS[id] || 0.86)) * h / 1.7);

// Stand, or sit with the hips on a seat this high (in the figure's own 1.7 m).
export function pose(rig, seat) {
  const sit = seat != null;
  rig.head.rotation.set(0, 0, 0);
  rig.body.rotation.set(0, 0, 0);
  rig.body.position.set(0, sit ? seat + rig.pad - rig.hip : 0, 0);
  for (const l of rig.legs) { l.thigh.rotation.set(sit ? -Math.PI / 2 : 0, 0, sit ? 0 : l.side * 0.03); l.knee.rotation.set(sit ? Math.PI / 2 : 0, 0, 0); }
  for (const a of rig.arms) { a.shoulder.rotation.set(sit ? -0.5 : 0.04, 0, a.side * (sit ? 0.1 : 0.12)); a.elbow.rotation.set(sit ? -0.8 : -0.14, 0, 0); }
}

// Picked up: it hangs, arms a little out, legs loose. `k` is 0 on the floor and 1 fully lifted;
// `fore` and `side` are how far it swings, in radians. All of it is gentle.
export function hang(rig, t, k, fore = 0, side = 0) {
  const j = rig.loose;
  rig.head.rotation.set(0.06 * k, 0, 0);
  rig.body.rotation.set(0, 0, 0);
  rig.body.position.set(0, 0, 0);
  rig.legs.forEach((l, i) => {
    l.thigh.rotation.set((0.1 + fore * 0.8 + Math.sin(t * 0.0022 + i * 2.4) * 0.03) * k * j, 0, (l.side * 0.04 + side * 0.4) * k);
    l.knee.rotation.set((0.22 + Math.abs(fore) * 0.4 + Math.sin(t * 0.0026 + i * 1.3) * 0.035) * k * j, 0, 0);
  });
  rig.arms.forEach((a, i) => {
    a.shoulder.rotation.set((fore * 0.6 + Math.sin(t * 0.002 + i) * 0.025) * k, 0, (a.side * 0.3 + side * 0.5) * k);
    a.elbow.rotation.set(-0.22 * k, 0, 0);
  });
}

// A little life, on top of standing or sitting: somebody talking moves their hands and head, somebody listening
// nods now and then. `talk` runs from 0 (listening) to 1 (talking); `yaw` and `pitch` turn the head to who they
// are looking at; `seed` keeps two people from moving in step. Call it after pose(), every frame.
export function act(rig, t, talk = 0, yaw = 0, pitch = 0, seed = 0) {
  const s = t / 1000 + seed * 7.3, h = rig.head, hear = 1 - talk;
  // A nod every so often when listening; small bobs of the head when talking.
  const nod = Math.max(0, Math.sin(s * 0.45)) ** 8 * Math.sin(s * 7) * 0.09;
  h.rotation.set(
    -pitch + talk * (Math.sin(s * 2.3) * 0.04 + Math.sin(s * 0.9) * 0.03) + hear * (nod + 0.02),
    yaw + talk * Math.sin(s * 0.7) * 0.06 + hear * Math.sin(s * 0.33) * 0.03,
    Math.sin(s * 1.1) * 0.025,
  );
  // Everyone shifts their weight a touch, and turns a little towards who they look at.
  rig.body.rotation.y += yaw * 0.15;
  rig.body.rotation.z += Math.sin(s * 0.6) * 0.008;
  rig.body.rotation.x += talk * Math.sin(s * 0.8) * 0.012;
  // Each hand comes up to make a point for a few seconds, then rests again.
  rig.arms.forEach((a, i) => {
    const g = talk * Math.max(0, Math.sin(s * 0.5 + i * 2.1)) ** 0.6;
    a.shoulder.rotation.x -= g * (0.3 + Math.sin(s * 1.9 + i * 1.7) * 0.1);
    a.shoulder.rotation.z += a.side * g * (0.08 + Math.sin(s * 1.4 + i) * 0.05);
    a.elbow.rotation.x -= g * (0.9 + Math.sin(s * 2.6 + i * 2.2) * 0.25);
  });
}
