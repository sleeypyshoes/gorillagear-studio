// The soft look: smooth shading in place of hard steps, no pixel lines, and a soft shadow where a piece meets the floor.
// Everything here can be switched off (Display, Soft look), which gives the room its old look back.

import * as THREE from "./vendor/three.module.min.js";
import { ramp, INK } from "./shapes.js";

const STEPS = new Uint8Array([120, 190, 255]), EASY = new Uint8Array([128, 200, 255]);
const HARD = { colour: "#3a3548", sky: "#ffffff", sun: "#ffffff" }, SOFT = { colour: "#7468a0", sky: "#f7f1ff", sun: "#fff1de" };

// Where a piece stands: a soft dark patch, made once, with no picture file.
let patch = null;
function blot() {
  if (patch) return patch;
  const n = 64, data = new Uint8Array(n * n * 4);
  // A rounded square that fades out: solid in the middle, nothing at the rim.
  for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
    const u = Math.abs((x + 0.5) / n * 2 - 1), v = Math.abs((y + 0.5) / n * 2 - 1), far = Math.min(1, (u ** 4 + v ** 4) ** 0.25), k = Math.max(0, Math.min(1, (1 - far) / 0.42));
    data[(y * n + x) * 4 + 3] = 255 * k * k * (3 - 2 * k);
  }
  const map = new THREE.DataTexture(data, n, n);
  map.magFilter = map.minFilter = THREE.LinearFilter; map.needsUpdate = true;
  patch = { map, shape: new THREE.PlaneGeometry(1, 1), paint: new THREE.MeshBasicMaterial({ color: "#0d0918", map, transparent: true, opacity: 0.36, depthWrite: false, polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -2 }) };
  return patch;
}
export function grounded(w, d) {
  const { shape, paint } = blot(), m = new THREE.Mesh(shape, paint);
  m.rotation.x = -Math.PI / 2; m.position.y = 0.006; m.scale.set(w * 1.18 + 0.12, d * 1.18 + 0.12, 1);
  m.raycast = () => {}; m.renderOrder = 1;
  return m;
}

export function soften(on, { hemi, sun }, renderer) {
  ramp.image.data.set(on ? EASY : STEPS);
  ramp.minFilter = ramp.magFilter = on ? THREE.LinearFilter : THREE.NearestFilter;
  ramp.needsUpdate = true;
  INK.visible = !on;
  const c = on ? SOFT : HARD;
  hemi.color.set(c.sky); hemi.groundColor.set(c.colour); sun.color.set(c.sun);
  sun.shadow.radius = on ? 5 : 0.6;
  renderer.domElement.style.imageRendering = on ? "auto" : "";
}

// A slow machine draws the soft look with fewer pixels, a step at a time, rather than letting the room stutter.
// If a step doesn't help, the pixels weren't what was slow, so it goes back and stays.
const LEVELS = [1, 0.75, 0.55], pace = { last: 0, sum: 0, n: 0, level: 0, was: 0, done: false };
export const sharpness = () => LEVELS[pace.level];
export function keepUp(now) {
  const gap = now - pace.last; pace.last = now;
  if (pace.done || gap <= 0 || gap > 2000) return false;   // longer than that: the page was in the background
  pace.sum += gap; pace.n++;
  if (pace.n < 60 && pace.sum < 3000) return false;
  const mean = pace.sum / pace.n;
  pace.sum = pace.n = 0;
  if (pace.was && mean > pace.was * 0.93) { pace.level--; pace.done = true; return true; }
  if (mean <= 40) return false;
  if (pace.level === LEVELS.length - 1) { pace.done = true; return false; }
  pace.was = mean; pace.level++;
  return true;
}
