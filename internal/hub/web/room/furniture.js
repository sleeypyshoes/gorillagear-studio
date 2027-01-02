// Rounded furniture, drawn in code to each piece's own size, so a corner stays round however a piece is stretched.
// Each one fills the same box, faces the same way (+z) and has its seat, top and shelves at the same heights as the
// model it stands in for, so rooms that were saved with the old models open the same.

import * as THREE from "./vendor/three.module.min.js";
import { RoundedBoxGeometry } from "./vendor/RoundedBoxGeometry.js";
import { flat } from "./shapes.js";

const OAK = "#d9a66c", BIRCH = "#ecc796", CREAM = "#f4ead9", STEEL = "#55536a", INKY = "#2b2937", BLUE = "#6f9bc4", BLUE2 = "#86b1d8", MINT = "#5fb98a", LEAF = "#4aa377", POT = "#e2825c", CORAL = "#ee8267", SUN = "#f4c553";

// One material for each colour: own() in sandbox.js gives every piece copies.
const paint = new Map();
const mat = (c) => { if (!paint.has(c)) paint.set(c, flat(c)); return paint.get(c); };

// The shell is pushed out along each part's own surface by one block of the pixelled picture, so the line is a block
// wide however far the view is zoomed. The room sets edge.value before it draws.
export const edge = { value: 0.02 };
const EDGE = new THREE.MeshBasicMaterial({ color: "#2a2233", side: THREE.BackSide });
EDGE.onBeforeCompile = (sh) => { sh.uniforms.edgeOut = edge; sh.vertexShader = "uniform float edgeOut;\n" + sh.vertexShader.replace("#include <begin_vertex>", "#include <begin_vertex>\n\ttransformed += normalize( normal ) * edgeOut;"); };
const THIN = 0.07;
function lined(geometry) {
  geometry.computeBoundingBox();
  const b = geometry.boundingBox.getSize(new THREE.Vector3()), across = [b.x, b.y, b.z].sort((p, q) => p - q);
  return across[1] >= THIN;
}

function kitOf(g) {
  const put = (geometry, colour, x, y, z, turn) => {
    const m = new THREE.Mesh(geometry, mat(colour));
    m.position.set(x, y, z);
    if (turn) m.rotation.set(...turn);
    // The dark line is for hard edges. These have none, so each part wears a dark shell a little bigger than itself,
    // seen only from behind: one clean line round the part, whatever is behind it. Thin legs and rods go without.
    m.userData.plain = true;
    if (lined(geometry)) { const l = new THREE.Mesh(geometry, EDGE); l.userData.plain = l.userData.glow = l.userData.edge = true; l.raycast = () => {}; m.add(l); }
    g.add(m);
    return m;
  };
  return {
    put, add: (o) => g.add(o),
    // x and z are the middle, y is the underside.
    box: (w, h, d, colour, x, y, z, r = 0.02, turn) => put(new RoundedBoxGeometry(w, h, d, r > 0.03 ? 3 : 2, Math.min(r, w / 2.02, h / 2.02, d / 2.02)), colour, x, y + h / 2, z, turn),
    rod: (r, h, colour, x, y, z, foot = r, turn) => put(new THREE.CylinderGeometry(r, foot, h, 14), colour, x, y + h / 2, z, turn),
    // Turned on a lathe from [radius, height] points, with a soft edge wherever a point repeats nearly.
    turned: (points, colour, x, z) => put(new THREE.LatheGeometry(points.map((p) => new THREE.Vector2(...p)), 28), colour, x, 0, z),
    ball: (r, colour, x, y, z, sx = 1, sy = 1, sz = 1) => { const m = put(new THREE.SphereGeometry(r, 18, 12), colour, x, y, z); m.scale.set(sx, sy, sz); return m; },
  };
}
const corners = (w, d, inset, each) => { for (const x of [-1, 1]) for (const z of [-1, 1]) each(x * (w / 2 - inset), z * (d / 2 - inset)); };

