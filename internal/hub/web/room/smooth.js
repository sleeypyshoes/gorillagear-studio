// One smooth skin from a few round shapes melted together, so a shoulder flows into an arm with no seam.
// dist(x, y, z) is how far a point is outside the shape (minus = inside).
import * as THREE from "./vendor/three.module.min.js";
export const melt = (a, b, k) => { const h = Math.max(k - Math.abs(a - b), 0) / k; return Math.min(a, b) - h * h * k * 0.25; };
export const cut = (a, b, k) => -melt(-a, -b, k);
export function skinOf(dist, [x0, y0, z0], [x1, y1, z1], cell = skinOf.cell || 0.0145) {
  const nx = Math.ceil((x1 - x0) / cell) + 1, ny = Math.ceil((y1 - y0) / cell) + 1, nz = Math.ceil((z1 - z0) / cell) + 1, v = new Float32Array(nx * ny * nz).fill(9), at = (i, j, k) => i + nx * (j + ny * k);
  // Look coarsely first, then only near the surface.
  const S = 4; for (let k = 0; k < nz; k += S) for (let j = 0; j < ny; j += S) for (let i = 0; i < nx; i += S) {
    const m = dist(x0 + (i + 1.5) * cell, y0 + (j + 1.5) * cell, z0 + (k + 1.5) * cell), far = Math.abs(m) > cell * 5.5;
    for (let c = k; c < Math.min(nz, k + S); c++) for (let b = j; b < Math.min(ny, j + S); b++) for (let a = i; a < Math.min(nx, i + S); a++) v[at(a, b, c)] = far ? m : dist(x0 + a * cell, y0 + b * cell, z0 + c * cell);
  }
  const id = new Int32Array(v.length).fill(-1), P = [], N = [], F = [], e = 0.0015, g = [0, 0, 0];
  const grad = (x, y, z) => { g[0] = dist(x + e, y, z) - dist(x - e, y, z); g[1] = dist(x, y + e, z) - dist(x, y - e, z); g[2] = dist(x, y, z + e) - dist(x, y, z - e); const l = Math.hypot(...g) || 1; g[0] /= l; g[1] /= l; g[2] /= l; return l / (2 * e); };
  for (let k = 0; k < nz - 1; k++) for (let j = 0; j < ny - 1; j++) for (let i = 0; i < nx - 1; i++) {
    let n = 0, sx = 0, sy = 0, sz = 0; const q = (c) => v[at(i + (c & 1), j + ((c >> 1) & 1), k + (c >> 2))];
    for (let c = 0; c < 8; c++) for (const b of [1, 2, 4]) if (!(c & b)) { const p = q(c), r = q(c | b); if (p < 0 !== r < 0) { const t = p / (p - r); n++; sx += (c & 1) + (b === 1 ? t : 0); sy += ((c >> 1) & 1) + (b === 2 ? t : 0); sz += (c >> 2) + (b === 4 ? t : 0); } }
    if (!n) continue; let x = x0 + (i + sx / n) * cell, y = y0 + (j + sy / n) * cell, z = z0 + (k + sz / n) * cell;
    for (let s = 0; s < 2; s++) { const l = grad(x, y, z), d = Math.max(-cell, Math.min(cell, dist(x, y, z) / Math.max(0.5, l))) * 0.8; x -= g[0] * d; y -= g[1] * d; z -= g[2] * d; } grad(x, y, z);
    id[at(i, j, k)] = P.length / 3; P.push(x, y, z); N.push(...g);
  }
  const step = [[0, 1, 2], [1, 2, 0], [2, 0, 1]];
  for (let k = 1; k < nz - 1; k++) for (let j = 1; j < ny - 1; j++) for (let i = 1; i < nx - 1; i++) for (const [a, b, c] of step) {
    const o = [i, j, k], p = o.slice(); p[a]++; const s = v[at(...o)] < 0, t = v[at(...p)] < 0; if (s === t) continue;
    const w = (db, dc) => { const r = o.slice(); r[b] -= db; r[c] -= dc; return id[at(...r)]; }, A = w(1, 1), B = w(0, 1), C = w(0, 0), D = w(1, 0); if (A < 0 || B < 0 || C < 0 || D < 0) continue;
    if (s) F.push(A, B, C, A, C, D); else F.push(A, C, B, A, D, C);
  }
  const geo = new THREE.BufferGeometry(); geo.setAttribute("position", new THREE.Float32BufferAttribute(P, 3)); geo.setAttribute("normal", new THREE.Float32BufferAttribute(N, 3)); geo.setAttribute("uv", new THREE.Float32BufferAttribute(new Float32Array(P.length / 3 * 2), 2)); geo.setIndex(F); return geo;
}
