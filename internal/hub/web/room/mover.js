// The plain figure, polished and springy. One smooth body that bends (no seams), and every joint is on a spring,
// so it leans into a move, overshoots when it stops, and its hat and tummy arrive a beat late.
import * as THREE from "./vendor/three.module.min.js";
import * as C from "./crew.js";
import { melt, cut, skinOf } from "./smooth.js";
const V = (x = 0, y = 0, z = 0) => new THREE.Vector3(x, y, z), Q = () => new THREE.Quaternion(), E = (x, y, z, o) => new THREE.Euler(x, y, z, o);
const PI = Math.PI, sin = Math.sin, cos = Math.cos, clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x)), mix = (a, b, k) => a + (b - a) * k, ease = (x) => { x = clamp(x); return x * x * (3 - 2 * x); };
const HIP = 0.86, THIGH = 0.41, SHIN = 0.385, SH = 1.352, EL = 0.29, HAND = 0.5, HOSE = 0.036;
// A round tube down the y axis, from a list of [how far down, how thick]; the last points can turn in to make a hem.
const tubeOf = (list, x, y, n = 28) => new THREE.LatheGeometry(list.map(([d, r]) => new THREE.Vector2(Math.max(0, r), -d)).reverse(), n).translate(x, y, 0);
const along = (a, b, n, f) => Array.from({ length: n + 1 }, (_, i) => { const d = a + (b - a) * i / n; return [d, f(d)]; });
const hem = (d, r, t = 0.007) => [[d - 0.012, r], [d - 0.004, r + 0.0015], [d, r - 0.001], [d + 0.001, r - t * 0.6], [d - 0.004, r - t], [d - 0.03, r - t]];
const cap = (r, d0) => [0, 0.3, 0.6, 0.9, 1.2, 1.571].map((a) => [d0 - r * cos(a), r * sin(a)]);