// A tube from one point to another, in the piece's x and y (and z, which may differ at each end).
function bar(k, r, colour, x1, y1, x2, y2, z1 = 0, z2 = z1) {
  const v = new THREE.Vector3(x2 - x1, y2 - y1, z2 - z1), m = k.put(new THREE.CylinderGeometry(r, r, v.length(), 8), colour, (x1 + x2) / 2, (y1 + y2) / 2, (z1 + z2) / 2);
  m.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), v.normalize());
  return m;
}
// A wheel that rolls along x: a tyre with spokes for a thin one, a solid drum with a hub for a fat one (wide > 0).
function wheel(k, x, y, z, R, tyre, rubber, hub, wide = 0) {
  if (tyre > 0) {
    k.put(new THREE.TorusGeometry(R - tyre, tyre, 8, 20), rubber, x, y, z);
    if (wide > tyre * 1.5) k.put(new THREE.CylinderGeometry(R - tyre * 1.6, R - tyre * 1.6, wide * 0.6, 14), hub, x, y, z, [Math.PI / 2, 0, 0]);
    else { for (let i = 0; i < 4; i++) k.put(new THREE.CylinderGeometry(0.004, 0.004, (R - tyre) * 2, 4), hub, x, y, z, [0, 0, i * Math.PI / 4]); k.put(new THREE.CylinderGeometry(0.03, 0.03, 0.05, 10), hub, x, y, z, [Math.PI / 2, 0, 0]); }
  } else {
    k.put(new THREE.CylinderGeometry(R, R, wide, 18), rubber, x, y, z, [Math.PI / 2, 0, 0]);
    k.put(new THREE.CylinderGeometry(R * 0.55, R * 0.55, wide * 1.04, 14), hub, x, y, z, [Math.PI / 2, 0, 0]);
  }
}
const MAKE = {
  "sofa"({ box, rod }, w, d, h) {
    const arm = Math.min(0.22, w * 0.12), seat = h * 0.5, back = d * 0.22, n = Math.max(1, Math.round((w - 2 * arm) / 0.75)), one = (w - 2 * arm) / n;
    corners(w, d, 0.09, (x, z) => rod(0.024, 0.1, OAK, x, 0, z, 0.017));
    box(w - 0.04, seat - 0.13, d - 0.04, BLUE, 0, 0.08, 0, 0.05);
    box(w - arm, h * 0.94 - 0.08, back * 0.8, BLUE, 0, 0.08, -d / 2 + back * 0.4, 0.07);
    for (const s of [-1, 1]) box(arm, h * 0.8 - 0.08, d, BLUE, s * (w - arm) / 2, 0.08, 0, 0.085);
    for (let i = 0; i < n; i++) {
      const x = -w / 2 + arm + one * (i + 0.5);
      box(one - 0.01, 0.16, d - back, BLUE2, x, seat - 0.16, back / 2 - 0.005, 0.055);
      box(one - 0.02, h - seat + 0.02, 0.15, BLUE2, x, seat - 0.02, -d / 2 + back * 0.72, 0.07, [-0.1, 0, 0]);
    }
  },
  "corner sofa"({ box, rod }, w, d, h) {
    const t = Math.min(0.2, w * 0.1), seat = h * 0.5, deep = Math.min(0.85, d * 0.42, w * 0.42), bk = 0.14;
    corners(w, d, 0.09, (x, z) => { if (x > 0 || z < 0) rod(0.024, 0.1, OAK, x, 0, z, 0.017); });
    box(w - 0.04, seat - 0.13, deep - 0.03, BLUE, 0, 0.08, -d / 2 + deep / 2, 0.05);
    box(deep - 0.03, seat - 0.13, d - 0.04, BLUE, w / 2 - deep / 2, 0.08, 0, 0.05);
    box(w - 0.02, h - 0.08, t, BLUE, 0, 0.08, -d / 2 + t / 2, 0.08);
    box(t, h - 0.08, d - 0.02, BLUE, w / 2 - t / 2, 0.08, 0, 0.08);
    box(t, h * 0.8 - 0.08, deep, BLUE, -w / 2 + t / 2, 0.08, -d / 2 + deep / 2, 0.085);
    box(deep, h * 0.8 - 0.08, t, BLUE, w / 2 - deep / 2, 0.08, d / 2 - t / 2, 0.085);
    const run = (from, to) => { const n = Math.max(1, Math.round((to - from) / 0.75)), one = (to - from) / n; return Array.from({ length: n }, (_, i) => [from + one * (i + 0.5), one]); };
    for (const [x, one] of run(-w / 2 + t, w / 2 - t)) {
      box(one - 0.01, 0.16, deep - t, BLUE2, x, seat - 0.16, -d / 2 + t + (deep - t) / 2, 0.055);
      box(one - 0.02, h - seat - 0.02, bk, BLUE2, x, seat - 0.02, -d / 2 + t + 0.04, 0.065, [-0.1, 0, 0]);
    }
    for (const [z, one] of run(-d / 2 + deep, d / 2 - t)) {
      box(deep - t, 0.16, one - 0.01, BLUE2, w / 2 - t - (deep - t) / 2, seat - 0.16, z, 0.055);
      box(bk, h - seat - 0.02, one - 0.02, BLUE2, w / 2 - t - 0.04, seat - 0.02, z, 0.065, [0, 0, -0.1]);
    }
  },
  "armchair"({ box, rod }, w, d, h) {
    const arm = w * 0.19, seat = h * 0.375;
    corners(w, d, 0.1, (x, z) => rod(0.024, 0.1, OAK, x, 0, z, 0.017));
    box(w - 0.06, seat - 0.12, d - 0.05, CORAL, 0, 0.08, 0, 0.05);
    box(w - 0.05, h - 0.1, d * 0.2, CORAL, 0, 0.1, -d / 2 + d * 0.1, 0.085);
    for (const s of [-1, 1]) box(arm, h * 0.62 - 0.08, d * 0.92, CORAL, s * (w - arm) / 2, 0.08, d * 0.04, 0.075);
    box(w - 2 * arm - 0.01, 0.16, d * 0.76, "#f69a80", 0, seat - 0.16, d * 0.1, 0.06);
    box(w - 2 * arm - 0.02, h * 0.45, 0.13, "#f69a80", 0, seat - 0.02, -d / 2 + d * 0.22, 0.062, [-0.12, 0, 0]);
  },
  "chair"({ box, rod }, w, d, h) {
    const seat = h * 0.52;
    corners(w, d, 0.045, (x, z) => rod(0.021, z < 0 ? h - 0.08 : seat - 0.03, OAK, x, 0, z, 0.015));
    box(w, 0.045, d, OAK, 0, seat - 0.075, 0, 0.02);
    box(w - 0.03, 0.05, d - 0.05, BLUE2, 0, seat - 0.05, 0.015, 0.024);
    box(w, h * 0.27, 0.05, OAK, 0, h * 0.73, -d / 2 + 0.035, 0.024);
  },
  "desk chair"({ box, rod, ball }, w, d, h) {
    const seat = h * 0.385, far = Math.min(w, d) / 2 - 0.035;
    for (let i = 0; i < 5; i++) { const a = i / 5 * Math.PI * 2 + 0.3, x = Math.sin(a) * far, z = Math.cos(a) * far; box(0.045, 0.035, far, STEEL, x / 2, 0.055, z / 2, 0.016, [0, a, 0]); ball(0.032, INKY, x, 0.032, z); }
    rod(0.028, seat - 0.12, STEEL, 0, 0.06, 0);
    box(w * 0.78, 0.09, d * 0.76, BLUE, 0, seat - 0.09, 0.03, 0.043);
    box(0.05, h * 0.36, 0.03, STEEL, 0, seat - 0.05, -d * 0.4, 0.014);
    box(w * 0.68, h * 0.48, 0.08, BLUE, 0, h * 0.52, -d / 2 + 0.045, 0.04);
    for (const s of [-1, 1]) { box(0.03, h * 0.2, 0.04, STEEL, s * (w / 2 - 0.035), seat - 0.04, 0, 0.014); box(0.055, 0.035, d * 0.42, INKY, s * (w / 2 - 0.0275), seat + h * 0.13, 0.02, 0.017); }
  },
  "bed"({ box, rod }, w, d, h) {
    const n = w > 1.1 ? 2 : 1, one = (w - 0.12) / n;
    corners(w, d, 0.09, (x, z) => rod(0.03, 0.12, OAK, x, 0, z, 0.022));
    box(w, h * 0.24, d - 0.04, BIRCH, 0, 0.09, 0.02, 0.035);
    box(w, h - 0.09, 0.1, BIRCH, 0, 0.09, -d / 2 + 0.05, 0.045);
    box(w - 0.06, h * 0.34, d - 0.14, CREAM, 0, h * 0.27, 0.05, 0.07);
    box(w - 0.02, h * 0.3, d * 0.6, BLUE2, 0, h * 0.37, d * 0.185, 0.06);
    box(w - 0.02, 0.05, d * 0.1, CREAM, 0, h * 0.64, -d * 0.12, 0.024);
    for (let i = 0; i < n; i++) box(one - 0.06, 0.13, d * 0.2, "#fffaf0", (i - (n - 1) / 2) * one, h * 0.59, -d * 0.33, 0.06, [0.12, 0, 0]);
  },
  "desk"({ box, rod, ball }, w, d, h) {
    const side = Math.min(0.4, w * 0.3);
    box(w, 0.045, d, OAK, 0, h - 0.045, 0, 0.02);
    box(side, h * 0.4, d - 0.08, CREAM, -w / 2 + side / 2 + 0.03, h - 0.045 - h * 0.4, 0, 0.022);
    for (const y of [0.62, 0.82]) { box(side - 0.05, h * 0.165, 0.02, "#fff7ea", -w / 2 + side / 2 + 0.03, h * (y - 0.065), d / 2 - 0.042, 0.009); ball(0.014, OAK, -w / 2 + side / 2 + 0.03, h * (y + 0.018), d / 2 - 0.025); }
    corners(w, d, 0.06, (x, z) => rod(0.024, h - 0.04, OAK, x, 0, z, 0.016));
  },
  // An L: one run along the back, and a return down one side. The corner it wraps is the back one on that side.
  "corner desk"({ box, rod }, w, d, h, p) {
    const s = p?.corner === "left" ? -1 : 1, deep = Math.min(0.7, w * 0.5, d * 0.5), side = Math.min(0.4, (w - deep) * 0.6);
    box(w, 0.045, deep, OAK, 0, h - 0.045, -d / 2 + deep / 2, 0.02);
    box(deep, 0.045, d - deep, OAK, s * (w / 2 - deep / 2), h - 0.045, deep / 2, 0.02);
    if (side > 0.2) box(side, h * 0.4, deep - 0.08, CREAM, -s * (w / 2 - side / 2 - 0.03), h - 0.045 - h * 0.4, -d / 2 + deep / 2, 0.022);
    for (const [x, z] of [[-s * (w / 2 - 0.06), -d / 2 + 0.06], [-s * (w / 2 - 0.06), -d / 2 + deep - 0.06], [s * (w / 2 - 0.06), -d / 2 + 0.06], [s * (w / 2 - 0.06), d / 2 - 0.06], [s * (w / 2 - deep + 0.06), d / 2 - 0.06]]) rod(0.024, h - 0.04, OAK, x, 0, z, 0.016);
  },
  "table"({ box, rod }, w, d, h) {
    box(w, 0.045, d, OAK, 0, h - 0.045, 0, 0.02);
    box(w - 0.2, 0.06, d - 0.2, BIRCH, 0, h - 0.1, 0, 0.02);
    corners(w, d, 0.08, (x, z) => rod(0.034, h - 0.04, BIRCH, x, 0, z, 0.02));
  },
  "coffee table"({ box, rod }, w, d, h) {
    box(w, 0.045, d, OAK, 0, h - 0.045, 0, 0.021);
    box(w - 0.12, 0.025, d - 0.12, BIRCH, 0, h * 0.3 - 0.025, 0, 0.011);
    corners(w, d, 0.06, (x, z) => rod(0.026, h - 0.03, BIRCH, x, 0, z, 0.018));
  },
  "round table"({ turned }, w, d, h) {
    const r = Math.min(w, d) / 2;
    turned([[0, h - 0.045], [r - 0.02, h - 0.045], [r - 0.005, h - 0.036], [r, h - 0.0225], [r - 0.005, h - 0.009], [r - 0.02, h], [0, h]], OAK, 0, 0);
    turned([[0, 0], [r * 0.52, 0], [r * 0.54, 0.012], [r * 0.5, 0.028], [r * 0.2, 0.05], [0.045, 0.11], [0.035, h * 0.5], [0.05, h - 0.1], [0.12, h - 0.045]], CREAM, 0, 0);
  },
  "bedside"({ box, rod, ball }, w, d, h) {
    corners(w, d, 0.05, (x, z) => rod(0.018, 0.14, OAK, x, 0, z, 0.013));
    box(w - 0.02, h - 0.14, d - 0.02, CREAM, 0, 0.12, 0, 0.03);
    box(w, 0.03, d, OAK, 0, h - 0.03, 0, 0.014);
    const y = 0.15, up = h - 0.21;
    for (const k of [0, 1]) { box(w - 0.09, up / 2 - 0.015, 0.02, "#fff7ea", 0, y + k * up / 2, d / 2 - 0.012, 0.009); ball(0.014, OAK, 0, y + (k + 0.45) * up / 2, d / 2 - 0.005, 1, 1, 0.6); }
  },
  "shelves"({ box }, w, d, h) {
    for (const s of [-1, 1]) box(0.035, h, d, BIRCH, s * (w / 2 - 0.0175), 0, 0, 0.015);
    for (const k of [0.15, 0.42, 0.69, 0.97]) box(w - 0.05, 0.03, d - 0.02, OAK, 0, h * k - 0.03, 0, 0.012);
  },
  "cabinet"({ box }, w, d, h) {
    for (const s of [-1, 1]) box(0.035, h - 0.02, d - 0.01, BIRCH, s * (w / 2 - 0.0275), 0, 0, 0.014);
    for (const k of [0.09, 0.39, 0.7]) box(w - 0.06, 0.03, d - 0.05, OAK, 0, h * k - 0.03, -0.01, 0.012);
    box(w, 0.035, d, OAK, 0, h - 0.035, 0, 0.016);
    box(w - 0.06, h - 0.06, 0.015, CREAM, 0, 0.03, -d / 2 + 0.018, 0.006);
  },
  "tv unit"({ box, rod, ball }, w, d, h) {
    const n = Math.max(2, Math.round(w / 0.55)), one = (w - 0.08) / n;
    corners(w, d, 0.1, (x, z) => rod(0.022, 0.12, OAK, x, 0, z, 0.015));
    box(w - 0.02, h - 0.13, d - 0.03, CREAM, 0, 0.1, 0, 0.03);
    box(w, 0.035, d, OAK, 0, h - 0.035, 0, 0.016);
    for (let i = 0; i < n; i++) { const x = (i - (n - 1) / 2) * one; box(one - 0.02, h - 0.2, 0.02, "#fff7ea", x, 0.13, d / 2 - 0.022, 0.009); ball(0.015, OAK, x + (i < n / 2 ? 1 : -1) * (one / 2 - 0.06), 0.13 + (h - 0.2) * 0.75, d / 2 - 0.012, 1, 1, 0.7); }
  },
  "tv"(k, w, d, h) { screen(k, w, d, h, h * 0.1); },
  "monitor"(k, w, d, h) { screen(k, w, d, h, h * 0.2); },
  "keyboard"({ box }, w, d, h) {
    box(w, h * 0.6, d, STEEL, 0, 0, 0, 0.009);
    const rows = 4, cols = 12, kw = (w - 0.03) / cols, kd = (d - 0.026) / rows;
    for (let r = 0; r < rows - 1; r++) box(w - 0.03, h * 0.42, kd - 0.006, CREAM, 0, h * 0.58, (r - (rows - 1) / 2) * kd, 0.004);
    box(kw * 2.5, h * 0.42, kd - 0.006, CREAM, -w / 2 + 0.015 + kw * 1.25, h * 0.58, 1.5 * kd, 0.004);
    box(kw * 5, h * 0.42, kd - 0.006, SUN, 0, h * 0.58, 1.5 * kd, 0.004);
    box(kw * 2.5, h * 0.42, kd - 0.006, CREAM, w / 2 - 0.015 - kw * 1.25, h * 0.58, 1.5 * kd, 0.004);
  },
  "table lamp"(k, w, d, h) {
    const r = Math.min(w, d) / 2;
    k.turned([[0, 0], [r * 0.55, 0], [r * 0.62, h * 0.05], [r * 0.6, h * 0.22], [r * 0.36, h * 0.42], [r * 0.12, h * 0.52], [0, h * 0.53]], MINT, 0, 0);
    shade(k, r, h, 0.45);
  },
  "floor lamp"(k, w, d, h) {
    const r = Math.min(w, d) / 2;
    k.turned([[0, 0], [r * 0.78, 0], [r * 0.8, 0.012], [r * 0.7, 0.026], [0.03, 0.04], [0, 0.04]], INKY, 0, 0);
    k.rod(0.012, h * 0.84, INKY, 0, 0.02, 0);
    shade(k, r, h, 0.19);
  },
  "small plant"(k, w, d, h) { pot(k, w, d, h * 0.42); leaves(k, Math.min(w, d) / 2, h * 0.36, h, 9, 0.32); },
  "plant"(k, w, d, h) { pot(k, w * 0.72, d * 0.72, h * 0.32); leaves(k, Math.min(w, d) / 2, h * 0.28, h, 13, 0.2); },
  "books"({ box }, w, d, h) {
    const all = [[CORAL, 1, 0.2], [CREAM, 0.86, 0.16], [BLUE, 0.94, 0.2], [SUN, 0.8, 0.15], [MINT, 0.9, 0.2]];
    let x = -w / 2;
    for (const [colour, up, wide] of all) { const t = w * wide * 1.0989; box(t - 0.002, h * up, d * (0.9 + up * 0.1), colour, x + t / 2, 0, 0, 0.008); x += t; }
  },
  // Small things to collect and put on a shelf.
  "trophy"(k, w, d, h) {
    const r = Math.min(w, d) / 2;
    k.box(r * 1.5, h * 0.16, r * 1.5, INKY, 0, 0, 0, 0.012);
    k.rod(r * 0.16, h * 0.26, SUN, 0, h * 0.16, 0, r * 0.4);
    k.turned([[0, h * 0.42], [r * 0.5, h * 0.46], [r * 0.86, h * 0.7], [r * 0.95, h], [r * 0.82, h], [r * 0.74, h * 0.74], [0, h * 0.56]], SUN, 0, 0);
    for (const sx of [-1, 1]) k.put(new THREE.TorusGeometry(r * 0.34, r * 0.08, 8, 14), SUN, sx * r * 0.95, h * 0.78, 0);
  },
  // GORILLAGEAR's kit locker, from the measurements of its real design (gorillabox v3, 1 Dec 2026), outside only: the
  // panels, the door in its frame with the handle, the two speakers and the sign along the top of the front, the aerial,
  // and the keypad and screen on its right side. Sizes below are the design's own millimetres, with the door facing +X
  // there; nothing inside the box is drawn. The lights are the real box's too: a strip down each side of the door, and a glow
  // round the sign. Each light has a material of its own: the room colours them.
  "gorilla box"(k, w, d, h) {
    const SIDE = "#2a1c96", PURPLE = "#4834e1", GLASS = "#5b47ea", SHINE = "#8f7ff5";
    const sx = w / 616.4, sy = h / 1146, sz = d / 598.8;
    const B = (x0, y0, z0, x1, y1, z1, colour, r = 0.003) => k.box((y1 - y0) * sx, (z1 - z0) * sy, (x1 - x0) * sz, colour, ((y0 + y1) / 2 - 290.2) * sx, (z0 + 18) * sy, ((x0 + x1) / 2 - 281.4) * sz, r);
    B(-18, -18, 0, 540, 0, 1000, SIDE); B(-18, 540, 0, 540, 558, 1000, SIDE); B(-18, 0, 0, 0, 540, 1000, SIDE);      // left, right and back panels
    B(-18, -18, -18, 540, 558, 0, SIDE); B(-18, -18, 1000, 540, 558, 1018, SIDE);                                    // floor and roof
    B(520, 0, 0, 540, 540, 1000, INKY, 0.002);                                                                       // the opening the door shuts on
    B(520, 495, 80, 541, 515, 920, INKY, 0.002); B(520, 25, 80, 541, 45, 920, INKY, 0.002); B(520, 25, 40, 541, 515, 80, INKY, 0.002); B(520, 25, 920, 541, 515, 960, INKY, 0.002);   // the door's frame
    B(540, 25, 40, 558, 515, 960, GLASS, 0.004);                                                                     // the door
    for (const [y, z, len] of [[120, 800, 150], [165, 760, 90], [400, 170, 120]]) { const m = k.box(0.01, len * sy, 0.003, SHINE, (y - 290.2) * sx, (z + 18) * sy, (559 - 281.4) * sz, 0.001); m.rotation.z = -0.6; }
    B(539, 499, 460, 581, 511, 591, INKY, 0.004);                                                                    // the handle
    for (const [y0, y1, z0] of [[3, 130, 971], [408, 535, 968]]) {                                                   // a pair of speakers at each end of the top
      B(541, y0, z0, 569.5, y1, z0 + 56, PURPLE, 0.006);
      for (const c of [0.33, 0.67]) k.put(new THREE.CylinderGeometry(18 * sx, 18 * sx, 0.004, 14), INKY, (y0 + (y1 - y0) * c - 290.2) * sx, (z0 + 28 + 18) * sy, (570 - 281.4) * sz, [Math.PI / 2, 0, 0]);
    }
    B(542, 151, 964.5, 577, 387, 1029.5, PURPLE, 0.008);                                                             // the sign between them
    { const c = document.createElement("canvas"); c.width = 256; c.height = 64; const x = c.getContext("2d");
      x.fillStyle = "#6a58ee"; x.fillRect(0, 0, 256, 64); x.fillStyle = "#15131f"; x.font = "italic 900 34px Arial, Helvetica, sans-serif"; x.textAlign = "center"; x.textBaseline = "middle"; x.fillText("GORILLAGEAR", 128, 34, 236);
      const t = new THREE.CanvasTexture(c); t.colorSpace = THREE.SRGBColorSpace;
      const m = new THREE.Mesh(new THREE.PlaneGeometry(216 * sx, 50 * sy), new THREE.MeshBasicMaterial({ map: t })); m.position.set((269 - 290.2) * sx, (997 + 18) * sy, (577.6 - 281.4) * sz); m.userData.plain = true; k.add(m); }
    k.rod(9 * sx, 110 * sy, INKY, (490 - 290.2) * sx, 1036 * sy, (72 - 281.4) * sz); k.ball(12 * sx, INKY, (490 - 290.2) * sx, 1146 * sy, (72 - 281.4) * sz);   // the aerial
    B(352.5, 558, 820, 444, 595, 960.5, INKY, 0.006); B(376.5, 595, 915, 420, 596.5, 950.5, MINT, 0.001);             // the keypad and its screen, on the right side
    for (let r = 0; r < 4; r++) for (let c = 0; c < 3; c++) B(378 + c * 15, 595, 892 - r * 15, 388 + c * 15, 597, 902 - r * 15, CREAM, 0.001);
    const led = (geometry, x, y, z, info) => { const m = new THREE.Mesh(geometry, new THREE.MeshBasicMaterial({ color: "#aa3cff" })); m.position.set(x, y, z); m.userData.plain = m.userData.glow = true; m.userData.led = info; k.add(m); };
    // One unbroken strip down each side of the door and none under it, as on the real box (Suhail, 2 Jan). Each is many
    // short lengths that touch, so a colour can still run along it.
    const N = 40, total = N * 2, front = (541.5 - 281.4) * sz, low = 44 * sy, high = 992 * sy, seg = (high - low) / N, xl = (12 - 290.2) * sx, xr = (528 - 290.2) * sx;
    for (let i = 0; i < N; i++) led(new THREE.BoxGeometry(10 * sx, seg * 1.02, 0.006), xl, high - seg * (i + 0.5), front, { at: i / total, up: 1 - (i + 0.5) / N });
    for (let i = 0; i < N; i++) led(new THREE.BoxGeometry(10 * sx, seg * 1.02, 0.006), xr, low + seg * (i + 0.5), front, { at: (N + i) / total, up: (i + 0.5) / N });
    const R = 36;                                                                                                    // the glow round the sign, unbroken too
    for (let i = 0; i < R; i++) { const u = i / R * 4, side = Math.floor(u), f = u - side + 0.5 / (R / 4), a = side === 0 ? f : side === 1 ? 1 : side === 2 ? 1 - f : 0, b = side === 0 ? 1 : side === 1 ? 1 - f : side === 2 ? 0 : f, flat = side % 2 === 0; led(new THREE.BoxGeometry((flat ? 228 / (R / 4) * 1.04 : 5) * sx, (flat ? 5 : 58 / (R / 4) * 1.04) * sy, 0.004), (155 + a * 228 - 290.2) * sx, (968 + b * 58 + 18) * sy, (577.8 - 281.4) * sz, { at: i / R, up: 1, ring: true }); }
  },
  "rubber duck"(k, w, d, h) {
    k.ball(h * 0.36, SUN, 0, h * 0.34, -d * 0.06, w / (h * 0.9), 0.92, d / (h * 0.78));
    k.ball(h * 0.26, SUN, 0, h * 0.74, d * 0.14);
    k.ball(h * 0.11, CORAL, 0, h * 0.7, d * 0.4, 1.2, 0.5, 1);
    for (const sx of [-1, 1]) k.ball(h * 0.035, INKY, sx * h * 0.11, h * 0.82, d * 0.33);
    k.ball(h * 0.16, SUN, 0, h * 0.5, -d * 0.42, 0.8, 0.8, 1);
  },
  "toy robot"(k, w, d, h) {
    for (const sx of [-1, 1]) { k.box(w * 0.2, h * 0.26, d * 0.5, STEEL, sx * w * 0.18, 0, 0, 0.012); k.box(w * 0.14, h * 0.3, d * 0.36, STEEL, sx * w * 0.43, h * 0.3, 0, 0.012); }
    k.box(w * 0.66, h * 0.4, d * 0.8, BLUE, 0, h * 0.24, 0, 0.02);
    k.box(w * 0.3, h * 0.12, 0.01, SUN, 0, h * 0.38, d * 0.4, 0.004);
    k.box(w * 0.54, h * 0.28, d * 0.7, CREAM, 0, h * 0.66, 0, 0.022);
    for (const sx of [-1, 1]) k.ball(h * 0.04, INKY, sx * w * 0.13, h * 0.81, d * 0.35);
    k.rod(0.005, h * 0.08, STEEL, 0, h * 0.92, 0); k.ball(h * 0.035, CORAL, 0, h * 0.98, 0);
  },
  "cactus"(k, w, d, h) {
    const r = Math.min(w, d) / 2;
    pot(k, w * 0.8, d * 0.8, h * 0.32);
    k.ball(r * 0.46, LEAF, 0, h * 0.62, 0, 1, (h * 0.38) / (r * 0.46), 1);
    k.ball(r * 0.24, MINT, r * 0.62, h * 0.62, 0, 1, 1.6, 1); k.ball(r * 0.2, MINT, -r * 0.58, h * 0.5, 0, 1, 1.5, 1);
    k.ball(r * 0.14, CORAL, 0, h * 0.98, 0, 1, 0.7, 1);
  },
  "bananas"(k, w, d, h) {
    for (const [i, lean] of [[-1, -0.5], [0, 0], [1, 0.5]]) {
      const m = k.put(new THREE.TorusGeometry(w * 0.36, h * 0.22, 8, 14, Math.PI * 0.8), SUN, 0, h * 0.2 + w * 0.3, i * d * 0.26, [lean, 0, Math.PI * 1.1]);
      m.scale.z = 0.9;
    }
    k.box(0.03, 0.03, 0.03, "#8a6f3c", -w * 0.36, h * 0.7, 0, 0.008);
  },
  "clapperboard"(k, w, d, h) {
    k.box(w, h * 0.72, d * 0.5, INKY, 0, 0, 0, 0.012);
    k.box(w * 0.86, h * 0.5, 0.006, CREAM, 0, h * 0.08, d * 0.25, 0.004);
    k.box(w, h * 0.14, d * 0.5, INKY, 0, h * 0.84, 0, 0.01, [0, 0, 0.16]);
    for (let i = 0; i < 4; i++) k.box(w * 0.1, h * 0.145, d * 0.52, CREAM, -w * 0.36 + i * w * 0.24, h * 0.84 + (i - 1.5) * w * 0.038, 0, 0.004, [0, 0, 0.16]);
  },
  "globe"(k, w, d, h) {
    const r = Math.min(w, d) / 2;
    k.turned([[0, 0], [r * 0.6, 0], [r * 0.62, h * 0.04], [r * 0.14, h * 0.08], [r * 0.1, h * 0.2], [0, h * 0.2]], OAK, 0, 0);
    k.ball(r * 0.86, BLUE, 0, h - r * 0.9, 0);
    for (const [a, b, sz] of [[0.5, 0.3, 0.34], [2.3, -0.2, 0.3], [4.1, 0.4, 0.26], [3.2, 0.7, 0.2]]) k.ball(r * sz, LEAF, Math.cos(a) * Math.cos(b) * r * 0.66, h - r * 0.9 + Math.sin(b) * r * 0.66, Math.sin(a) * Math.cos(b) * r * 0.66);
    k.put(new THREE.TorusGeometry(r * 0.93, r * 0.035, 6, 20, Math.PI), SUN, 0, h - r * 0.9, 0, [0, 0, -Math.PI / 2 + 0.3]);
  },
  // ---------- things to film (Suhail, 1 Jan: "bikes, cars, different things you review"). Long ones run along x. ----------
  "bicycle"(k, w, d, h) {
    const R = h * 0.33, ax = w / 2 - R, bb = [-w * 0.04, R * 0.85], seat = [-w * 0.13, h * 0.8], head = [ax - R * 0.55, h * 0.78];
    for (const sx of [-1, 1]) { wheel(k, sx * ax, R, 0, R, 0.022, INKY, STEEL, 0.03); }
    for (const [p, q] of [[bb, seat], [bb, head], [seat, [head[0] - 0.03, head[1] - 0.02]], [bb, [-ax, R]], [seat, [-ax, R]], [head, [ax, R]]]) bar(k, 0.016, CORAL, p[0], p[1], q[0], q[1]);
    bar(k, 0.012, STEEL, seat[0], seat[1], seat[0] - 0.02, seat[1] + h * 0.09); k.box(0.24, 0.04, 0.12, INKY, seat[0] - 0.03, seat[1] + h * 0.08, 0, 0.018);
    bar(k, 0.012, STEEL, head[0], head[1], head[0] - 0.03, h - 0.02); k.rod(0.012, d * 0.9, INKY, head[0] - 0.03, h - 0.02 - d * 0.45, 0, 0.012, [Math.PI / 2, 0, 0]).position.y = h - 0.02;
    k.put(new THREE.CylinderGeometry(0.07, 0.07, 0.012, 14), SUN, bb[0], bb[1], 0.03, [Math.PI / 2, 0, 0]);
    for (const s of [-1, 1]) k.box(0.09, 0.02, 0.05, INKY, bb[0] + s * 0.12, bb[1] - s * 0.1, s * 0.09, 0.008);
  },
  "motorbike"(k, w, d, h) {
    const R = h * 0.28, ax = w / 2 - R;
    for (const sx of [-1, 1]) wheel(k, sx * ax, R, 0, R, 0.075, INKY, STEEL, 0.1);
    k.box(w * 0.3, h * 0.3, d * 0.42, STEEL, -w * 0.02, R * 0.7, 0, 0.04);
    k.ball(h * 0.2, CORAL, w * 0.08, h * 0.68, 0, 1.55, 0.8, (d * 0.42) / (h * 0.4));
    k.box(w * 0.32, h * 0.1, d * 0.36, INKY, -w * 0.2, h * 0.62, 0, 0.04);
    k.box(w * 0.2, h * 0.1, d * 0.3, CORAL, -w * 0.36, h * 0.6, 0, 0.04, [0, 0, 0.25]);
    for (const s of [-1, 1]) bar(k, 0.025, STEEL, ax, R, w * 0.23, h * 0.88, s * d * 0.12);
    bar(k, 0.03, STEEL, -ax, R, -w * 0.1, R * 1.2);
    k.put(new THREE.CylinderGeometry(0.018, 0.018, d, 10), INKY, w * 0.22, h * 0.93, 0, [Math.PI / 2, 0, 0]);
    k.ball(h * 0.09, SUN, w * 0.3, h * 0.76, 0, 0.7, 1, 1);
    k.put(new THREE.CylinderGeometry(0.045, 0.035, w * 0.36, 12), CREAM, -w * 0.24, R * 0.75, d * 0.24, [0, 0, Math.PI / 2 - 0.12]);
    k.box(w * 0.16, 0.02, 0.1, CORAL, ax, R * 2.02, 0, 0.01); k.box(w * 0.14, 0.02, 0.12, CORAL, -ax, R * 2.02, 0, 0.01);
  },
  "car"(k, w, d, h) {
    const R = h * 0.22, ax = w * 0.31, low = R * 0.75, body = h * 0.42, paint = CORAL;
    k.box(w, body, d, paint, 0, low, 0, 0.14);
    k.box(w * 0.52, h - low - body + 0.12, d * 0.9, paint, -w * 0.05, low + body - 0.12, 0, 0.16);
    // Glass: the sides as one dark band, and the screens front and back.
    k.box(w * 0.44, (h - low - body) * 0.55, d * 0.905, INKY, -w * 0.05, low + body + 0.03, 0, 0.03);
    k.box(0.03, (h - low - body) * 0.55, d * 0.74, INKY, -w * 0.05 + w * 0.262, low + body + 0.03, 0, 0.012); k.box(0.03, (h - low - body) * 0.55, d * 0.74, INKY, -w * 0.05 - w * 0.262, low + body + 0.03, 0, 0.012);
    for (const sx of [-1, 1]) for (const sz of [-1, 1]) wheel(k, sx * ax, R, sz * (d / 2 - 0.1), R, 0, INKY, CREAM, 0.2);
    for (const sz of [-1, 1]) { k.box(0.04, 0.11, 0.3, SUN, w / 2, low + body * 0.55, sz * d * 0.32, 0.015); k.box(0.04, 0.09, 0.32, "#c8453a", -w / 2, low + body * 0.6, sz * d * 0.3, 0.015); }
    k.box(0.05, 0.1, d * 0.96, STEEL, w / 2 - 0.01, low + 0.02, 0, 0.02); k.box(0.05, 0.1, d * 0.96, STEEL, -w / 2 + 0.01, low + 0.02, 0, 0.02);
    k.box(0.03, 0.12, d * 0.3, INKY, w / 2 + 0.005, low + body * 0.3, 0, 0.01);
    for (const sz of [-1, 1]) k.box(0.1, 0.07, 0.06, paint, w * 0.19, low + body + 0.02, sz * (d / 2 + 0.03), 0.02);
  },
  "scooter"(k, w, d, h) {
    const R = 0.1, ax = w / 2 - R;
    for (const sx of [-1, 1]) wheel(k, sx * ax, R, 0, R, 0.03, INKY, STEEL, 0.04);
    k.box(w * 0.58, 0.04, d * 0.32, INKY, -w * 0.06, R * 0.9, 0, 0.015);
    k.box(w * 0.5, 0.008, d * 0.26, MINT, -w * 0.06, R * 0.9 + 0.04, 0, 0.003);
    bar(k, 0.022, STEEL, ax, R, ax - 0.16, h - 0.03); k.box(0.1, 0.05, 0.1, MINT, -ax, R * 1.9, 0, 0.02);
    k.put(new THREE.CylinderGeometry(0.016, 0.016, d, 10), INKY, ax - 0.16, h - 0.03, 0, [Math.PI / 2, 0, 0]);
    k.box(0.05, 0.07, 0.025, INKY, ax - 0.15, h - 0.07, 0, 0.008); k.ball(0.03, SUN, ax - 0.09, h * 0.62, 0);
  },
  "skateboard"(k, w, d, h) {
    const R = h * 0.3;
    k.box(w * 0.8, 0.014, d, OAK, 0, h - 0.014, 0, 0.006);
    for (const sx of [-1, 1]) {
      k.put(new THREE.CylinderGeometry(d / 2, d / 2, 0.014, 14, 1, false, 0, Math.PI), OAK, sx * w * 0.4, h - 0.007 + 0.008, 0, [0, sx > 0 ? 0 : Math.PI, sx * 0.25]);
      k.box(0.05, h - 2 * R - 0.014, d * 0.5, STEEL, sx * w * 0.28, 2 * R * 0.8, 0, 0.006);
      for (const sz of [-1, 1]) k.put(new THREE.CylinderGeometry(R, R, 0.035, 12), CORAL, sx * w * 0.28, R, sz * (d / 2 - 0.02), [Math.PI / 2, 0, 0]);
    }
    k.box(w * 0.5, 0.004, d * 0.5, INKY, 0, h, 0, 0.001);
  },
  "guitar"(k, w, d, h) {
    const lean = -0.16, g = new THREE.Group(), kk = kitOf(g);
    for (const a of [0.5, 2.6, 4.4]) bar(k, 0.01, INKY, 0, h * 0.24, Math.cos(a) * w * 0.45, 0.005, -d * 0.12, -d * 0.12 + Math.sin(a) * d * 0.32);
    k.rod(0.012, h * 0.5, INKY, 0, h * 0.2, -d * 0.12);
    for (const sx of [-1, 1]) k.box(0.02, 0.02, d * 0.42, INKY, sx * w * 0.16, h * 0.2, d * 0.06, 0.006);
    kk.ball(w * 0.5, SUN, 0, h * 0.2, 0, 1, 0.92, 0.16); kk.ball(w * 0.38, SUN, 0, h * 0.4, 0, 1, 0.9, 0.2);
    kk.put(new THREE.CylinderGeometry(w * 0.13, w * 0.13, 0.012, 14), INKY, 0, h * 0.3, w * 0.085, [Math.PI / 2, 0, 0]);
    kk.box(w * 0.14, h * 0.48, 0.03, "#8a5a3c", 0, h * 0.42, 0.03, 0.01); kk.box(w * 0.2, h * 0.12, 0.03, INKY, 0, h * 0.88, 0.02, 0.012);
    kk.box(w * 0.24, 0.03, 0.02, INKY, 0, h * 0.13, w * 0.08, 0.006);
    g.rotation.x = lean; g.position.set(0, h * 0.04, d * 0.1); k.add(g);
  },
  "console"(k, w, d, h) {
    k.box(w * 0.62, h, d, CREAM, -w * 0.19, 0, 0, 0.02); k.box(w * 0.62, h * 0.16, d * 1.01, INKY, -w * 0.19, h * 0.42, 0, 0.004);
    k.ball(0.008, MINT, -w * 0.44, h * 0.5, d * 0.5);
    k.box(w * 0.3, h * 0.35, d * 0.34, INKY, w * 0.33, 0, d * 0.2, 0.014);
    for (const sx of [-1, 1]) { k.ball(h * 0.22, INKY, w * 0.33 + sx * w * 0.13, h * 0.2, d * 0.32, 0.8, 0.8, 1.3); k.ball(h * 0.1, sx > 0 ? CORAL : BLUE2, w * 0.33 + sx * w * 0.07, h * 0.36, d * 0.2); }
  },
  "laptop"(k, w, d, h) {
    k.box(w, 0.016, d, STEEL, 0, 0, 0, 0.006); k.box(w * 0.84, 0.003, d * 0.5, INKY, 0, 0.016, -d * 0.12, 0.001); k.box(w * 0.3, 0.003, d * 0.2, "#6a6880", 0, 0.016, d * 0.32, 0.001);
    const lid = k.box(w, h * 1.02, 0.012, STEEL, 0, 0.012, -d / 2 - h * 0.1, 0.005, [-0.22, 0, 0]);
    const glass = new THREE.Mesh(new RoundedBoxGeometry(w * 0.92, h * 0.9, 0.004, 2, 0.002), mat(BLUE2)); glass.position.z = 0.007; glass.userData.plain = true; lid.add(glass);
  },
  "trainers"(k, w, d, h) {
    for (const sx of [-1, 1]) {
      const x = sx * w * 0.24, t = [0, sx * 0.18, 0];
      k.box(w * 0.36, h * 0.24, d * 0.96, CREAM, x, 0, 0, 0.02, t);
      k.ball(w * 0.17, CORAL, x + sx * 0.008, h * 0.42, d * 0.16, 1, (h * 0.5) / (w * 0.34), (d * 0.6) / (w * 0.34)).rotation.y = sx * 0.18;
      k.box(w * 0.3, h * 0.66, d * 0.42, CORAL, x - sx * 0.02, h * 0.22, -d * 0.24, 0.03, t);
      k.box(w * 0.2, h * 0.1, d * 0.3, CREAM, x, h * 0.62, d * 0.06, 0.008, [0.5, sx * 0.18, 0]);
    }
  },
  "phone"(k, w, d, h) {
    k.box(w * 0.9, 0.012, d, STEEL, 0, 0, 0, 0.005); k.box(w * 0.5, h * 0.4, 0.012, STEEL, 0, 0.004, -d * 0.3, 0.004, [-0.25, 0, 0]);
    const body = k.box(w * 0.86, h * 0.96, 0.012, INKY, 0, h * 0.04, -d * 0.08, 0.008, [-0.25, 0, 0]);
    const glass = new THREE.Mesh(new RoundedBoxGeometry(w * 0.78, h * 0.88, 0.003, 2, 0.001), mat(BLUE2)); glass.position.z = 0.007; glass.userData.plain = true; body.add(glass);
  },
  "speaker"({ box, put }, w, d, h) {
    box(w, h, d - 0.015, INKY, 0, 0, -0.0075, 0.03);
    for (const [y, r] of [[0.8, 0.2], [0.55, 0.36], [0.24, 0.36]]) {
      const ring = Math.min(w * r, h * 0.13);
      put(new THREE.CylinderGeometry(ring, ring, 0.02, 26), STEEL, 0, h * y, d / 2 - 0.02, [Math.PI / 2, 0, 0]);
      put(new THREE.SphereGeometry(ring * 0.45, 16, 8), CREAM, 0, h * y, d / 2 - 0.012).scale.z = 0.3;
    }
  },
};
function screen({ box }, w, d, h, foot) {
  const thin = Math.min(0.045, d * 0.4);
  box(w, h - foot, thin, INKY, 0, foot, 0, 0.018);
  box(w - 0.03, h - foot - 0.03, 0.008, "#4b5f8c", 0, foot + 0.015, thin / 2, 0.003);
  box(0.06, foot + 0.05, thin * 0.6, STEEL, 0, 0.005, -thin * 0.3, 0.012);
  box(w * 0.4, 0.016, d, STEEL, 0, 0, 0, 0.007);
}
function shade({ turned }, r, h, part) {
  const low = h * (1 - part);
  turned([[r * 0.97, low], [r, low + 0.008], [r * 0.7, h - 0.006], [r * 0.67, h], [0, h]], "#fff0c9", 0, 0);
}
function pot({ turned }, w, d, h) {
  const r = Math.min(w, d) / 2;
  turned([[0, 0], [r * 0.66, 0], [r * 0.74, h * 0.06], [r * 0.95, h * 0.78], [r, h * 0.82], [r, h * 0.97], [r * 0.95, h], [r * 0.84, h], [r * 0.82, h * 0.88], [0, h * 0.88]], POT, 0, 0);
}
// Fat leaves on a golden-angle spiral: the low ones lean out, the last stands straight up.
function leaves({ ball, rod }, r, from, h, n, fat) {
  for (let i = 0; i < n; i++) {
    const k = i / (n - 1), a = i * 2.39996, lean = (1 - k) * 0.95, len = (h - from) * (0.55 + 0.45 * k), c = Math.cos(a), s = Math.sin(a);
    const out = Math.min(Math.sin(lean) * len / 2, r * 0.55);
    const m = ball(len / 2, i % 3 ? LEAF : MINT, c * out, from + Math.cos(lean) * len / 2, s * out, fat, 1, fat * 0.35);
    m.rotation.set(0, -a, -lean, "YXZ");
  }
}

export const rounds = (kind) => !!MAKE[kind];
export function rounded(kind, w, d, h, p) {
  const g = new THREE.Group();
  MAKE[kind](kitOf(g), w, d, h, p);
  return g;
}
