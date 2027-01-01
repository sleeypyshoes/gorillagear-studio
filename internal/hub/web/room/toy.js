// A mannequin as a toy: it hangs and swings when you carry it, lands with a squash, skids, trips, gets dizzy,
import * as C from "./crew.js";
// and fidgets when left alone. Every joint is on a spring, so the moves only say where to aim.
import * as THREE from "./vendor/three.module.min.js";
import { V, clamp, mix, ease, HIP } from "./mover.js";
const SWING = 0.22;   // how much a carried one swings: 1 is a real pendulum, which Suhail found hard to control
const { sin, cos, PI, abs, hypot, min, max } = Math, G = 15, LIFT = 0.42, NECK = 1.42, ROPE = 0.7, E = new THREE.Euler(), off = V();
export const SPEED = 0.95;   // Suhail, 31 Dec: "slow them down a touch, maybe like 5%"
let seed = 11; export const rnd = () => { seed = (seed + 0x6D2B79F5) | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
const both = (f) => { f(0); f(1); };
const arm = (D, i, sx, sz, ex, ez = 0, wx = 0, sy = 0) => { D["sx" + i].to = sx; D["sz" + i].to = sz; D["ex" + i].to = ex; D["ez" + i].to = ez; D["wx" + i].to = wx; D["sy" + i].to = sy; };
const once = (p, n, f) => { if (!p.done.has(n)) { p.done.add(n); f(); } };
const wrap = (a) => a - 2 * PI * Math.round(a / (2 * PI));
const local = (p, x, z) => { const c = cos(p.yaw), s = sin(p.yaw); return [x * c - z * s, x * s + z * c]; };

// ---- things it does by itself when left alone, and the Easter eggs. [name on the button, how long, what to aim at]
export const BITS = {
  look: ["Look about", 2.3, (p, t, D) => { const a = t < 0.85 ? 1 : t < 1.75 ? -1 : 0; D.hy.to = a * 0.7; D.ctwist.to = a * 0.5; D.twist.to = a * 0.16; D.px.to = -a * 0.06; D.croll.to = a * 0.16; D.hz.to = a * 0.1; D.clean.to = abs(a) * 0.1; both((i) => { if (a) arm(D, i, 0.1, 0.3, -0.35); }); D.hx.to = t > 1.75 && t < 2.0 ? 0.14 : 0; D.py.to += t < 1.75 ? 0.012 : 0; }],
  stretch: ["Big stretch", 2.7, (p, t, D) => {
    if (t < 0.26) { D.py.to = -0.09; D.st.to = 0.94; both((i) => arm(D, i, 0.35, 0.2, -0.7)); }
    else if (t < 1.85) { const q = sin(t * 38) * 0.025; D.st.to = 1.08; D.py.to = 0.03; D.hx.to = -0.38; D.clean.to = -0.14; both((i) => { arm(D, i, -0.12, 2.72 + q, 0, 0.16); D["fp" + i].to = 0.42; }); }
    else once(p, "sag", () => { D.st.v -= 2.6; D.py.v -= 0.5; D.hx.v += 3; }); }],
  scratch: ["Scratch head", 2.2, (p, t, D) => { const i = p.hand; if (t < 1.75) { arm(D, i, -0.1, 2.5, 0, 2.0 + sin(t * 31) * 0.13); D.hz.to = (i ? -1 : 1) * 0.22; D.hx.to = 0.1; D.croll.to = (i ? -1 : 1) * 0.07; } }],
  foot: ["Tap a foot", 3, (p, t, D) => { if (t < 2.6) { both((i) => arm(D, i, 0.42, 0.62, -0.5, -1.5)); const k = max(0, sin(t * 15)); D.fz1.to = 0.1; D.fx1.to += 0.03; D.fp1.to = -0.5 * k; D.px.to = -0.04; D.roll.to = -0.07; D.croll.to = 0.1; D.hz.to = 0.14; D.hy.to = 0.25; } }],
  sneeze: ["Sneeze", 2.5, (p, t, D) => {
    if (t < 0.45) { D.hx.to = -0.25; D.clean.to = -0.1; D.st.to = 1.03; both((i) => arm(D, i, -0.3, 0.3, -1.2)); }
    else if (t < 0.6) { D.hx.to = -0.1; D.clean.to = -0.04; }
    else if (t < 1.0) { D.hx.to = -0.55; D.clean.to = -0.22; D.st.to = 1.07; D.py.to = 0.015; both((i) => arm(D, i, -0.4, 0.45, -1.4)); }
    else if (t < 1.65) { once(p, "choo", () => { D.st.v -= 4.5; D.hx.v += 15; D.clean.v += 7; D.haty.v += 3.4; D.py.v -= 1.2; both((i) => { D["sz" + i].v += 5; }); }); D.hx.to = 0.6; D.clean.to = 0.5; D.py.to = -0.12; both((i) => arm(D, i, 0.7, 0.5, -0.3)); }
    else if (t > 1.95 && t < 2.3) D.hy.to = sin((t - 1.95) * 28) * 0.3; }],
  hop: ["Little hops", 1.8, (p, t, D) => { const up = (n, at) => { if (t > at - 0.16 && t < at) { D.py.to = -0.1; D.st.to = 0.94; } if (t >= at) once(p, n, () => { p.P.vy = 1.9; D.st.v += 2.4; }); }; up("a", 0.2); up("b", 0.82); if (p.P.y > 0.002) both((i) => { arm(D, i, 0, 0.75, -0.2); D["fp" + i].to = 0.6; D["fy" + i].to = 0.03; }); }],
  wave: ["Wave", 2.4, (p, t, D) => { if (t < 0.18) { D.py.to = -0.07; D.st.to = 0.94; } else if (t < 1.95) { const w = sin((t - 0.18) * 17); D.st.to = 1.03; arm(D, 1, 0, 2.35 + w * 0.1, 0, 0.55 + w * 0.5); D.croll.to = 0.12 - w * 0.03; D.roll.to = -0.05; D.px.to = 0.03; D.hz.to = -0.18 + w * 0.03; D.hy.to = 0.1; } }],
  // Easter eggs
  pose: ["Yoga pose", 5.5, (p, t, D) => { const [a, n] = [[0.3, 3.4], [4.3, 5.4], [10.3, 5.4]][p.poseN || 0]; mat(p, true); if (t < 5) { const c = p.clock; p.clock = a + n * t / 5 + (p.hand ? 24 : 0); yoga(p, D); p.clock = c; } else mat(p, false); }],
  eat: ["Have a slice", 5, (p, t, D) => { const z = pizza(p); CARRY.pizza(D, p); const open = ease(clamp(t / 0.5)) * (1 - ease(clamp((t - 4.0) / 0.6))); if (z) { z.lid.rotation.x = 1.25 * open; z.slice.visible = t > 1.0 && t < 3.15; z.slice.scale.setScalar(t > 1.7 ? 0.72 : 1); }
    const reach = t < 2 ? ease(clamp((t - 0.5) / 0.5)) * (1 - ease(clamp((t - 1.1) / 0.45))) : ease(clamp((t - 2.7) / 0.4)) * (1 - ease(clamp((t - 3.35) / 0.4))), eat = ease(clamp((t - 1.1) / 0.45)) * (1 - ease(clamp((t - 2.6) / 0.4)));
    if (reach > 0.01) arm(D, 0, -0.95, -0.25, -1.0, 0.3, 0.6); if (eat > 0.01) { arm(D, 0, -1.75, 0.05, -2.35, 0, 0); D.hx.to = 0.12 + (t > 1.6 ? sin(t * 13) * 0.1 : 0); if (t > 1.55 && t < 1.67) D.hx.v += 3; } if (t > 3.9 && t < 4.4) { D.hx.to = -0.15; D.st.to = 1.03; } }],
  use: ["Use what they hold", 3, (p, t, D) => { carry(p, D); USE[p.P.spec.hold]?.(p, t, D); }],
  dance: ["Dance", 5.2, (p, t, D) => { const f = t * PI * 2 * 1.4, b = abs(sin(f)), side = Math.sign(sin(f)) || 1, big = t > 2.6; D.py.to = -0.1 + b * 0.09; D.st.to = 0.94 + b * 0.1; D.px.to = side * 0.055; D.roll.to = side * -0.13; D.croll.to = side * 0.17; D.hz.to = side * -0.2; D.hx.to = b * 0.12 - 0.05; D.twist.to = big ? side * 0.3 : 0; both((i) => { const on = side === (i ? 1 : -1); if (big) arm(D, i, on ? -0.2 : 0.1, on ? 2.5 : 0.75, on ? 0 : -1.3, 0.2); else arm(D, i, -0.45, 0.6 + (on ? 0.45 : 0), -1.7 + (on ? 0.35 : 0), 0.2, b * 0.3); D["fy" + i].to = on ? 0 : 0.055 * b; D["fp" + i].to = on ? 0 : 0.45; }); }],
  startle: ["Jump", 1.2, (p, t, D) => { if (t < 0.09) { D.py.to = -0.1; D.st.to = 0.92; } else { once(p, "eek", () => { p.P.vy = 2.3; D.st.v += 3; D.hx.v -= 5; }); if (p.P.y > 0.002) both((i) => { arm(D, i, -0.2, 1.7, -0.3); D["fy" + i].to = 0.1; D["fx" + i].to += (i ? 1 : -1) * 0.07; D["fp" + i].to = 0.6; }); else if (t > 0.5) { { const a = t < 0.85 ? 1 : -1; D.hy.to = a * 0.7; D.ctwist.to = a * 0.45; D.px.to = -a * 0.04; } both((i) => arm(D, i, -0.3, 0.5, -1.5)); } } }],
  nod: ["Nod off", 6.2, (p, t, D) => {
    if (t < 3.9) { const k = ease(t / 2.6), dip = max(0, sin(t * 2.2)) * 0.12 * k, go = ease((t - 3.1) / 0.8); D.hx.to = 0.42 * k + dip; D.clean.to = 0.16 * k + dip * 0.4; D.py.to = -0.03 * k; D.st.to = 1 - 0.02 * k + sin(t * 1.5) * 0.012; D.tip.to = 0.05 * k + 0.2 * go; D.hz.to = 0.16 * k; both((i) => arm(D, i, 0.14 * k, 0.1, -0.1)); }
    else { once(p, "jolt", () => { p.P.vy = 1.3; D.st.v += 3.4; D.hx.v -= 10; D.tip.v -= 2; D.haty.v += 1.5; both((i) => { D["sz" + i].v += 9; }); }); if (t < 4.35) both((i) => arm(D, i, -0.2, 1.3, -0.4)); else if (t < 5.6) { const a = (t - 4.35) % 0.6 < 0.3 ? 1 : -1; D.hy.to = a * 0.85; D.ctwist.to = a * 0.5; D.py.to = -0.04; both((i) => arm(D, i, 0.1, 0.25, -0.5)); } } }],
  dizzy: ["Dizzy", 3.4, (p, t, D) => {
    const k = 1 - ease((t - 2.3) / 0.6), f = t * 7.5; D.px.to = sin(f) * 0.055 * k; D.pz.to = cos(f) * 0.04 * k; D.roll.to = sin(f) * 0.13 * k; D.lean.to = cos(f) * 0.1 * k; D.croll.to = sin(f - 0.8) * 0.17 * k; D.clean.to = cos(f - 0.8) * 0.15 * k; D.hz.to = sin(f - 1.6) * 0.42 * k; D.hx.to = cos(f - 1.6) * 0.36 * k;
    both((i) => { arm(D, i, sin(f + i * PI) * 0.3 * k, 0.4 + 0.25 * k, -0.2); D["fz" + i].to = sin(f * 0.5 + i * PI) * 0.1 * k; D["fy" + i].to = max(0, sin(f * 0.5 + i * PI + 1.2)) * 0.05 * k; }); if (t > 2.9 && t < 3.3) D.hy.to = sin((t - 2.9) * 32) * 0.35; }],
  trip: ["Trip", 3.3, (p, t, D) => {
    const [lx, lz] = p.dir; if (t < 1.9) { D.tip.to = lz * PI / 2; D.tipz.to = -lx * PI / 2; const down = clamp(hypot(D.tip.x, D.tipz.x) / (PI / 2)); p.P.y += (0.105 * down - p.P.y) * 0.3; both((i) => arm(D, i, -0.3, 1.5, -0.2));
      if (down > 0.87) once(p, "thud", () => { for (const n of ["tip", "tipz"]) { D[n].v *= -0.35; D[n].w = 15; D[n].z = 0.42; } D.st.v -= 1.2; D.haty.v += 2.6; D.hx.v += 6; both((i) => { D["fy" + i].v += 2.6; D["sz" + i].v += 5; }); });
      if (t > 1.2) D.hx.to = 0.35; }
    else { once(p, "up", () => { for (const n of ["tip", "tipz"]) { D[n].w = 8; D[n].z = 0.3; } D.st.v += 2; }); p.P.y *= 0.8; if (hypot(D.tip.x, D.tipz.x) > 0.35) { D.py.to = -0.12; both((i) => arm(D, i, -1.3, 0.3, -0.2)); } else if (t > 2.75) { D.hz.to = sin((t - 2.75) * 26) * 0.25; D.hy.to = sin((t - 2.75) * 26) * 0.2; } } }],
};
export const IDLES = ["look", "stretch", "scratch", "foot", "sneeze", "hop", "wave"];

let ids = 0;
export function toy(P, at) {
  const D = P.D, p = { P, x: at.x, z: at.z, yaw: at.yaw, hv: V(), held: false, dropped: false, mode: "stand", t: 0, clock: at.x * 3, quiet: 0, gap: 1.2 + rnd() * 2, side: 1, shiftAt: 1, hand: 1, last: "", shake: 0, id: ++ids, wall: 1.75, zlo: -1.4, zhi: 1.05, seat: null, own: {}, ox: 0, oz: 0, tw: 0, landIn: 0, job: "", scene: { seats: [], cams: [], lights: [], people: [] }, time: 0, face: at.yaw, since: 9, bump: 0, pokes: [], done: new Set(), dir: [0, 1], ang: { x: 0, z: 0, vx: 0, vz: 0 }, g: { p: V(), v: V(), to: V() } };
  for (const n in D) if (!/^(st|by|bz|hat)/.test(n)) D[n].w *= 1.22;      // snappier than life
  const legs = (w, z) => both((i) => { for (const a of ["fx", "fy", "fz"]) { D[a + i].w = w; D[a + i].z = z; } });
  const tips = () => { for (const n of ["tip", "tipz"]) { D[n].w = 11; D[n].z = 0.28; } };
  p.set = (m) => { if (m === "use" && P.spec.hold === "pizza") m = "eat"; if (m === "use" && P.spec.hold === "mat") { m = "pose"; p.poseN = ((p.poseN ?? -1) + 1) % 3; } p.mode = m; p.t = 0; p.done = new Set(); if (m !== "trip") tips(); if (m !== "stand") p.last = m; };
  p.grab = () => { if (p.seat) { p.seat.by = null; p.seat = null; } p.held = true; p.way = 0; p.dropped = false; p.set("stand"); p.quiet = 0; p.shake = 0; p.hv.set(0, 0, 0); p.ang = { x: D.tip.x, z: D.tipz.x, vx: 0, vz: 0 }; p.g.p.set(p.x, P.y + NECK, p.z); p.g.to.copy(p.g.p).setY(LIFT + NECK); p.g.v.set(0, 0, 0); D.st.v += 2.4; legs(12, 0.3); P.vy = 0; };
  p.drop = () => { if (!p.held) return; p.held = false; p.dropped = true; p.t = 0; P.vy = clamp(p.g.v.y, -1, 1.2); { const sp = hypot(p.g.v.x, p.g.v.z), keep = sp < 1.6 ? 0 : 0.6; p.land = sp < 1.6 ? [p.g.p.x, p.g.p.z] : null; p.hv.set(p.g.v.x, 0, p.g.v.z).multiplyScalar(keep).clampLength(0, 2.8); } D.tip.v = p.ang.vx; D.tipz.v = p.ang.vz; tips(); };
  // In a room that moves its people itself (p.driven): the room says where it is, whether it is in the hand, on a seat or knocked down.
  p.release = () => { if (!p.held) return; p.held = false; p.dropped = false; P.y = 0; P.vy = 0; p.landIn = 0.14; D.tip.v = p.ang.vx; D.tipz.v = p.ang.vz; tips(); legs(26, 0.6); p.set("stand"); };
  p.feed = (o, dt) => { p.x = o.x; p.z = o.z; p.yaw = o.yaw; if (p.lx === undefined) { p.lx = p.x; p.lz = p.z; } p.down = !!o.down; p.act = o.seat == null ? o.act || null : null; p.seatAct = o.seat != null ? o.act || null : null; if (o.held && !p.held) p.grab(); else if (!o.held && p.held) p.release();
    const was = p.seat; if (o.seat != null && !o.held) { p.seat = p.own; Object.assign(p.own, { x: p.x, z: p.z, yaw: p.yaw, y: o.seat, desk: !!o.desk, act: p.seatAct }); if (!was) { p.set("stand"); legs(26, 0.6); } } else { if (was && !o.held) { D.st.v += 2; p.set("stand"); } p.seat = null; }
    p.tick(dt); p.lx = p.x; p.lz = p.z; };
  p.poke = (now) => { if (p.held || p.dropped || p.mode === "trip") return; if (p.seat) { D.st.v += 2.6; D.hx.v -= 5; both((i) => { D["sz" + i].v += 8; D["fy" + i].v += 2; }); return; } p.quiet = 0; p.pokes = p.pokes.filter((t) => now - t < 1.3); p.pokes.push(now); if (p.pokes.length >= 3) { p.pokes = []; p.set("dance"); } else if (p.mode !== "dance") p.set("startle"); };

  p.tick = (dt) => {
    dt = Math.max(dt * SPEED || 0, 0.0001); P.rest(); p.time += dt; p.t += dt; p.clock += dt; p.quiet += dt; p.since += dt; p.bump -= dt; floaty(p, dt);
    if (p.held) {
      // The hand that holds it follows the pointer on a spring; the body hangs from the hand like a pendulum.
      const g = p.g, v0 = g.v.clone(), m = Math.ceil(dt / 0.006), hh = dt / m; if (p.driven) { off.set((p.x - p.lx) / dt, 0, (p.z - p.lz) / dt).clampLength(0, 8); g.v.lerp(off, min(1, dt * 14)); } else for (let j = 0; j < m; j++) { off.copy(g.to).sub(g.p).multiplyScalar(30 * 30).addScaledVector(g.v, -2 * 30); g.v.addScaledVector(off, hh); g.p.addScaledVector(g.v, hh); } const a = g.v.clone().sub(v0).divideScalar(dt);
      const [ax, az] = local(p, a.x, a.z), A = p.ang, n = 4, h = dt / n;
      for (let j = 0; j < n; j++) { A.vz += (-ax * SWING / ROPE - G / ROPE * sin(A.z)) * h; A.vx += (az * SWING / ROPE - G / ROPE * sin(A.x)) * h; A.vz *= Math.exp(-6 * h); A.vx *= Math.exp(-6 * h); A.z = clamp(A.z + A.vz * h, -0.4, 0.4); A.x = clamp(A.x + A.vx * h, -0.4, 0.4); }
      { const sg = abs(g.v.x) > 1.1 ? Math.sign(g.v.x) : 0; p.shake *= Math.exp(-dt * 0.6); if (sg && sg !== p.way) { if (p.way) p.shake += 1; p.way = sg; } }   // a shake is the hand going back and forth, not one quick carry
      for (const [n2, v] of [["tip", A.x], ["tipz", A.z]]) { D[n2].x = D[n2].to = v; D[n2].v = 0; }
      E.set(A.x, 0, A.z); off.set(0, NECK, 0).applyEuler(E); const c = cos(p.yaw), s = sin(p.yaw); if (p.driven) { p.ox = -off.x; p.oz = -off.z; P.y = NECK - off.y; } else { p.x = g.p.x - (off.x * c + off.z * s); p.z = g.p.z - (-off.x * s + off.z * c); P.y = g.p.y - off.y; }
      const scr = max(0, 1 - p.t / 0.65); D.py.to = 0.015; D.st.to = 1.05 + clamp(a.y * 0.004, -0.06, 0.06); D.hx.to = 0.22 - scr * 0.55; D.hy.to = clamp(A.vz * 0.2, -0.6, 0.6); D.hz.to = clamp(-A.z * 0.5, -0.4, 0.4);
      both((i) => { const ph = sin(p.t * 27 + i * PI); D["fz" + i].to = A.vx * 0.07 + ph * 0.17 * scr; D["fx" + i].to += -A.vz * 0.07; D["fy" + i].to = 0.03 + max(0, ph) * 0.1 * scr; D["fp" + i].to = 0.7; arm(D, i, -A.vx * 0.25 + ph * 0.5 * scr - 0.3 * scr, 0.42 + abs(A.vz) * 0.18 + scr * 0.7 + clamp(-g.v.y * 0.5, 0, 1.2), -0.25 - scr * 0.5); });
    } else {
      const air = P.y > 0 && p.mode !== "trip" || P.vy > 0, s = hypot(p.hv.x, p.hv.z), [lx, lz] = s > 0.001 ? local(p, p.hv.x / s, p.hv.z / s) : [0, 0];
      stand(p, D, dt); for (const k of ["cams", "lights"]) for (const c of p.scene[k]) if (c.by === p) c.by = null;
      if (p.driven) { p.face = p.yaw; const k = Math.exp(-dt * 14); p.ox *= k; p.oz *= k; if (p.landIn > 0 && (p.landIn -= dt) <= 0) { p.since = 0; D.st.v -= 2.3; D.py.v -= 0.85; D.haty.v += 0.75; D.hx.v += 2; both((i) => { D["sz" + i].v += 2.9; }); if (p.shake > 3.2) p.set("dizzy"); p.shake = 0; p.gap = 1.4; p.quiet = 0; } }
      const free = !p.dropped && !air && p.mode === "stand" && s < 0.3 && !p.seat && !p.down && !(p.landIn > 0), mate = p.seat ? friend(p) : null, op = free && !p.act ? behind(p) : null, cam0 = !op && (free || p.seat) ? lens(p) : null, spot = p.seat ? (p.seat.act ? p.seat : null) : free ? (p.act ? { kind: p.act, yaw: p.yaw, x: p.x, z: p.z } : spotOf(p)) : null, cam = spot ? null : cam0, lamp = free && !op && !cam && !spot ? near(p) : null, k6 = p.driven ? 0 : 1 - Math.exp(-dt * 6);
      if (op) { op.by = p; p.face = op.yaw; p.x += (op.x - sin(op.yaw) * 0.52 - p.x) * k6; p.z += (op.z - cos(op.yaw) * 0.52 - p.z) * k6; }
      else if (lamp) { lamp.by = p; const dx = p.x - lamp.x, dz = p.z - lamp.z, d = hypot(dx, dz) || 1; p.face = Math.atan2(-dx, -dz); p.x += (lamp.x + dx / d * 0.47 - p.x) * k6; p.z += (lamp.z + dz / d * 0.47 - p.z) * k6; }
      else if (spot && !p.seat) { p.face = spot.yaw; if (!p.act) { p.x += (spot.x - p.x) * k6; p.z += (spot.z - p.z) * k6; } }
      else if (cam && free) p.face = Math.atan2(cam.x - p.x, cam.z - p.z);
      prop(p, spot ? (p.seat ? spot.act : spot.kind) : ""); p.job = spot ? (p.seat ? spot.act : spot.kind) : p.seat ? (p.seat.desk ? "type" : mate ? "chat" : cam ? "present" : "sit") : op ? "film" : cam ? "present" : lamp ? "light" : "";
      if (p.driven) p.tw += (clamp(wrap(p.face - p.yaw), -0.9, 0.9) - p.tw) * min(1, dt * 6); else if (!air || p.seat) p.yaw += wrap(p.face - p.yaw) * (1 - Math.exp(-dt * 7));
      if (p.seat) { seated(p, D, dt); if (spot && ACTS[spot.act]) ACTS[spot.act](p, D, spot); else if (p.seat.desk) type(p, D); else if (mate) chat(p, D, mate); else if (cam) present(p, D, true); else { alone(p, D); carry(p, D); } }
      else if (p.down) { both((i) => arm(D, i, -0.3, 1.5, -0.2)); D.hx.to = 0.3; p.quiet = 0; }
      else if (p.dropped || p.landIn > 0) { both((i) => { arm(D, i, -0.2, 2.3, -0.2, 0.15); D["fy" + i].to = 0.07; D["fp" + i].to = 0.6; }); D.st.to = 1.08; D.hx.to = -0.25; }
      else if (p.mode !== "stand") { BITS[p.mode][2](p, p.t, D); if (p.t > BITS[p.mode][1]) { p.set("stand"); p.gap = 0.9 + rnd() * 1.5; } }
      else if (spot && ACTS[spot.kind]) { ACTS[spot.kind](p, D, spot); p.quiet = 0; p.gap = 1.2; }
      else if (op) { film(p, D, op); p.quiet = 0; p.gap = 1.2; }
      else if (cam) { present(p, D, false); p.quiet = 0; p.gap = 1.2; }
      else if (lamp) { fiddle(p, D, lamp); p.quiet = 0; p.gap = 1.2; }
      else if (p.quiet > 26) { p.quiet = 0; p.set("nod"); }
      else { const hd = carry(p, D); p.gap -= dt; if (p.gap < 0 && p.auto !== false) { let n; do n = IDLES[Math.floor(rnd() * IDLES.length)]; while (n === p.last); if (hd && (USE[P.spec.hold] || P.spec.hold === "mat" || P.spec.hold === "pizza") && p.last !== "use" && p.last !== "pose" && p.last !== "eat" && rnd() < 0.65) n = "use"; p.hand = rnd() < 0.5 ? 0 : 1; p.set(n); } }
      if (air && p.dropped && hypot(p.hv.x, p.hv.z) < 1.2) { const st = p.scene.seats.find((q) => !q.by && hypot(q.x - p.x, q.z - p.z) < 0.45); if (st) { st.by = p; p.seat = st; p.dropped = false; p.set("stand"); p.face = st.yaw; p.hv.set(0, 0, 0); D.py.x += P.y; D.py.v = P.vy; P.y = 0; P.vy = 0; p.t = 0; p.shake = 0; legs(26, 0.6); } }
      if (p.seat) { const k = 1 - Math.exp(-dt * 14); p.x += (p.seat.x - p.x) * k; p.z += (p.seat.z - p.z) * k; }
      else if (air) { P.vy -= G * dt; P.y += P.vy * dt; p.x += p.hv.x * dt; p.z += p.hv.z * dt; if (p.land && p.dropped) { const k = 1 - Math.exp(-dt * 16); p.x += (p.land[0] - p.x) * k; p.z += (p.land[1] - p.z) * k; }
        if (P.y <= 0) { const v = -P.vy; P.y = 0; P.vy = 0; p.since = 0; legs(26, 0.6); D.st.v -= min(6, v * 1.35); D.py.v -= v * 0.5; D.haty.v += v * 0.45; D.hx.v += v * 1.2; both((i) => { D["sz" + i].v += v * 1.7; });
          if (p.dropped) { p.dropped = false; p.quiet = 0; if (s > 1.9) { p.dir = [-lx, -lz]; p.set("trip"); for (const n of ["tip", "tipz"]) { D[n].w = 6; D[n].z = 0.85; } D.tip.v -= lz * 2.4; D.tipz.v += lx * 2.4; both((i) => { D["fy" + i].v += 3; }); } else if (p.shake > 3.2) p.set("dizzy"); else p.set("stand"); p.shake = 0; p.gap = 1.4; } } }
      else if (s > 0.02) {
        // Skidding to a stop: leaning back, arms windmilling, feet pattering.
        const f = max(0, s - (p.mode === "trip" ? 6 : 6.5) * dt) / s; p.hv.multiplyScalar(f); p.x += p.hv.x * dt; p.z += p.hv.z * dt;
        if (p.mode !== "trip") { const k = min(0.5, s * 0.24); D.tip.to = -lz * k; D.tipz.to = lx * k; if (s > 0.45) both((i) => { arm(D, i, sin(p.clock * 24 + i * PI) * 1.5, 0.95, -0.2); D["fy" + i].to = max(0, sin(p.clock * 32 + i * PI)) * 0.07; }); if (s * f <= 0.02) { D.tip.v += lz * 2.6; D.tipz.v -= lx * 2.6; } }
      }
      if (p.driven && abs(p.tw) > 0.01) { D.ctwist.to += p.tw * 0.5; D.twist.to += p.tw * 0.3; D.hy.to += p.tw * 0.3; }
      if (p.since < 0.11 && p.mode !== "trip" && !p.seat) { D.py.to = min(D.py.to, -0.16); D.st.to = min(D.st.to, 0.9); }
    }
    if (!p.held && !p.driven) for (const [k, lo, hi] of [["x", -p.wall, p.wall], ["z", p.zlo, p.zhi]]) if (p[k] < lo || p[k] > hi) { p[k] = clamp(p[k], lo, hi); if (abs(p.hv[k]) > 0.3) { const [lx, lz] = local(p, k === "x" ? Math.sign(p.hv.x) : 0, k === "z" ? Math.sign(p.hv.z) : 0); D.tip.v += lz * 3; D.tipz.v -= lx * 3; D.st.v -= 1.5; D.hx.v -= 4; } p.hv[k] *= -0.45; } if (p.driven) P.root.position.set(p.ox, 0, p.oz); else { P.root.position.set(p.x, 0, p.z); P.root.rotation.y = p.yaw; } P.step(dt);
  };
  return p;
}
// Standing about: breathing, and popping the weight from one hip to the other.
// Holding something: how it is carried, and the little thing each one is for (3 seconds, now and then).
const MOUTH = [-1.02, 0.34, -2.12, 0.42, 0.25], sip = (p, t, D, tip, bob) => { const up = ease(clamp(t / 0.45)) * (1 - ease(clamp((t - 2.3) / 0.5))); arm(D, 1, mix(-0.5, MOUTH[0], up), mix(0.13, MOUTH[1], up), mix(-1.3, MOUTH[2], up), MOUTH[3] * up, MOUTH[4] * up); D.hx.to = up * (tip + (bob ? sin(t * bob) * 0.12 : 0)); D.clean.to = -up * tip * 0.3; };
const CARRY = { pizza: (D, p) => { both((i) => arm(D, i, -0.42, 0.1, -1.32, 0, 0)); const z = pizza(p); if (z && p.mode !== "eat") { z.lid.rotation.x = 0; z.slice.visible = false; } }, trophy: (D, p) => { arm(D, 1, -0.2, 2.85, -0.2, 0.1); arm(D, 0, -0.2, 2.6, -0.5, 0.1); D.croll.to = -0.04; D.hx.to = -0.12; D.wx1.to = sin(p.time * 2.2) * 0.12; }, clip: (D, p) => { arm(D, 1, -0.85, 0.2, -1.75, 0.3, 0.2); const line = (p.time * 0.55) % 1; D.hx.to = 0.36 + Math.floor((p.time * 0.55) % 4) * 0.02; D.hy.to = 0.1 + (line - 0.5) * 0.2; D.clean.to = 0.05; }, umbrella: (D) => arm(D, 1, -0.6, 0.32, -1.4, 0, 0), balloon: (D) => arm(D, 1, -0.6, 0.3, -1.5, 0.1), flag: (D) => arm(D, 1, -0.7, 0.3, -1.5, 0.1), mat: (D) => arm(D, 1, 0.05, 0.3, -0.5), chicken: (D) => arm(D, 1, -0.2, 0.2, -0.6) };
const stick = (p) => p.stick === undefined ? (p.stick = p.P.root.getObjectByName("clapstick") || null) : p.stick;
const mat = (p, down) => { if (p.roll === undefined) { p.roll = p.P.root.getObjectByName("matroll") || null; if (p.roll) { p.flat = new THREE.Mesh(new THREE.BoxGeometry(0.62, 0.012, 1.7), new THREE.MeshLambertMaterial({ color: "#7a5bd6" })); p.flat.position.y = 0.006; p.flat.receiveShadow = true; p.flat.visible = false; p.P.root.add(p.flat); } } if (!p.roll || p.flat.visible === down) return; p.flat.visible = down; p.roll.visible = !down; };
const pizza = (p) => { if (p.pz === undefined) { const lid = p.P.root.getObjectByName("pizzalid"); if (!lid) return (p.pz = null); const h = p.P.inHand(0), slice = new THREE.Mesh(new THREE.CylinderGeometry(0.19, 0.19, 0.04, 3, 1, false, 0, 0.8), new THREE.MeshLambertMaterial({ color: "#ffcf4a" })); slice.geometry.translate(-0.055, 0, -0.13); slice.position.set(0, -0.36, 0.03); slice.rotation.set(0.7, 0.8, 0.5); slice.visible = false; h.add(slice); p.pz = { lid, slice }; } return p.pz; };
const UP = new THREE.Vector3(), Q1 = new THREE.Quaternion(), Q2 = new THREE.Quaternion(), E1 = new THREE.Euler();
// a balloon stays upright whatever the hand does, leans away from a move and bobs
const floaty = (p, dt) => { if (p.cup === undefined) p.cup = p.P.root.getObjectByName("trophy") || null; if (p.cup) { p.cup.parent.getWorldQuaternion(Q1); p.cup.rotation.x = E1.set(0, 0, 0) && UP.set(0, -1, 0).applyQuaternion(Q1).y > 0 ? Math.PI : 0; } if (p.loon === undefined) { p.loon = p.P.root.getObjectByName("balloon") || null; p.bx = p.bz = 0; } const b = p.loon; if (!b) return; const k = min(1, dt * 3); p.bx += ((p.hv ? -p.hv.z : 0) * 0.25 + sin(p.clock * 1.1) * 0.1 - p.bx) * k; p.bz += ((p.hv ? p.hv.x : 0) * 0.25 + sin(p.clock * 0.8 + 1) * 0.12 - p.bz) * k; b.parent.getWorldQuaternion(Q1).invert(); b.quaternion.copy(Q1).multiply(Q2.setFromEuler(E1.set(max(-0.9, min(0.9, p.bx)), 0, max(-0.9, min(0.9, p.bz))))); };
export const carry = (p, D) => { const h = p.P.spec.hold; if (h === "mat" && p.mode !== "pose") mat(p, false); if (h === "clapper" && p.mode !== "use" && stick(p)) p.stick.rotation.z = 0.32; if (!h || h === "none" || h === "boom") return false; (CARRY[h] || ((D) => arm(D, 1, -0.5, 0.13, -1.3)))(D, p); return true; };
const USE = {
  bottle: (p, t, D) => { sip(p, t, D, -0.3, 0); const g = t > 0.6 && t < 2.2 ? sin((t - 0.6) * 9.5) : 0; D.hx.to += g * 0.05; D.st.to = 1 + max(0, g) * 0.035; if (t > 2.6 && t < 2.72) { D.hx.v += 2.5; D.st.v += 0.8; both((i) => { D["sz" + i].v += 3; }); } }, icecream: (p, t, D) => sip(p, t, D, 0.16, 9), banana: (p, t, D) => { sip(p, t, D, 0.1, t > 1 ? 14 : 0); if (t > 0.5 && t < 0.62) D.hx.v += 3; },
  mic: (p, t, D) => { sip(p, t, D, 0.02, 11); arm(D, 0, -0.7, 0.5 + sin(t * 5) * 0.25, -1.0, 0.2, sin(t * 7) * 0.3); D.ctwist.to = sin(t * 2.2) * 0.2; },
  flowers: (p, t, D) => { if (t < 1.5) { sip(p, t * 1.6, D, 0.28); } else { const o = sin(clamp((t - 1.5) / 1.3) * PI); arm(D, 1, -0.5 - o * 0.8, 0.13, -1.3 + o * 0.95, 0, 0); D.clean.to = o * 0.14; D.hz.to = o * 0.16; } },
  camera: (p, t, D) => { const up = ease(clamp(t / 0.4)) * (1 - ease(clamp((t - 2.4) / 0.5))); both((i) => arm(D, i, mix(-0.5, -1.2, up), 0.3, mix(-1.3, -2.05, up), 0.42 * up, 0.2)); D.clean.to = up * 0.16; D.hx.to = up * 0.1; D.py.to -= up * 0.04; if (t > 1.4 && t < 1.5) { D.st.v -= 1.2; D.hx.v += 2; } },
  clapper: (p, t, D) => { const up = ease(clamp(t / 0.35)) * (1 - ease(clamp((t - 2.45) / 0.45))), st = stick(p), snap = (at) => t > at && t < at + 0.09, open = t < 0.45 ? 0.32 : t < 1.0 ? mix(0.32, 0.95, ease((t - 0.45) / 0.4)) : t < 1.12 ? 0 : t < 1.55 ? mix(0, 0.9, ease((t - 1.12) / 0.35)) : t < 2.5 ? 0 : mix(0, 0.32, ease((t - 2.5) / 0.3));
    if (st) st.rotation.z = open; arm(D, 1, -0.5 - up * 0.75, 0.16, -1.3 + up * 0.2, 0.25 * up, 0.1 * up); D.hx.to = up * 0.12; D.hy.to = up * 0.18; D.clean.to = up * 0.06;
    if (snap(1.0) || snap(1.55)) { D.st.v += 0.9; D.wx1.v -= 6; D.ex1.v -= 2.5; D.hx.v -= 1.5; } },
  clip: (p, t, D) => { const on = ease(clamp(t / 0.4)) * (1 - ease(clamp((t - 2.5) / 0.4))), tick = t > 0.7 && t < 1.9 ? sin((t - 0.7) * 15) : 0; arm(D, 0, -0.95 * on, 0.1, -1.75 * on - 0.2, 0.6 * on, 0.3 * on + tick * 0.4); D.hx.to += on * 0.05; if (t > 2.05 && t < 2.5) D.hx.to -= sin((t - 2.05) / 0.45 * PI * 2) * 0.12; },
  brush: (p, t, D) => { const up = ease(clamp(t / 0.4)) * (1 - ease(clamp((t - 2.5) / 0.4))); arm(D, 1, -0.5 - up * 0.75, 0.2 + sin(t * 3) * 0.1 * up, -1.3 + up * 0.35, 0.1, sin(t * 13) * 0.5 * up); D.clean.to = up * 0.1; D.hz.to = up * 0.14; },
  trophy: (p, t, D) => { const up = sin(clamp(t / 3) * PI), hop = up * abs(sin(t * 7)); D.py.to = -0.04 * up + hop * 0.07; D.st.to = 1 + up * 0.05; D.hx.to = -0.12 - 0.2 * up; D.wx1.to = sin(t * 12) * 0.25 * up; both((i) => { D["fy" + i].to = hop * 0.04; }); },
  chicken: (p, t, D) => { const on = t > 0.3 && t < 2.3 ? 1 : 0, w = sin(t * 26) * on; arm(D, 1, -0.2 - on * 0.9, 0.2, -0.6 - on * 0.3 + w * 0.35, 0.1, w * 0.7); D.hx.to = -0.16 * on; D.hy.to = 0.2 * on; D.clean.to = -0.08 * on; D.st.to = 1 + w * 0.012; },
  flag: (p, t, D) => { const up = ease(clamp(t / 0.35)) * (1 - ease(clamp((t - 2.4) / 0.5))), w = sin(t * 7.5); arm(D, 1, mix(-0.7, -0.2, up), mix(0.3, 2.1 + w * 0.42, up), mix(-1.5, -0.2, up), 0.1); D.croll.to = up * (0.08 - w * 0.07); D.px.to = up * w * 0.03; D.hx.to = -0.2 * up; },
  umbrella: (p, t, D) => { const on = sin(clamp(t / 3) * PI); CARRY.umbrella(D); D.wx1.to = sin(t * 5) * 0.2 * on; D.hx.to = -0.34 * on; D.py.to += abs(sin(t * 4.2)) * 0.03 * on; D.ctwist.to = sin(t * 2.1) * 0.25 * on; arm(D, 0, -0.9 * on, 0.5, -0.5 * on - 0.2, 0, -0.6 * on); },
  balloon: (p, t, D) => { const on = sin(clamp(t / 3) * PI), tug = max(0, sin(t * 6)) * on; arm(D, 1, -0.6 + tug * 0.25, 0.3, -1.5 - tug * 0.3, 0.1); D.hx.to = -0.42 * on; D.hy.to = 0.25 * on; D.py.to += tug * 0.015; D.st.to = 1 + on * 0.03; },
};
function stand(p, D, dt) {
  const br = sin(p.clock * 2.4); p.shiftAt -= dt; if (p.shiftAt < 0) { p.shiftAt = 2.2 + rnd() * 2; p.side *= -1; D.py.v -= 0.25; }
  D.py.to = -0.014 + br * 0.007; D.st.to = 1 + br * 0.008; D.px.to = p.side * 0.03; D.roll.to = p.side * 0.06; D.croll.to = -p.side * 0.085; D.hz.to = p.side * 0.05; both((i) => { D["sx" + i].to = 0.05 + br * 0.03; });
}
// Two that touch shove each other apart, like skittles.
export function shove(a, b, dt) {
  const dx = b.x - a.x, dz = b.z - a.z, d = hypot(dx, dz) || 0.001, gap = 0.34; if (d > gap || abs(a.P.y - b.P.y) > 1) return; const nx = dx / d, nz = dz / d, push = (gap - d) * 26 * dt + 0.02;
  if (a.seat && b.seat) return; for (const [p, k] of [[a, -1], [b, 1]]) { if (p.held || p.seat) continue; const m = (k < 0 ? b : a).held ? 7 : 3; p.hv.x += nx * k * push * m; p.hv.z += nz * k * push * m; if (p.bump < 0 && p.mode !== "trip") { p.bump = 0.6; p.quiet = 0; const [lx, lz] = local(p, nx * k, nz * k); p.P.D.tip.v += lz * 2.2; p.P.D.tipz.v -= lx * 2.2; both((i) => { p.P.D["sz" + i].v += 6; }); p.P.D.hx.v -= 3; } }
}

// ---- what it does with what is around it. The room tells each one:
//   spots: [{ x, z, yaw, kind, r }] are places where a standing person does something (kind is a name in ACTS); a seat may carry act the same way.
// p.scene = { seats: [{ x, z, y, yaw, desk }], cams: [{ x, z, yaw }], lights: [{ x, z }], people }. It writes back who is using a thing (by) and small
// numbers the thing can show: cam.pan (radians), light.tilt (radians), seat.keys (0 to 1 as a key goes down).
// Standing just behind a camera: that one works it.
function behind(p) { for (const c of p.scene.cams) { if (c.by && c.by !== p) continue; const dx = p.x - c.x, dz = p.z - c.z, along = dx * sin(c.yaw) + dz * cos(c.yaw), side = dx * cos(c.yaw) - dz * sin(c.yaw); if (along < -0.15 && along > -1.05 && abs(side) < 0.5) return c; } return null; }
// Standing right by a light: that one fiddles with it.
function near(p) { for (const l of p.scene.lights) if ((!l.by || l.by === p) && hypot(p.x - l.x, p.z - l.z) < 0.85) return l; return null; }
// A camera that points at it, near enough to be filming it.
function lens(p) { let best = null, d0 = 3.4; for (const c of p.scene.cams) { const dx = p.x - c.x, dz = p.z - c.z, d = hypot(dx, dz); if (d < d0 && d > 0.3 && abs(wrap(Math.atan2(dx, dz) - c.yaw)) < 0.42) { d0 = d; best = c; } } return best; }
// Somebody else sitting within 3 m: that's a conversation.
function friend(p) { let best = null, d0 = 3; for (const q of p.scene.people) { if (q === p || !q.seat || q.held) continue; const d = hypot(q.x - p.x, q.z - p.z); if (d < d0) { d0 = d; best = q; } } return best; }
function seated(p, D, dt) {
  const low = p.seat.y + 0.075 - HIP, plop = p.t < 0.5; D.py.to = low + sin(p.clock * 2.4) * 0.004; D.pz.to = -0.02; D.lean.to = -0.05; D.clean.to = 0.06; D.px.to = p.side * 0.008; D.roll.to = p.side * 0.02; D.croll.to = -p.side * 0.03; D.tip.to = 0; D.tipz.to = 0;
  both((i) => { D["fz" + i].to = 0.33; D["fy" + i].to = 0; D["fp" + i].to = 0; arm(D, i, -0.62, 0.12, -0.75, -0.12, 0.2); });
  if (plop) once(p, "plop", () => { D.st.v -= 3; D.by.v -= 0.8; D.haty.v += 1.1; D.hx.v += 2.5; both((i) => { D["fy" + i].v += 1.6; D["fz" + i].v += 1.4; D["sz" + i].v += 5; }); });
}
// Sitting by itself: swinging its legs, then looking round.
function alone(p, D) { const t = p.time % 9; if (t < 4.2) both((i) => { const sw = max(0, sin(t * 5.4 + i * PI)); D["fz" + i].to += sw * 0.13; D["fy" + i].to = sw * 0.1; D["fp" + i].to = -sw * 0.7; }); else if (t < 7.4) { const a = t < 5.8 ? 1 : -1; D.ctwist.to = a * 0.5; D.hy.to = a * 0.6; D.croll.to += a * 0.1; D.clean.to = 0.14; } D.hz.to = sin(p.time * 2.6) * 0.1; }
// Hands that talk: a beat every 0.58 s, one hand, the other, then both.
function hands(p, D, big, time) { const b = Math.floor(time / 0.58), k = (time / 0.58) % 1, hit = k < 0.45 ? 1 : 0.35, two = b % 4 === 3, i = b % 4 < 2 ? 1 : 0; if (two) both((j) => arm(D, j, -0.35 * big, 0.5 + hit * 0.25 * big, -1.2, 0.35, 0.3)); else { arm(D, i, -0.55 - hit * 0.35 * big, 0.22, -1.25 + hit * 0.35, -0.1, hit * 0.4); if (big > 0.9 || two) arm(D, 1 - i, 0.1, 0.18, -0.5); } D.py.to -= (1 - hit) * 0.018 * big; D.hz.to = [0.12, 0.08, -0.12, 0][b % 4]; D.clean.to += two ? -0.06 : 0.04; }
// Fake chatting: turned to each other, taking turns of about 4 seconds. One talks with its hands, the other nods and now and then laughs.
function chat(p, D, q) {
  const to = clamp(wrap(Math.atan2(q.x - p.x, q.z - p.z) - p.yaw), -0.9, 0.9), ids = [p.id, q.id].sort(), turn = Math.floor(p.time / 4.1), mine = ids[turn % 2] === p.id, t = p.time % 4.1;
  D.ctwist.to = to * 0.55; D.twist.to = to * 0.12; D.hy.to = to * 0.45; D.clean.to = 0.12; D.lean.to = 0.02;
  if (mine) { hands(p, D, 0.8, p.time); D.ctwist.to += sin(p.time * 1.9) * 0.06; }
  else if (turn % 3 === 2 && t > 2.4 && t < 3.6) { const j = sin((t - 2.4) * 30); D.clean.to = -0.2; D.hx.to = -0.3; D.py.to += j * 0.012; D.st.to = 1 + j * 0.02; both((i) => { D["sz" + i].to = 0.3 + j * 0.05; }); }   // a laugh
  else { const nod = max(0, sin(t * 6.5)) * (t % 2.05 < 1 ? 1 : 0); D.clean.to += nod * 0.09; D.hx.to = nod * 0.3; D.hz.to = to > 0 ? 0.1 : -0.1; }
}
// Fake presenting to a camera: phrases of about 2.3 seconds. Talking hands, a big welcome, pointing at something beside it, a fist pump.
function present(p, D, sat) {
  const n = Math.floor(p.time / 2.32), t = p.time % 2.32, kind = [0, 1, 0, 2, 0, 3][n % 6], side = n % 4 < 2 ? 1 : 0, d = side ? 1 : -1, beat = max(0, sin(t * 10.8));
  if (!sat) { D.px.to = (n % 2 ? 1 : -1) * 0.03; D.roll.to = (n % 2 ? 1 : -1) * 0.05; D.py.to -= beat * 0.012; }
  if (kind === 0) hands(p, D, 1, p.time);
  else if (kind === 1) { const o = t < 1.7 ? 1 : 0; both((i) => arm(D, i, -0.35 * o, 0.12 + 1.2 * o + beat * 0.05, -0.45, 0.1, -0.3 * o)); D.clean.to = -0.1 * o; D.st.to = 1 + 0.03 * o; }
  else if (kind === 2) { if (t < 1.8) { arm(D, side, 0, 1.5 + beat * 0.07, -0.05); arm(D, 1 - side, 0.42, 0.62, -0.5, -1.5); D.croll.to = d * 0.14; D.px.to = -d * 0.035; D.hz.to = -d * 0.14; D.ctwist.to = -d * 0.12; } }
  else if (t < 1.5) { arm(D, side, -0.95 - beat * 0.5, 0.3, -1.9 + beat * 0.5); arm(D, 1 - side, 0.42, 0.62, -0.5, -1.5); D.st.to = 1 + beat * 0.03; D.clean.to = -0.05; }
}

// Working a camera from behind it: eye to the viewfinder, one hand on the handle, panning; a twiddle of the lens; then leaning out for a thumbs up.
function film(p, D, c) {
  const t = p.time % 7.4, pan = sin(p.time * 0.85) * 0.16; D.clean.to = 0.2; D.lean.to = 0.06; D.hx.to = 0.16; D.py.to -= 0.03; c.pan = (c.pan || 0) + (pan - (c.pan || 0)) * 0.2;
  arm(D, 1, -1.05, 0.12, -0.75, 0.2, 0.1); arm(D, 0, -1.2, 0.1, -0.5, 0.3);
  if (t < 3.6) { D.ctwist.to = pan * 0.9; D.twist.to = pan * 0.3; D.sx1.to += pan * 0.4; }
  else if (t < 4.8) { const w = sin(t * 16); D.wx0.to = w * 0.5; D.ex0.to = -0.5 + w * 0.06; D.hz.to = 0.12; D.clean.to = 0.26; }
  else if (t < 6.5) { const k = t < 6.2 ? 1 : 0; D.px.to = -0.1 * k; D.croll.to = 0.2 * k; D.roll.to = 0.07 * k; D.hz.to = -0.18 * k; D.clean.to = 0.08; D.hx.to = 0; if (k) { arm(D, 0, -0.5, 1.45, -1.3, 0.3); D.py.to -= max(0, sin((t - 4.8) * 13)) * 0.012; } }
}
// Fiddling with a light: up on its toes to twist the lamp, a step back to judge it, a tweak lower down, a nod.
function fiddle(p, D, l) {
  const t = p.time % 6.6, i = Math.floor(p.time / 6.6) % 2, w = sin(t * 15); let tilt = l.aim || 0;
  if (t < 2.3) { arm(D, i, -2.25, 0.12, -0.25 + w * 0.05, 0.1, w * 0.6); arm(D, 1 - i, 0.1, 0.2, -0.4); D.py.to += 0.035; D.st.to = 1.04; both((j) => { D["fp" + j].to = 0.35; }); D.hx.to = -0.35; D.clean.to = -0.08; D.croll.to = (i ? -1 : 1) * 0.08; tilt += w * 0.07 + (t > 1.2 ? 0.1 : -0.1); l.aim = (l.aim || 0) + (t > 1.2 ? 0.0012 : -0.0012); }
  else if (t < 4) { const a = t < 3.15 ? 1 : -1; D.clean.to = -0.16; D.lean.to = -0.05; D.hx.to = -0.25; D.hz.to = a * 0.22; D.croll.to = a * 0.07; arm(D, i, -0.5, 0.25, -2.2, 0.45, 0.2); arm(D, 1 - i, 0.42, 0.62, -0.5, -1.5); }
  else if (t < 5.6) { arm(D, 1 - i, -1.35, 0.1, -0.35 + w * 0.05, 0.1, w * 0.5); D.clean.to = 0.2; D.hx.to = 0.15; D.py.to -= 0.03; tilt += w * 0.02; }
  else { const n = max(0, sin((t - 5.6) * 11)); D.hx.to = -0.2 + n * 0.3; D.clean.to = -0.05 + n * 0.06; both((j) => arm(D, j, 0.42, 0.62, -0.5, -1.5)); }
  l.tilt = (l.tilt || 0) + (tilt - (l.tilt || 0)) * 0.3;
}
// Tapping at a computer: bursts of typing, a big press of Enter, sitting back to read it, a go on the mouse.
function type(p, D) {
  const t = p.time % 8.6, st = p.seat; D.clean.to = 0.2; D.lean.to = 0.02; D.hx.to = 0.12; let keys = 0;
  both((i) => arm(D, i, -0.42, 0.1, -1.18, -0.2, 0.1));
  if (t < 4.4) { const burst = sin(t * 2.9) > -0.55 ? 1 : 0; both((i) => { const k = max(0, sin(t * 31 + i * PI + sin(t * 7) * 0.8)) * burst; D["ex" + i].to = -1.26 + k * 0.17; D["wx" + i].to = 0.1 + k * 0.5; keys = max(keys, k); }); D.hz.to = sin(t * 2.9) * 0.05; D.py.to -= keys * 0.004; }
  else if (t < 5) { if (t < 4.75) { arm(D, 1, -0.9, 0.25, -1.5, -0.1, -0.3); D.clean.to = 0.12; } else { once(p, "enter" + Math.floor(p.time / 8.6), () => { D.st.v -= 1.2; D.hx.v += 3; D.haty.v += 0.8; }); keys = 1; } }
  else if (t < 6.6) { D.clean.to = -0.14; D.lean.to = -0.08; D.hx.to = -0.1; D.hz.to = t < 5.8 ? 0.14 : -0.14; arm(D, 1, -0.5, 0.25, -2.2, 0.45, 0.2); arm(D, 0, 0.05, 0.16, -0.9, 0.5); }
  else { const a = (t - 6.6) * 5; arm(D, 1, -0.5 + sin(a) * 0.07, 0.42 + cos(a) * 0.06, -1.05, -0.1, 0.1); D.hy.to = -0.15; D.croll.to = -0.05; if (t > 8.1 && t < 8.3) keys = 1; }
  st.keys = keys;
}

// ---- things to do at a spot: a yoga mat, a workout mat, a guitar, keyboard, drums or microphone, in a crowd, at a hob, a workbench, a games desk, a mirror.
function spotOf(p) { let best = null, d0 = 9; for (const q of p.scene.spots || []) { const d = hypot(p.x - q.x, p.z - q.z); if (d < (q.r || 0.6) && d < d0) { d0 = d; best = q; } } return best; }
const feet = (D, wide, deep = 0) => both((i) => { D["fx" + i].to = (i ? 1 : -1) * wide; D["fz" + i].to = (i ? 1 : -1) * deep; });
const pulse = (t, bpm) => { const k = (t * bpm / 60) % 1; return [Math.floor(t * bpm / 60), k, Math.exp(-k * 5)]; };   // which beat, how far through it, a kick that fades
const offset = (p) => ((p.id || 0) * 0.37) % 1;
function yoga(p, D) {
  const t = p.clock % 24, br = sin(p.clock * 1.6) * 0.5 + 0.5;
  if (t < 4) { both((i) => arm(D, i, 0, 2.5, -0.12 - br * 0.05, 0, 0)); D.st.to = 1.035 + br * 0.012; D.hx.to = -0.28; D.clean.to = -0.08; both((i) => { D["fp" + i].to = 0.18; }); D.py.to += 0.015; }
  else if (t < 10) { const i = Math.floor(p.clock / 24) % 2, d = i ? 1 : -1, wob = sin(p.clock * 3.1) * sin(p.clock * 1.3); both((j) => arm(D, j, -0.1, 2.42, -0.5, 0.25)); D["fy" + i].to = 0.4; D["fx" + i].to = -d * 0.07; D["fz" + i].to = 0.05; D["fp" + i].to = 0.9; D.px.to = -d * 0.05 + wob * 0.018; D.roll.to = -d * 0.04 + wob * 0.05; D.croll.to = d * 0.03 - wob * 0.07; D.st.to = 1.02; if (t > 7.6 && t < 8.1) { D.roll.to += d * 0.16; both((j) => { D["sz" + j].to = 1.5 + (j === i ? 0.5 : -0.4); }); } }
  else if (t < 16) { const d = Math.floor(p.clock / 24) % 2 ? 1 : -1; feet(D, 0.34); D.py.to = -0.15 - br * 0.015; D.px.to = d * 0.09; both((i) => arm(D, i, 0, 1.52, -0.04)); D.hy.to = d * 0.7; D.ctwist.to = d * 0.08; D.st.to = 1.01; }
  else if (t < 21.5) { const k = t < 17 ? (t - 16) : 1; D.clean.to = 1.3 * k; D.lean.to = 0.32 * k; D.pz.to = -0.09 * k; D.hx.to = 0.55 * k; both((i) => arm(D, i, -0.55 * k, 0.08, -0.06 - br * 0.05, 0, 0.2)); D.py.to -= 0.02 + br * 0.012; }
  else { both((i) => arm(D, i, -1.35, 0.18, -2.25, 0.45, 0.2)); D.hx.to = 0.3; D.st.to = 1 + br * 0.015; }
}
function workout(p, D) {
  const t = p.time % 15;
  if (t < 5.4) { const k = (t / 1.8) % 1, down = k < 0.55 ? sin(k / 0.55 * PI / 2) : max(0, 1 - (k - 0.55) / 0.2); feet(D, 0.17); D.py.to = -0.03 - down * 0.3; D.pz.to = -down * 0.11; D.lean.to = down * 0.2; D.clean.to = down * 0.28; D.hx.to = -down * 0.3; both((i) => arm(D, i, -0.25 - down * 1.25, 0.14, -0.15)); if (k > 0.56 && k < 0.66) { D.st.to = 1.06; } }
  else if (t < 10.2) { const [n, k] = pulse(t - 5.4, 150), out = n % 2 === 0, hop = sin(k * PI); D.py.to = -0.05 + hop * 0.1; D.st.to = 0.97 + hop * 0.07; feet(D, out ? 0.3 : 0.07); both((i) => { D["fy" + i].to = hop * 0.07; D["fp" + i].to = hop * 0.5; D["fx" + i].w = 34; arm(D, i, 0, out ? 2.45 : 0.16, -0.1); D["sz" + i].w = 30; }); D.hx.to = -0.1; }
  else if (t < 13.2) { const d = t < 11.7 ? 1 : -1, i = d > 0 ? 0 : 1; feet(D, 0.2); arm(D, i, 0, 2.6, -0.2, 0.2); arm(D, 1 - i, 0.42, 0.62, -0.5, -1.5); D.croll.to = d * 0.3; D.roll.to = d * 0.1; D.px.to = -d * 0.05; D.hz.to = d * 0.2; }
  else { const pant = sin(p.clock * 9); D.clean.to = 0.5; D.lean.to = 0.12; D.hx.to = 0.3; D.py.to = -0.08 + pant * 0.012; D.st.to = 1 + pant * 0.02; both((i) => arm(D, i, -0.75, 0.3, -0.6, 0.25)); feet(D, 0.16); }
}
function groove(p, D, bpm, big = 1) { const [n, k, kick] = pulse(p.time + offset(p), bpm), side = n % 2 ? 1 : -1; D.py.to += -0.016 - kick * 0.045 * big; D.st.to = 1 - kick * 0.03 * big; D.hx.to = 0.02 + kick * 0.2 * big; D.px.to = side * 0.022 * big; D.roll.to = side * 0.04 * big; D.croll.to = -side * 0.05 * big; return [n, k, kick, side]; }
function guitar(p, D) {
  const [n, k, kick] = groove(p, D, 116), strum = sin(k * PI * 2) * (n % 4 === 3 ? 1.5 : 1), solo = p.time % 13 > 9.5;
  arm(D, 0, -0.3, 0.9, -1.75 + sin(p.time * 3.1) * 0.1, 0.25, 0.5 + sin(p.time * 9) * 0.25); arm(D, 1, -0.12, 0.34, -1.45 + strum * 0.22, -0.75, strum * 0.5);
  D["fy1"].to = kick * 0.035; D["fp1"].to = kick * 0.35;
  if (solo) { D.clean.to = -0.3; D.lean.to = -0.12; D.hx.to = -0.4; D.py.to -= 0.06; feet(D, 0.22); D["ex1"].to = -1.55 + sin(p.time * 26) * 0.18; D["sx0"].to = -0.7; }
}
function keys(p, D) {
  const [n, k, kick, side] = groove(p, D, 104, 0.8); D.clean.to = 0.16; both((i) => { const hit = max(0, sin((p.time * 104 / 60 * 2 + i * 0.5) * PI * 2 + sin(p.time * 1.7))); arm(D, i, -0.5, 0.16 + (i === (n % 8 < 4 ? 1 : 0) ? 0.22 : 0), -1.05 - hit * 0.14, -0.1, 0.1 + hit * 0.45); });
  if (p.time % 11 > 9.2) { arm(D, 1, -0.6, 1.1, -0.4, 0.2); D.croll.to = 0.12; D.hx.to = -0.25; }
}
function drums(p, D) {
  const [n, k, kick] = groove(p, D, 124, 0.7), fill = n % 16 > 12; D.clean.to = 0.1;
  both((i) => { const mine = fill ? (Math.floor(k * 4) + i) % 2 === 0 : n % 2 === i, kk = fill ? (k * 4) % 1 : k, up = mine ? max(0, 1 - kk * 3.2) : 0.25; arm(D, i, -0.75 - up * 0.6, 0.3 + (fill ? sin(p.time * 5 + i * 2) * 0.3 : i * 0.12), -1.25 + up * 0.5, -0.15, 0.3 - up * 1.1); if (mine && kk < 0.12) D["wx" + i].v += 6; });
  D["fy1"].to = max(0, 0.05 - k * 0.3); D.hz.to = sin(p.time * 3.2) * 0.1; if (n % 16 === 15 && k > 0.5) both((i) => arm(D, i, -0.3, 2.2, -0.3));
}
function sing(p, D) {
  const [n, k, kick, side] = groove(p, D, 96, 0.9), t = p.time % 12, long = t > 8.2 && t < 11;
  arm(D, 1, -1.02, 0.34, -2.12, 0.42, 0.25); D.hx.to = -0.06 + kick * 0.08;
  if (long) { const g = min(1, (t - 8.2) * 1.6); D.clean.to = -0.3 * g; D.lean.to = -0.1 * g; D.hx.to = -0.42 * g; D.py.to -= 0.05 * g; arm(D, 0, -0.5 * g, 1.4 + g * 0.75 + sin(p.time * 13) * 0.03, -0.25, 0.1, -0.3); feet(D, 0.2); D.st.to = 1.03; }
  else if (t < 4) arm(D, 0, -0.75 - kick * 0.2, 0.5, -1.1, 0.2, 0.3);
  else { arm(D, 0, -0.9, 0.9 + side * 0.25, -0.35, 0.1); D.ctwist.to = side * 0.2; D.hy.to = side * 0.25; }
}
function dj(p, D) {
  const [n, k, kick, side] = groove(p, D, 124, 0.8), t = p.time % 16, deck = (i, reach, wig) => arm(D, i, -0.55 - (reach || 0), 0.2, -1.0 + (reach || 0) * 0.6, -0.1, 0.1 + (wig || 0));
  D.clean.to = 0.14; D.hx.to = 0.1 + kick * 0.14;
  if (t < 5) { deck(0, 0, sin(p.time * 9) * 0.5); deck(1, sin(p.time * 0.9) * 0.08); D.hy.to = side * 0.15; }
  else if (t < 9) { arm(D, 0, -1.5, 0.05, -2.1, 0.2, 0.25); D.hz.to = 0.2; D.hy.to = 0.3; D.croll.to = 0.06; deck(1, sin(p.time * 15) * 0.16 * (sin(p.time * 2.4) > 0 ? 1 : 0.15)); D.ctwist.to = -0.15; }
  else if (t < 13) { arm(D, 1, -0.3, 2.35, -0.2 - sin(k * PI) * 0.5, 0.1, sin(k * PI)); deck(0, 0, sin(p.time * 7) * 0.3); D.clean.to = 0.02; D.hx.to = -0.1 + kick * 0.1; }
  else if (t < 15.2) { const up = (t - 13) / 2.2; both((i) => deck(i, 0.05, sin(p.time * (8 + up * 14) + i * 2) * 0.4)); D.clean.to = 0.14 + up * 0.14; D.py.to -= up * 0.05; }
  else { both((i) => arm(D, i, -0.3, 2.3, -0.25, 0.1)); D.clean.to = -0.12; D.st.to = 1.05; D.hx.to = -0.3; }
}
function dance(p, D) {
  const o = offset(p), [n, k, kick, side] = groove(p, D, 116 + (p.id || 0) % 4 * 3, 0.9), b = sin(k * PI), t = (p.time + o * 30) % 14;
  D.px.to = side * 0.05; D.roll.to = side * -0.1; D.croll.to = side * 0.13; D.hz.to = side * -0.14; D.hx.to = b * 0.1 - 0.04; D.ctwist.to = side * 0.18;
  both((i) => { const on = side === (i ? 1 : -1); D["fy" + i].to = on ? 0 : 0.05 * b; D["fp" + i].to = on ? 0 : 0.4;
    if (t < 6) arm(D, i, -0.35 - (on ? 0.25 : 0), 0.45, -1.45 + (on ? 0.35 : 0), 0.1, b * 0.3);
    else if (t < 10) arm(D, i, -0.45, 0.6 + (on ? 0.45 : 0), -1.7 + (on ? 0.35 : 0), 0.2, b * 0.3);
    else arm(D, i, -0.9 + b * 0.2, 0.35 + side * (i ? 0.2 : -0.2), -1.5, 0.35, 0.2); });
}
function crowd(p, D) {
  const o = offset(p), [n, k, kick, side] = groove(p, D, 128 + (p.id || 0) % 3 * 2, 1), hop = sin(k * PI), t = (p.time + o * 20) % 16, how = (p.id || 0) % 3;
  D.py.to = -0.06 + hop * 0.11; D.st.to = 0.96 + hop * 0.08; both((i) => { D["fy" + i].to = hop * 0.06; D["fp" + i].to = hop * 0.5; });
  if (t < 6) both((i) => arm(D, i, -0.25, 2.25 + hop * 0.2, -0.3 - hop * 0.25, 0.1)); 
  else if (t < 10) { const i = how % 2; arm(D, i, -0.3, 2.4, -0.15 - hop * 0.5, 0.1, hop); arm(D, 1 - i, -0.2, 0.4, -1.2, 0.2); }
  else if (t < 13) { const c = max(0, sin(k * PI * 2)); both((i) => arm(D, i, -1.25, 0.5 - c * 0.42, -0.95, 0.3, 0.2)); D.hx.to = -0.15; }
  else both((i) => arm(D, i, -0.2, 2.3, -0.2, 0.1 + side * (i ? 0.5 : -0.5)));
  D.hz.to = side * 0.12; D.hx.to -= 0.12;
}
function cook(p, D) {
  const t = p.time % 14; D.clean.to = 0.2; D.hx.to = 0.22;
  if (t < 4.6) { const a = p.time * 6.2; arm(D, 1, -0.62 + sin(a) * 0.07, 0.24 + cos(a) * 0.09, -1.0, -0.1, 0.4); arm(D, 0, -0.5, 0.3, -1.15, -0.25); D.croll.to = sin(a) * 0.025; }
  else if (t < 8.2) { const c = max(0, sin(p.time * 21)); arm(D, 1, -0.6, 0.12, -1.15 + c * 0.22, -0.15, 0.2 - c * 0.5); arm(D, 0, -0.62, 0.18, -1.05, -0.3, 0.3); D.hx.to = 0.32; D.py.to -= c * 0.004; }
  else if (t < 10.6) { const up = t < 9.6 ? 1 : 0; arm(D, 1, -1.05 * up - 0.3, 0.3, -2.15 * up - 0.4, 0.4 * up, 0.2); arm(D, 0, 0.1, 0.2, -0.4); D.clean.to = 0.02; D.hx.to = up ? -0.1 : -0.2 + max(0, sin((t - 9.6) * 12)) * 0.3; if (!up) D.st.to = 1.02; }
  else { const sh = sin(p.time * 17); arm(D, 0, -0.68 + sh * 0.05, 0.2, -0.9 + sh * 0.1, -0.1); arm(D, 1, 0.42, 0.62, -0.5, -1.5); D.px.to = sh * 0.008; if (t > 12.6 && t < 13) { D["sx0"].to = -1.1; D.hx.to = -0.25; D.st.to = 1.04; } }
}
function bench(p, D) {
  const t = p.time % 13; D.clean.to = 0.22; D.hx.to = 0.25;
  if (t < 4.4) { const k = (t / 0.62) % 1, up = k < 0.6 ? sin(k / 0.6 * PI / 2) : 0; arm(D, 1, -0.7 - up * 0.75, 0.2, -1.15 - up * 0.6, -0.1, -up * 0.9); arm(D, 0, -0.62, 0.22, -0.95, -0.3, 0.3); D.clean.to = 0.22 - up * 0.14; if (k >= 0.6) once(p, "hit" + Math.floor(p.time / 0.62), () => { D.py.v -= 0.5; D.hx.v += 2.2; D.haty.v += 0.6; D.st.v -= 0.9; }); }
  else if (t < 8.6) { const a = sin(p.time * 7.5); both((i) => arm(D, i, -0.7 - a * 0.22, 0.14, -0.85 + a * 0.2, -0.12, 0.3)); D.pz.to = -0.03; D.lean.to = 0.06 + a * 0.05; D.clean.to = 0.3 + a * 0.05; feet(D, 0.12, 0.1); }
  else if (t < 11) { both((i) => arm(D, i, -1.0, 0.25, -1.5, 0.3, 0.3)); D.clean.to = -0.05; D.hx.to = -0.1; D.hz.to = t < 9.8 ? 0.22 : -0.22; D.wx1.to = sin(p.time * 3) * 0.5; }
  else { const b = max(0, sin((t - 11) * 9)); arm(D, 0, -0.9, 0.3, -1.5, 0.3); arm(D, 1, -0.6, 0.5 + b * 0.3, -1.2, 0.2, b); D.hx.to = 0.05; if (t > 12.3) { D.hx.to = -0.15 + b * 0.25; } }
}
function game(p, D) {
  const t = p.time % 16, tw = sin(p.time * 23) * sin(p.time * 3.7), steer = sin(p.time * 1.9) * sin(p.time * 0.7);
  D.clean.to = 0.3; D.lean.to = 0.06; D.hx.to = -0.05; both((i) => arm(D, i, -0.5, 0.02, -1.35 + tw * (i ? 0.05 : -0.05), -0.42, 0.2 + tw * 0.3));
  if (t < 9) { D.croll.to = steer * 0.2; D.hz.to = steer * 0.14; D.px.to = steer * 0.02; if (abs(steer) > 0.7) D.clean.to = 0.4; }
  else if (t < 11.4) { const j = max(0, sin((t - 9) * 7)); both((i) => arm(D, i, -0.2, 2.3 + j * 0.2, -0.3 - j * 0.3, 0.1)); D.clean.to = -0.18; D.hx.to = -0.3; D.py.to += 0.01 + j * 0.02; D.st.to = 1.03 + j * 0.03; }
  else if (t < 14.2) { D.clean.to = 0.42 + tw * 0.01; D.hx.to = 0.05; both((i) => { D["ex" + i].to = -1.3 + sin(p.time * 31 + i * 2) * 0.07; }); }
  else { both((i) => arm(D, i, -1.2, 0.3, -2.3, 0.5, 0.2)); D.clean.to = 0.45; D.hx.to = 0.55; D.hz.to = sin(p.time * 5) * 0.12; }
}
function mirror(p, D) {
  const t = p.time % 15, dab = sin(p.time * 9);
  if (t < 4.5) { D.clean.to = 0.2; D.lean.to = 0.05; D.hx.to = -0.12; D.hz.to = 0.16; arm(D, 1, -1.12 + dab * 0.03, 0.36, -2.2 + dab * 0.06, 0.48, 0.3 + dab * 0.3); arm(D, 0, -0.7, 0.25, -1.4, -0.2); }
  else if (t < 7.5) { D.clean.to = 0.16; D.hx.to = -0.3; D.hz.to = -0.2; arm(D, 1, -1.3, 0.5, -2.3 + dab * 0.05, 0.3, dab * 0.3); arm(D, 0, -0.7, 0.25, -1.4, -0.2); }
  else if (t < 10.4) { const d = t < 8.9 ? 1 : -1; D.clean.to = -0.06; D.hy.to = d * 0.5; D.hz.to = d * 0.14; D.croll.to = d * 0.06; arm(D, 0, 0.42, 0.62, -0.5, -1.5); arm(D, 1, -1.0, 0.4, -2.2, 0.45, 0.2); }
  else if (t < 12.6) { const f = max(0, sin((t - 10.4) * 5)); arm(D, 0, -0.6 - f * 0.5, 1.3 + f * 0.6, -1.9 + f * 1.2, 0.2); arm(D, 1, 0.42, 0.62, -0.5, -1.5); D.hz.to = -0.25 + f * 0.45; D.hx.to = -0.15; D.croll.to = -0.08; }
  else { both((i) => arm(D, i, 0.42, 0.62, -0.5, -1.5)); D.px.to = 0.05; D.roll.to = 0.09; D.croll.to = -0.1; D.hz.to = 0.14; D.hx.to = -0.12; D.st.to = 1.02; if (t > 13.6) D.hx.to = -0.12 + max(0, sin((t - 13.6) * 11)) * 0.28; }
}
// On a weights bench: curls with one arm then the other, then a breather.
function weights(p, D) {
  const t = p.time % 11, i = t < 4.4 ? 1 : 0, k = (t % 1.1) / 1.1, up = t < 8.8 ? (k < 0.45 ? sin(k / 0.45 * PI / 2) : max(0, 1 - (k - 0.45) / 0.5)) : 0;
  D.clean.to = 0.1; if (t < 8.8) { arm(D, i, -0.15 - up * 0.2, 0.14, -0.25 - up * 1.95, 0, 0.2); arm(D, 1 - i, -0.5, 0.2, -0.9, -0.3); D.croll.to = (i ? -1 : 1) * up * 0.06; D.hx.to = up * 0.12; D.st.to = 1 + up * 0.02; }
  else { both((j) => arm(D, j, -0.5, 0.2, -0.9, -0.3)); D.clean.to = 0.35; D.hx.to = 0.3; D.st.to = 1 + sin(p.clock * 8) * 0.02; }
}
// Behind someone at a make-up table: doing their hair.
function hair(p, D) {
  const t = p.time % 10, sn = max(0, sin(p.time * 12)); D.clean.to = 0.12; D.hx.to = 0.22;
  if (t < 4) { arm(D, 0, -1.2, 0.3, -1.0, -0.2, 0.2); arm(D, 1, -1.25 + sin(p.time * 4) * 0.1, 0.25, -0.95 - sn * 0.25, -0.2, sn * 0.5); }
  else if (t < 7) { const a = sin(p.time * 5); both((i) => arm(D, i, -1.15 + a * (i ? 0.12 : -0.12), 0.3, -1.05, -0.25, 0.3)); D.hz.to = a * 0.08; }
  else if (t < 8.6) { D.clean.to = -0.08; D.pz.to = -0.03; D.hx.to = 0; D.hz.to = t < 7.8 ? 0.2 : -0.2; arm(D, 1, -0.5, 0.25, -2.2, 0.45, 0.2); arm(D, 0, 0.42, 0.62, -0.5, -1.5); }
  else both((i) => arm(D, i, -1.2, 0.5 + sn * 0.1, -0.9, 0.1));
}
export const ACTS = { weights, hair, yoga, workout, guitar, keys, drums, sing, crowd, cook, bench, game, mirror, dj, dance };
// Things people do by themselves run on each person's own clock, a little faster or slower and starting somewhere else,
// so two side by side (two on a sofa with controllers, two at desks) never move as one. A band and a class keep the shared time.
const own = (f) => (p, D, ...more) => { const keep = p.time, o = offset(p); p.time = keep * (0.9 + o * 0.2) + 7 + o * 43; try { return f(p, D, ...more); } finally { p.time = keep; } };
for (const n of ["game", "cook", "bench", "mirror", "weights", "hair"]) ACTS[n] = own(ACTS[n]);
type = own(type); alone = own(alone);

// What they hold while they do it. Made the first time it is needed, hidden the rest of the time.
const PROPS = {
  guitar: (P) => { const g = new THREE.Group(); g.position.set(0.07, 1.09, 0.17); g.rotation.z = -0.42; P.rigid("chest").add(g); const flat = [PI / 2, 0, 0];
    C.part(g, C.cyl(0.15, 0.15, 0.055, 20), "#c8442e", [0.04, 0, 0], flat); C.part(g, C.cyl(0.115, 0.115, 0.055, 20), "#c8442e", [-0.13, 0, 0], flat); C.part(g, C.cyl(0.045, 0.045, 0.058, 14), "#26242d", [-0.05, 0, 0], flat);
    C.part(g, C.slab(0.5, 0.04, 0.022, 0.006), "#3b2d24", [-0.45, 0, 0.012]); C.part(g, C.slab(0.11, 0.06, 0.02, 0.008), "#26242d", [-0.74, 0, 0.012]); return [g]; },
  sing: (P) => { const g = new THREE.Group(); g.rotation.x = PI / 2; P.inHand(1).add(g); C.part(g, C.cyl(0.019, 0.015, 0.16, 10), "#26242d", [0, 0.07, 0.05]); C.part(g, C.ball(0.042), "#d8d6e0", [0, 0.17, 0.05]); return [g]; },
  drums: (P) => [0, 1].map((i) => { const g = P.inHand(i); C.part(g, C.cyl(0.009, 0.013, 0.4, 8), "#e8c98a", [0, 0.16, 0.035]); return g; }),
  weights: (P) => [0, 1].map((i) => { const g = P.inHand(i); C.part(g, C.cyl(0.014, 0.014, 0.17, 8), "#9b98a6", [0, 0, 0.04], [0, 0, PI / 2]); for (const d of [-1, 1]) C.part(g, C.cyl(0.045, 0.045, 0.05, 12), "#26242d", [d * 0.085, 0, 0.04], [0, 0, PI / 2]); return g; }),
  game: (P) => { const g = new THREE.Group(); g.rotation.x = PI / 2; P.inHand(1).add(g); C.part(g, C.slab(0.15, 0.05, 0.085, 0.02), "#26242d", [-0.06, 0.02, 0.04]); return [g]; },
};
function prop(p, kind) { if (p.propOn === kind) return; p.props = p.props || {}; if (PROPS[kind] && !p.props[kind]) { p.props[kind] = PROPS[kind](p.P); p.props[kind].forEach((g) => g.traverse((o) => { o.userData.plain = true; })); } for (const k in p.props) p.props[k].forEach((g) => { g.visible = k === kind; }); p.propOn = kind; }