export function person(o) {
  const s = { colour: "#8b6cf0", sex: "none", weight: 0, shoulders: 0, hips: 0, height: 1, hat: "none", ...o }, t = s.weight, k = (1 + 0.3 * t) * (s.sex === "woman" ? 0.94 : s.sex === "man" ? 1.05 : 1); C.sized(s); skinOf.cell = s.cell || 0.0145; const R = s.cell > 0.02 ? [20, 14] : [48, 32];
  const root = new THREE.Group(), tilt = new THREE.Group(), stretch = new THREE.Group(); root.add(tilt); tilt.add(stretch);
  const bones = [], names = {}, bone = (n, p, x, y, z) => { const b = new THREE.Bone(); b.position.set(x, y, z); (p || stretch).add(b); names[n] = bones.length; bones.push(b); return b; };
  const pel = bone("pel", null, 0, HIP, 0), chest = bone("chest", pel, 0, 0.21, 0), head = bone("head", chest, 0, 1.45 - HIP - 0.21, 0), belly = bone("belly", pel, 0, 0.16, 0.06);
  const wx = 0.172 + (s.sex === "man" ? 0.012 : s.sex === "woman" ? -0.012 : 0) + 0.036 * s.shoulders + 0.026 * t, hx = 0.07 + (s.sex === "woman" ? 0.006 : 0) + 0.022 * t + 0.014 * s.hips, arms = [], legs = [];
  for (const d of [-1, 1]) {
    const sh = bone("sh" + d, chest, d * wx, SH - HIP - 0.21, 0), e = []; let up = sh; for (let i = 0; i < 3; i++) { up = bone("el" + d + i, up, 0, i ? -HOSE : -(EL - HOSE), 0); e.push(up); }
    arms.push({ d, sh, e, hand: bone("ha" + d, up, 0, -(HAND - EL - HOSE), 0) });
    const th = bone("th" + d, pel, d * hx, 0, 0), kn = []; up = th; for (let i = 0; i < 3; i++) { up = bone("kn" + d + i, up, 0, i ? -HOSE : -(THIGH - HOSE), 0); kn.push(up); }
    legs.push({ d, th, kn, foot: bone("fo" + d, up, 0, -(SHIN - HOSE), 0), hx: d * hx });
  }
  // The skin is made with the arms part way out, so the armpits stay open.
  const OUT = 0.8; for (const a of arms) a.sh.rotation.z = a.d * OUT;
  root.updateMatrixWorld(true); const skel = new THREE.Skeleton(bones);
  // Which bones each point follows.
  const chain = (d, list) => { const out = []; let left = 1; for (let i = list.length - 1; i > 0; i--) { const [n, at] = list[i], w = ease((d - at + HOSE / 2) / HOSE) * left; if (w > 0.001) out.push([n, w]); left -= w; } if (left > 0.001) out.push([list[0][0], left]); return out; };
  const armC = (d, q) => chain(q, [["sh" + d], ["el" + d + 0, EL - HOSE], ["el" + d + 1, EL], ["el" + d + 2, EL + HOSE], ["ha" + d, HAND]]);
  const legC = (d, q) => chain(q, [["th" + d], ["kn" + d + 0, THIGH - HOSE], ["kn" + d + 1, THIGH], ["kn" + d + 2, THIGH + HOSE], ["fo" + d, THIGH + SHIN - 0.008]]);
  const bodyW = (x, y, z) => { const c = ease((y - 0.95) / 0.24), b = clamp(C.near(y, 1.02, 0.13) * clamp((z + 0.02) / 0.1) * 0.9 * clamp(0.25 + t), 0, 0.95); return [["belly", b], ["chest", c * (1 - b)], ["pel", (1 - c) * (1 - b)]]; };
  function skin(geo, mat, how) {
    const p = geo.attributes.position, ix = new Uint16Array(p.count * 4), wt = new Float32Array(p.count * 4);
    for (let i = 0; i < p.count; i++) { const w = how(p.getX(i), p.getY(i), p.getZ(i)).sort((a, b) => b[1] - a[1]).slice(0, 4), all = w.reduce((a, b) => a + b[1], 0); w.forEach(([n, v], j) => { ix[i * 4 + j] = names[n]; wt[i * 4 + j] = v / all; }); }
    geo.setAttribute("skinIndex", new THREE.BufferAttribute(ix, 4)); geo.setAttribute("skinWeight", new THREE.BufferAttribute(wt, 4));
    const m = new THREE.SkinnedMesh(geo, typeof mat === "string" ? C.cloth(mat) : mat); m.frustumCulled = false; m.castShadow = m.receiveShadow = true; stretch.add(m); m.bind(skel, new THREE.Matrix4()); return m;
  }
  const home = bones.map((b) => b.getWorldPosition(V()).negate());   // where each bone starts, so things can be hung on it later, wherever the person stands by then
  const rigid = (n, at) => { const g = new THREE.Group(), b = bones[names[n]]; g.position.copy(at ? V(...at) : home[names[n]]); b.add(g); return g; };
  // The figure itself.
  const S = s.colour, ar = (d) => mix(0.043, 0.029, ease(d / 0.52)) * k, lr = (d) => mix(0.062, 0.043, ease(d / 0.78)) * k;
  // The round shapes it is melted from. "on" grows them for clothes; "thin" slims whatever a piece of clothing hides.
  const sa = sin(OUT), ca = cos(OUT), seg = (x, y, z, h, l) => { const e = y < 0 ? y : y > l ? y - l : 0; return Math.sqrt(x * x + e * e + z * z) - h; };
  const armAt = (x, y) => { const d = x < 0 ? -1 : 1, X = d * x - wx, Y = y - SH; return [X * sa - Y * ca, X * ca + Y * sa]; };  // [how far down the arm, how far off to the outside]
  const armD = (x, y, z, on) => { const [q, o] = armAt(x, y); return seg(o, q, z, ar(clamp(q, 0, HAND)) + on(q), HAND - 0.01); };
  const legD = (x, y, z, on) => { const q = HIP - y; return cut(seg(Math.abs(x) - hx, q, z, lr(clamp(q, 0, 0.79)) + on(q), THIGH + SHIN), 0.008 - Math.abs(x), 0.02); };
  const egg = (x, y, z, a, b, c) => { const k0 = Math.hypot(x / a, y / b, z / c), k1 = Math.hypot(x / a / a, y / b / b, z / c / c); return k1 < 1e-6 ? -Math.min(a, b, c) : k0 * (k0 - 1) / k1; };
  const table = Array.from({ length: 90 }, (_, i) => { let a = 0, b = 0; for (let j = -4; j <= 4; j++) { const g = Math.exp(-j * j / 7); a += g * C.wideAt(clamp(0.75 + i * 0.008 + j * 0.009, 0.75, 1.436)); b += g; } return a / b; });
  const widths = (y) => { const u = clamp((y - 0.75) / 0.008, 1, 87), i = Math.floor(u), f = u - i, [a, b, c, d] = [table[i - 1], table[i], table[i + 1], table[i + 2]]; return b + 0.5 * f * (c - a + f * (2 * a - 5 * b + 4 * c - d + f * (3 * (b - c) + d - a))); };
  const trunk = (x, y, z, out, lo) => { const Y = clamp(y, 0.79, 1.436), w = widths(Y) * mix(1, 0.9, ease((0.9 - y) / 0.1)) + out, dp = w * C.deepAt(Y, z > 0), R = Math.hypot(x, z), f = Math.hypot(x / w, z / dp); return cut(cut(R < 1e-5 ? -dp : R * (1 - 1 / f), lo - y, 0.06), y - 1.441 - out, 0.03); };
  const none = () => 0, slim = (to) => (q) => q < to ? -0.009 * ease((to - q) / 0.02) : 0, worn = (v) => !!v && v !== "none", topped = worn(s.top) || s.tee || s.hivis, long = topped && worn(s.top) && !["tee", "stripe", "hivis", "apron", "vest", "tank", "crop"].includes(s.top), legged = worn(s.legs) ? s.legs : s.trousers ? "trousers" : s.top === "space" ? "space" : "", booted = s.boots || s.shoes === "boots",
    aThin = !topped || s.top === "tank" || s.top === "crop" ? none : slim(long ? 0.42 : 0.15), lThin = !legged ? none : legged === "shorts" ? slim(0.28) : legged === "skirt" ? slim(0.3) : legged === "leggings" ? slim(0.69) : booted ? () => -0.013 : slim(0.745), bThin = topped && s.top !== "crop" ? -0.009 : 0, legEnd = s.boots ? THIGH + SHIN - 0.03 : 9;
  const body = (x, y, z) => {
    let t = 9, a = 9, l = 9;
    if (y > 0.6) { t = trunk(x, y, z, bThin, 0.785);  }
    if (y > 0.8 && Math.abs(x) > 0.08) { a = armD(x, y, z, aThin); const [q, o] = armAt(x, y); if (q > 0.4) a = melt(a, egg(o, q - HAND - 0.012, z, 0.034 * k, 0.05, 0.037 * k), 0.05); }
    if (y < 1) { l = legD(x, y, z, lThin); if (legEnd < 1) l = Math.max(l, HIP - legEnd - y); else if (y < 0.2) l = melt(l, egg(Math.abs(x) - hx, y - 0.034, z - 0.024, 0.047 * k, 0.034, 0.08), 0.05); }
    return melt(melt(t, a, 0.02), l, 0.022);
  };
  // Who carries each point: the trunk, an arm or a leg, shading from one to the next.
  const who = (x, y, z) => {
    const d = x < 0 ? -1 : 1, T = trunk(x, y, z, 0, 0.785), out = []; let left = 1;
    const A = Math.abs(x) > 0.08 ? armD(x, y, z, none) : 9, L = y < 0.95 ? legD(x, y, z, none) : 9;
    if (A < L) { const w = ease(0.5 + (T - armD(x, y, z, none)) / 0.05); if (w > 0.002) { for (const [n, v] of armC(d, armAt(x, y)[0])) out.push([n, v * w]); left -= w; } }
    else if (y < 0.95) { const w = ease(0.5 + (T - L) / 0.06), o = 0.5 * (1 - ease(Math.abs(x) / 0.02)); if (w > 0.002) { for (const [n, v] of legC(d, HIP - y)) out.push([n, v * w * (1 - o)]); if (o > 0.002) out.push(["th" + -d, w * o]); left -= w; } }
    if (left > 0.002) { const h = 0; for (const [n, v] of bodyW(x, y, z)) out.push([n, v * left * (1 - h)]); if (h) out.push(["head", h * left]); }
    return out;
  };
  const zz = 0.2 + 0.1 * Math.max(0, t), wide = wx + 0.66 * sa;
  skin(skinOf(body, [-wide, -0.02, -0.18], [wide, 1.52, zz]), S, who); C.part(rigid("head", [0, 0, 0]), new THREE.SphereGeometry(0.112, ...R), S, [0, 0.135, 0], null, [0.96 + 0.07 * Math.max(0, t), 1.06, 1]);
  // Clothes, on the same bones. The wardrobe is crew.js's: hair, hat, top, legs, shoes, specs, extra, hold, each with a colour.
  // (tee, trousers, boots, hivis and belt are the older, shorter way to ask for the same things.)
  const has = (v) => !!v && v !== "none", blank = () => new THREE.Group();
  // What a wardrobe piece makes for the old stiff figure is baked and hung on the bones, so it bends with the body.
  const wear = (make, skip = 0) => { const g = blank(), r = { body: g, head: blank(), arms: [-1, 1].map((d) => ({ shoulder: blank(), elbow: blank(), side: d })), legs: [-1, 1].map((d) => ({ thigh: blank(), knee: blank(), side: d })) }; make(r); g.updateMatrixWorld(true);
    const made = g.children.filter((m) => m.isMesh); for (const m of made.slice(skip)) skin(m.geometry.clone().applyMatrix4(m.matrixWorld), m.material, bodyW); return made; };
  const SLEEVE = { tee: 0.17, stripe: 0.17, hivis: 0.17, apron: 0.17, vest: 0.17, tank: 0.035, crop: 0.035 }, HEM = { crop: 1.13 }, THICK = { hoodie: 0.008, space: 0.02, suit: 0.004 }, NECKED = { roll: 1, hoodie: 1, shirt: 1, suit: 1, space: 1 };
  const top = has(s.top) && C.TOPS[s.top] ? s.top : s.tee || s.hivis ? (s.hivis ? "hivis" : "tee") : null;
  if (top) { const tc = s.topColour || s.tee || "#33507a", made = wear((r) => C.TOPS[top][1](r, C.cloth(tc), k, tc), 1), base = top === "suit" ? C.cloth(tc) : made[0].material, to = SLEEVE[top] || 0.44, th = THICK[top] || 0, on = (q) => 0.012 + th + 0.008 * clamp(q / to), lo = HEM[top] || 0.852;
    const g = skinOf((x, y, z) => { const a = Math.abs(x) > 0.08 ? cut(armD(x, y, z, on), armAt(x, y)[0] - to, 0.01) : 9; return melt(cut(trunk(x, y, z, 0.01 + th + 0.006 * clamp((0.95 - y) / 0.1), 0.7), lo - y, 0.012), a, 0.05); }, [-wx - 0.24 - (to > 0.3 ? 0.3 : 0), 0.62, -0.2 - th], [wx + 0.24 + (to > 0.3 ? 0.3 : 0), 1.48, zz + 0.02 + th]), uv = g.attributes.uv, at = g.attributes.position;
    for (let i = 0; i < at.count; i++) uv.setXY(i, 0.5, (at.getY(i) - (lo - 0.007)) / (1.438 - lo + 0.007)); skin(g, base, who);
    if (!NECKED[top]) skin(new THREE.TorusGeometry(0.054 * k, 0.0075, 8, 20).rotateX(PI / 2).translate(0, 1.446, 0), base, () => [["chest", 1]]); }
  const shod = has(s.shoes) || !!s.boots, bottoms = has(s.legs) && C.LEGS[s.legs] ? s.legs : s.trousers ? "trousers" : top === "space" ? "space" : null;
  if (bottoms) { const th = bottoms === "space" ? 0.016 : 0, to = bottoms === "shorts" ? 0.3 : bottoms === "skirt" ? 0.34 : bottoms === "leggings" ? 0.71 : shod ? 0.735 : 0.765, m = C.cloth(bottoms === "space" ? "#e9e7ef" : s.legColour || s.trousers || "#2b2d3a"), tight = bottoms === "leggings", on = (q) => tight ? 0.004 : 0.009 + th + 0.011 * clamp(q / to), wrap = bottoms !== "skirt" ? null : (x, y, z) => { const q = HIP - y, dx = Math.abs(x) - (hx + 0.055 * k + q * 0.1), dz = Math.abs(z - 0.005) - (0.085 * k + q * 0.09); return Math.min(Math.max(dx, dz), 0) + Math.hypot(Math.max(dx, 0), Math.max(dz, 0)) - 0.035; };
    skin(skinOf((x, y, z) => melt(cut(trunk(x, y, z, tight ? 0.004 : 0.007 + th, 0.772), y - 0.9, 0.01), cut(wrap ? Math.min(legD(x, y, z, on), cut(wrap(x, y, z), y - HIP - 0.03, 0.02)) : legD(x, y, z, on), HIP - to - y, 0.012), 0.06), [-hx - 0.18, 0.05, -0.22], [hx + 0.18, 0.95, zz + th]), m, who);
    if (bottoms === "turn") for (const l of legs) C.part(rigid("kn" + l.d + "2"), C.cyl(0.05 * k + 0.014, 0.05 * k + 0.014, 0.04, 16), "#c9d0dc", [l.hx, 0.125, 0]);
  }
  if (has(s.shoes) && C.SHOES[s.shoes]) C.SHOES[s.shoes][1]({ legs: legs.map((l) => { const g = blank(); g.position.set(l.hx, 0.45, 0); rigid("fo" + l.d).add(g); return { knee: g, side: l.d }; }) }, C.cloth(s.shoeColour || "#f0eee8"), k);
  else if (s.boots) for (const { d } of legs) { const f = rigid("fo" + d, [0, 0, 0]), b = s.boots; C.part(f, C.ball(1), b, [0, -0.02, 0.036], null, [0.054 * k, 0.046, 0.098]); C.part(f, new THREE.LatheGeometry([[0.046, -0.02], [0.05, 0.02], [0.054, 0.075], [0.057, 0.082], [0.054, 0.087], [0.047, 0.08]].map(([r, y]) => new THREE.Vector2(r * k, y)), 16), b); C.part(f, C.slab(0.112 * k, 0.205, 0.024, 0.054), "#3b2d24", [0, -0.054, 0.036], [PI / 2, 0, 0]); }
  const extra = has(s.extra) && C.EXTRAS[s.extra] ? s.extra : s.belt ? "belt" : null; if (extra) wear((r) => C.EXTRAS[extra][1](r, k));
  const hg = blank(); head.add(hg); const mask = s.hat === "gorilla", hair = mask ? "none" : s.hat === "space" ? (has(s.hair) && s.hair !== "scarf" ? "short" : s.hair) : C.HATTED.has(s.hat) || C.ROOMY.has(s.hat) || s.hat === "cone" ? C.COVER[s.hair] || s.hair : s.hair;
  if (has(hair) && C.HAIR[hair]) C.HAIR[hair][1](hg, C.cloth(s.hairColour || "#231c1b")); if (has(s.specs) && !mask && C.SPECS[s.specs]) C.SPECS[s.specs][1]({ head: hg });
  if (s.hold === "boom") { const g = blank(); g.position.set(0.02, 1.74, 0.16); g.rotation.x = 1.36; rigid("chest").add(g); C.part(g, C.cyl(0.009, 0.012, 1.9, 12), "#26242d", [0, 0.5, 0]); C.part(g, new THREE.CapsuleGeometry(0.045, 0.2, 6, 12), "#55525f", [0, 1.52, 0]); }
  else if (has(s.hold) && C.HOLDS[s.hold]?.[1]) { const e = blank(); e.position.y = 0.285; bones[names.ha1].add(e); C.HOLDS[s.hold][1]({ elbow: e }); }
  // The hat sits on its own little spring.
  const hat = new THREE.Group(); hat.position.y = 0.2; head.add(hat); if (has(s.hat) && C.HATS[s.hat]) { const g = new THREE.Group(), big = s.hat === "gorilla" ? 1.2 : C.ROOMY.has(s.hat) && has(s.hair) ? 1.1 : 1; g.scale.setScalar(big); g.position.y = -0.2 + 0.14 * (1 - big); hat.add(g); C.HATS[s.hat][1](g, C.cloth(s.hatColour || "#7d3b3b")); }
  root.scale.setScalar(s.height);

  // ---- springs
  const D = {}, sp = (n, w, z, x = 0) => { D[n] = { x, v: 0, to: x, w, z }; };
  sp("py", 17, 0.42); sp("px", 15, 0.6); sp("pz", 15, 0.6); sp("lean", 14, 0.45); sp("roll", 13, 0.4); sp("twist", 14, 0.5); sp("clean", 12, 0.36); sp("croll", 11, 0.34); sp("ctwist", 12, 0.4);
  sp("hx", 11, 0.3); sp("hy", 12, 0.42); sp("hz", 10, 0.28); sp("st", 21, 0.24, 1); sp("tip", 9, 0.4); sp("tipz", 9, 0.35);
  for (const i of [0, 1]) { sp("sx" + i, 13, 0.36); sp("sz" + i, 12, 0.34); sp("sy" + i, 13, 0.5); sp("ex" + i, 15, 0.34); sp("ez" + i, 15, 0.4); sp("wx" + i, 13, 0.25); sp("fx" + i, 26, 0.6); sp("fy" + i, 26, 0.6); sp("fz" + i, 26, 0.6); sp("fp" + i, 20, 0.4); }
  sp("hatx", 13, 0.13); sp("hatz", 13, 0.13); sp("haty", 17, 0.2); sp("by", 19, 0.16); sp("bz", 17, 0.18);
  const P = { rigid, inHand: (i) => { const e = new THREE.Group(); e.position.y = 0.285; bones[names["ha" + (i ? 1 : -1)]].add(e); return e; }, hx, grip: 0, hands: [V(), V()], root, D, spec: s, y: 0, vy: 0, held: false, floor: 0 }, last = { h: V(), v: V(), p: 0, pv: 0 }, L = V(), q1 = Q(), q2 = Q(), I = Q(), m4 = new THREE.Matrix4(), one = V(1, 1, 1);
  P.kick = (n, v) => { D[n].v += v; };
  const spread = (list, q) => { q1.copy(I).slerp(q, 1 / 3); for (const b of list) b.quaternion.copy(q1); };
  P.rest = () => { for (const n in D) if (n !== "st") D[n].to = 0; D.st.to = 1; D.py.to = -0.012; for (const i of [0, 1]) { const d = i ? 1 : -1; D["sx" + i].to = 0.05; D["sz" + i].to = (s.extra === "float" ? 0.56 : 0.13) + 0.15 * Math.max(0, t); D["ex" + i].to = -0.22; D["fx" + i].to = d * (hx + 0.012); D["fp" + i].to = 0; } };
  P.snap = () => { for (const n in D) { D[n].x = D[n].to; D[n].v = 0; } };
  P.step = (dt) => {
    const n = Math.max(1, Math.ceil(dt / 0.006)), h = dt / n;
    for (let j = 0; j < n; j++) for (const i in D) { const a = D[i]; a.v += (a.w * a.w * (a.to - a.x) - 2 * a.z * a.w * a.v) * h; a.x += a.v * h; }
    pose();
    // What the hat and the tummy feel: how sharply the head and hips just changed speed.
    root.updateMatrixWorld(true); head.getWorldPosition(L); const v = L.clone().sub(last.h).divideScalar(Math.max(dt, 0.001)); if (last.on) { const a = v.clone().sub(last.v).clampLength(0, 7).applyQuaternion(root.getWorldQuaternion(q2).invert()); D.hatx.v += a.z * -1.5; D.hatz.v += a.x * 1.5; D.haty.v -= a.y * 0.16; const y = pel.getWorldPosition(V()).y, pv = (y - last.p) / dt; D.by.v -= clamp(pv - last.pv, -4, 4) * 0.42; D.bz.v -= clamp(a.z, -3, 3) * 0.15; last.p = y; last.pv = pv; } else last.p = pel.getWorldPosition(V()).y; last.v.copy(v); last.h.copy(L); last.on = true;
  };
  function pose() {
    const g = (n) => D[n].x, sc = clamp(g("st"), 0.8, 1.2); stretch.scale.set(1 / Math.sqrt(sc), sc, 1 / Math.sqrt(sc)); tilt.rotation.set(g("tip"), 0, g("tipz")); tilt.position.y = P.y;
    pel.position.set(g("px"), HIP + g("py"), g("pz")); pel.rotation.set(g("lean"), g("twist"), g("roll")); chest.rotation.set(g("clean"), g("ctwist"), g("croll")); head.rotation.set(g("hx"), g("hy"), g("hz"));
    belly.position.set(0, 0.16 + clamp(g("by"), -0.05, 0.05), 0.06 + clamp(g("bz"), -0.03, 0.03));
    hat.rotation.set(clamp(g("hatx"), -0.6, 0.6), 0, clamp(g("hatz"), -0.6, 0.6)); hat.position.y = 0.2 + Math.max(-0.004, g("haty"));
    arms.forEach((a, i) => { a.sh.rotation.set(g("sx" + i), a.d * g("sy" + i), a.d * Math.max(s.extra === "float" ? 0.5 + 0.12 * Math.max(0, t) : 0.02, g("sz" + i)), "XZY"); spread(a.e, q2.setFromEuler(E(g("ex" + i), 0, a.d * g("ez" + i)))); a.hand.rotation.set(g("wx" + i), 0, 0); });
    if (P.grip > 0.001) { root.updateMatrixWorld(true); arms.forEach((a, i) => {
      L.copy(P.hands[i]); chest.worldToLocal(L).sub(a.sh.position); const A = EL, B = HAND - EL + 0.02, len = clamp(L.length(), 0.12, (A + B) * 0.995); L.normalize();
      const kn = PI - Math.acos(clamp((A * A + B * B - len * len) / (2 * A * B), -1, 1)), al = Math.acos(clamp((A * A + len * len - B * B) / (2 * A * len), -1, 1));
      const want = Q().setFromAxisAngle(L, a.d * (P.splay ?? 0.45)).multiply(Q().setFromUnitVectors(V(0, -1, 0), L)).multiply(q2.setFromAxisAngle(V(1, 0, 0), al)), bend = Q().setFromEuler(E(g("ex" + i), 0, a.d * g("ez" + i))).slerp(q2.setFromAxisAngle(V(1, 0, 0), -kn), P.grip);
      a.sh.quaternion.slerp(want, P.grip); spread(a.e, bend);
    }); }
    pel.updateMatrix(); m4.copy(pel.matrix).invert();
    legs.forEach((l, i) => {
      const F = P.feet && P.feet[i]; if (F) L.set(F.x, HIP - THIGH - SHIN + F.y, F.z).applyMatrix4(m4); else L.set(g("fx" + i), HIP - THIGH - SHIN + g("fy" + i), g("fz" + i)).applyMatrix4(m4); L.x -= l.hx; let len = L.length(); const far = (THIGH + SHIN) * 0.998; if (len > far) { L.multiplyScalar(far / len); len = far; } len = Math.max(0.16, len);
      const kn = PI - Math.acos(clamp((THIGH * THIGH + SHIN * SHIN - len * len) / (2 * THIGH * SHIN), -1, 1)), al = Math.acos(clamp((THIGH * THIGH + len * len - SHIN * SHIN) / (2 * THIGH * len), -1, 1));
      l.th.quaternion.setFromUnitVectors(V(0, -1, 0), L.normalize()).multiply(q2.setFromAxisAngle(V(1, 0, 0), -al)); const kq = Q().setFromAxisAngle(V(1, 0, 0), kn); spread(l.kn, kq);
      l.foot.quaternion.copy(pel.quaternion).multiply(l.th.quaternion).multiply(kq).invert().multiply(q2.setFromEuler(F ? E(F.pitch, F.yaw, 0, "YXZ") : E(g("fp" + i), l.d * 0.16, 0)));
    });
  }
  P.rest(); P.snap(); pose(); return P;
}

export { V, clamp, mix, ease, HIP, THIGH, SHIN };
