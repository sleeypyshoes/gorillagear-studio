// Gorilla Box Pinball. The whole game on one small canvas: it knows nothing about the page round it,
// so the same file can run on a cabinet page or as the screen of a machine in the 3D room.
export const PRIZES = [   // things to win for the 3D room; scores never earn coins or anything worth money
  { id: 'pinball-100k', name: 'BRONZE BANANA', how: 'Score 1,000,000' }, { id: 'pinball-300k', name: 'SILVER BANANA', how: 'Score 3,000,000' }, { id: 'pinball-750k', name: 'GOLD BANANA', how: 'Score 8,000,000' },
  { id: 'pinball-raccoon', name: 'RACCOON CATCHER', how: 'Catch the raccoon 3 times in one game' }, { id: 'pinball-king', name: 'KING OF THE JUNGLE', how: 'Win the gorilla showdown' }];
export const W = 192, H = 720;   // the table is three screens tall; the page shows a window of it that follows the ball
const LV = [0, 190, 380], LOW = 380;   // how far down each pair of flippers is, and the bottom one
const O = 4;                      // the table sits this far below the score strip
const R = 4.5, G = 560, VMAX = 640, SUB = 8;   // a heavy ball: it drops fast, bounces little and never zips
const INK = '#0b0720', NANA = '#ffd93d', CREAM = '#fff6de', CORAL = '#ff5d6c', GREEN = '#3ee07a', CYAN = '#35d6ff',
  PURPLE = '#4834e1', LILAC = '#b9a8ff', WALL = '#d8ceff', DIM = '#3a2a9a';
const JOBS = ['THE WEDDING', 'THE MUSIC VIDEO', 'THE PODCAST', 'THE COOKING SHOW', 'THE NATURE FILM', 'THE CAR ADVERT', 'THE MOON LANDING'];
const MISSIONS = [   // one for each job, in order: what to do, how many, and how long
  { k: 'kit', s: 'PACK KITS', n: 4, t: 45 }, { k: 'loop', s: 'SHOOT LOOPS', n: 2, t: 50 }, { k: 'mouse', s: 'CATCH THE MOUSE', n: 2, t: 50 }, { k: 'bump', s: 'BANG THE DRUMS', n: 20, t: 40 },
  { k: 'snail', s: 'SNAIL HUNT', n: 2, t: 50 }, { k: 'drone', s: 'DOWN THE DRONE', n: 2, t: 55 }, { k: 'gorilla', s: 'POKE THE GORILLA', n: 6, t: 45 }];
const KIT = ['cam', 'mic', 'light', 'clap', 'card', 'screen'], KITNAME = ['CAMERA', 'MICROPHONE', 'LIGHT', 'CLAPPER', 'CARD', 'MONITOR'];
const DX = 42, DY = 33 + O;       // where the gorilla and his box are drawn
const rnd = (a, b) => a + Math.random() * (b - a);

export function makeGame({ canvas, sheet, art, sound, store, calm = false, mk, lift = false, backdrop = null, floors = [], pics = {}, onTalk = null, onPrize = null, view = 340 }) {
  let VH = view, camY = H - view; canvas.width = W; canvas.height = VH;
  let g = canvas.getContext('2d'); g.imageSmoothingEnabled = false;
  mk ||= (w, h) => { const c = canvas.ownerDocument.createElement('canvas'); c.width = w; c.height = h; return c; };
  const sfx = (k, n) => sound?.play(k, n);

  // ---------- the table: every wall is a line, so the picture and the bounces always agree ----------
  const segs = [];
  const seg = (x1, y1, x2, y2, o = {}) => { const s = { x1, y1: y1 + O, x2, y2: y2 + O, e: .24, on: true, ...o }; segs.push(s); return s; };
  const run = (pts, o) => pts.slice(1).map((p, i) => seg(pts[i][0], pts[i][1], p[0], p[1], o));
  const arc = (cx, cy, r, a0, a1, n, o) => run(Array.from({ length: n + 1 }, (_, i) => { const a = (a0 + (a1 - a0) * i / n) * Math.PI / 180; return [cx + r * Math.cos(a), cy + r * Math.sin(a)]; }), o);
  const RAIL = { e: .08 }, GOLD = { e: .08, c: 4 };
  seg(5, 62, 5, H); arc(47, 62, 42, 180, 270, 12, RAIL); seg(47, 20, 145, 20, RAIL); arc(145, 62, 42, 270, 360, 12, RAIL); seg(187, 62, 187, H);
  seg(173, 76, 173, H); seg(173, 326 + LOW, 187, 326 + LOW, { e: 0 });
  seg(173, 76, 187, 67, { oneway: -1, ghost: true, e: .1 });           // the gate at the top of the launch lane
  // the island the gorilla stands on
  seg(38, 124, 38, 64, GOLD); arc(66, 64, 28, 180, 270, 8, GOLD); seg(66, 36, 116, 36, GOLD); arc(116, 64, 28, 270, 360, 8, GOLD); seg(144, 64, 144, 124, GOLD);
  seg(144, 124, 86, 124, { kind: 'gorilla', e: .2, c: 5 }); seg(86, 124, 73, 124, { c: 4 });
  run([[73, 124], [73, 110], [56, 110], [56, 124]], { e: 0, c: 4 }); seg(56, 124, 38, 124, { c: 4 });
  const doorSeg = seg(56, 124, 73, 124, { kind: 'door', ghost: true, e: .45 });
  // kit banks: a wedge each side with three drop targets on its face
  const targets = [];
  for (const m of [1, -1]) {
    const X = x => m > 0 ? x : 178 - x;
    run([[X(5), 148], [X(20), 158], [X(9), 196], [X(5), 196]]);
    const dx = -11 / 39.56, dy = 38 / 39.56, nx = dy, ny = -dx;      // along the face, and out of it
    for (let k = 0; k < 3; k++) {
      const s = 1.8 + k * 12.6, ax = 20 + dx * s + nx * 3, ay = 158 + dy * s + ny * 3;
      const t = seg(X(ax), ay, X(ax + dx * 10.5), ay + dy * 10.5, { kind: 'target', ghost: true, e: .3 });
      t.i = targets.length; t.ix = X(20 + dx * (s + 5) + nx * 14); t.iy = 158 + O + dy * (s + 5) + ny * 14; targets.push(t);
    }
    // lanes, slingshot and the guide down to the flipper, once for each of the three levels
    for (const d of LV) {
      run([[X(18), 246 + d], [X(18), 283 + d], [X(50), 299 + d]]);
      seg(X(33), 248 + d, X(33), 277 + d); seg(X(33), 277 + d, X(51), 286 + d);
      seg(X(51), 286 + d, X(33), 248 + d, { kind: 'sling', side: m, lv: d, e: .3, c: 4 });
    }
    // the vine lifts: a pocket under a little roof, on the two lower levels. A ball in it is carried up a level.
    for (const d of [0, 190]) seg(X(5), 344 + d, X(27), 354 + d);
  }
  // drop targets of the lower levels: REC on the walls of the middle one, ROLL in a chevron under its flippers
  const drops = [];
  const drop = (x1, y1, x2, y2, grp, ch) => { const t = seg(x1, y1, x2, y2, { kind: 'drop', ghost: true, e: .3, grp, ch }); drops.push(t); return t; };
  drop(8, 404, 8, 418, 'rec', 'cam'); drop(8, 424, 8, 438, 'rec', 'mic'); drop(170, 404, 170, 418, 'rec', 'light'); drop(170, 424, 170, 438, 'rec', 'clap');
  drop(84, 518, 66, 525, 'roll', 'card'); drop(64, 526, 46, 533, 'roll', 'screen'); drop(94, 518, 112, 525, 'roll', 'reel'); drop(114, 526, 132, 533, 'roll', 'lock');
  // the bonus room inside the Gorilla Box: a little table of its own, drawn below the real one and only seen while a ball is in it
  const RY = H + 60;
  seg(44, RY + 51, 44, RY + 240); seg(152, RY + 51, 152, RY + 240); seg(44, RY + 51, 152, RY + 51); seg(44, RY + 240, 59, RY + 258); seg(152, RY + 240, 137, RY + 258);
  drop(56, RY + 72, 72, RY + 72, 'room', 'cam'); drop(90, RY + 72, 106, RY + 72, 'room', 'light'); drop(124, RY + 72, 140, RY + 72, 'room', 'mic'); drop(47, RY + 130, 47, RY + 146, 'room', 'clap'); drop(149, RY + 130, 149, RY + 146, 'room', 'card');
  // the snail parade marches across the middle level
  const pests = [0, 1, 2].map(i => ({ x: 50 + i * 34, y: 380 + O, dir: 1, alive: true }));
  const slingT = { 1: 0, '-1': 0 };
  const bumpers = [[96, 150], [124, 152], [110, 179], [64, 580], [114, 580], [89, 610], [58, 414], [120, 414]].map(([x, y], i) => ({ x, y: y + O, bx: x, by: y + O, r: 10, t: 0, i }));
  const flips = LV.flatMap(d => [{ px: 52, py: 303 + d + O, dir: 1, a: .5, w: 0 }, { px: 126, py: 303 + d + O, dir: -1, a: .5, w: 0 }]).concat([{ px: 61, py: RY + 262 + O, dir: 1, a: .5, w: 0 }, { px: 135, py: RY + 262 + O, dir: -1, a: .5, w: 0 }]);
  let FL = 29; const REST = .5, UP = -.55;
  const zones = {
    g0: [5, 262 + LOW, 18, 274 + LOW], g1: [18, 262 + LOW, 33, 274 + LOW], g2: [145, 262 + LOW, 160, 274 + LOW], g3: [160, 262 + LOW, 173, 274 + LOW],
    vl1: [5, 356, 22, 372], vr1: [156, 356, 173, 372], vl2: [5, 546, 22, 562], vr2: [156, 546, 173, 562],
    spin: [5, 106, 38, 114], top: [88, 20, 100, 36], right: [144, 94, 173, 102], scoop: [57, 110, 72, 121], lane: [173, 80, 187, 326 + LOW],
  };
  for (const z of Object.values(zones)) { z[1] += O; z[3] += O; }
  const REST_X = 180, REST_Y = 326 + LOW + O - R;

  // ---------- drawing helpers: only whole pixels ----------
  const rect = (x, y, w, h, c) => { g.fillStyle = c; g.fillRect(x | 0, y | 0, w, h); };
  const SP = art.sprites;
  const spr = (n, x, y, flip) => { const q = SP[n]; if (!q) return; x = Math.round(x); y = Math.round(y); if (flip) { g.save(); g.translate(x + q[2], y); g.scale(-1, 1); g.drawImage(sheet, q[0], q[1], q[2], q[3], 0, 0, q[2], q[3]); g.restore(); } else g.drawImage(sheet, q[0], q[1], q[2], q[3], x, y, q[2], q[3]); };
  const mid = (n, x, y, flip) => spr(n, x - SP[n][2] / 2, y - SP[n][3] / 2, flip);
  const inks = {};
  const fontIn = (which, c) => { const k = which + c; if (inks[k]) return inks[k]; const q = SP[which], cv = mk(q[2], q[3]), x = cv.getContext('2d'); x.drawImage(sheet, q[0], q[1], q[2], q[3], 0, 0, q[2], q[3]); x.globalCompositeOperation = 'source-in'; x.fillStyle = c; x.fillRect(0, 0, q[2], q[3]); return inks[k] = cv; };
  function text(s, x, y, c = CREAM, k = 1, edge) {
    s = String(s).toUpperCase(); if (x === 'c') x = (W - s.length * 8 * k) >> 1;
    if (edge) for (const [ox, oy] of [[-1, 0], [1, 0], [0, -1], [0, 1], [1, 1], [-1, 1]]) text(s, x + ox * k, y + oy * k, edge, k);
    const f = fontIn('font', c);
    for (let i = 0; i < s.length; i++) { const n = s.charCodeAt(i) - 32; if (n > 0 && n < 64) g.drawImage(f, n * 8, 0, 8, 8, x + i * 8 * k, y, 8 * k, 8 * k); }
  }
  function tiny(s, x, y, c = CREAM) { s = String(s).toUpperCase(); if (x === 'c') x = (W - s.length * 4) >> 1; const f = fontIn('tiny', c); for (let i = 0; i < s.length; i++) { const n = art.tiny.indexOf(s[i] === 'X' ? 'X' : s[i]); if (n >= 0) g.drawImage(f, n * 4, 0, 3, 5, x + i * 4, y, 3, 5); } }
  const disc = (cx, cy, r, c, on = g) => { on.fillStyle = c; const r2 = r * r; for (let y = -Math.ceil(r); y <= r; y++) { const w = Math.floor(Math.sqrt(Math.max(0, r2 - y * y))); on.fillRect(Math.round(cx) - w, Math.round(cy) + y, w * 2 + 1, 1); } };
  // the ball, and five coloured ones for when there are several on the table: silver, banana, green, cyan, coral, lilac
  const ballOf = (lite, dark) => { const c = mk(9, 9), x = c.getContext('2d'); for (let j = 0; j < 9; j++) for (let i = 0; i < 9; i++) { const d = Math.hypot(i - 4, j - 4); if (d > 4.6) continue; x.fillStyle = d > 3.6 ? INK : Math.hypot(i - 3, j - 3) < 1.5 ? '#ffffff' : i + j > 10 ? dark : lite; x.fillRect(i, j, 1, 1); } return c; };
  const ballPic = ballOf('#e6e2f6', '#9d96c4'), ballPics = [ballPic, ballOf('#ffe066', '#c99a1c'), ballOf('#7dff9a', '#2f9e52'), ballOf('#7fe9ff', '#2a8fb5'), ballOf('#ff9a8a', '#c2453a'), ballOf('#d3b8ff', '#7d5bd0')]; let hueN = 0;

  const bg = mk(W, H);
  (function paint() {
    const x = bg.getContext('2d'), grid = new Uint8Array(W * H);
    const line = (x1, y1, x2, y2, v) => { x1 = Math.round(x1); y1 = Math.round(y1); x2 = Math.round(x2); y2 = Math.round(y2); const dx = Math.abs(x2 - x1), dy = -Math.abs(y2 - y1), sx = x1 < x2 ? 1 : -1, sy = y1 < y2 ? 1 : -1; let e = dx + dy; for (;;) { if (x1 >= 0 && y1 >= 0 && x1 < W && y1 < H) grid[y1 * W + x1] = v; if (x1 === x2 && y1 === y2) break; const e2 = 2 * e; if (e2 >= dy) { e += dy; x1 += sx; } if (e2 <= dx) { e += dx; y1 += sy; } } };
    for (const s of segs) if (!s.ghost) line(s.x1, s.y1, s.x2, s.y2, s.c || 1);
    const flood = (sx, sy, v) => { const st = [sx, sy]; while (st.length) { const y = st.pop(), x0 = st.pop(); if (x0 < 0 || y < 0 || x0 >= W || y >= H || grid[y * W + x0]) continue; grid[y * W + x0] = v; st.push(x0 + 1, y, x0 - 1, y, x0, y + 1, x0, y - 1); } };
    flood(89, 224, 2); flood(0, 30, 3); flood(W - 1, 30, 3); flood(0, H - 1, 3); flood(W - 1, H - 1, 3);
    const wall = v => v === 1 || v === 4 || v === 5, at = (i, y) => i < 0 || y < 0 || i >= W || y >= H ? 3 : grid[y * W + i];
    for (let y = 0; y < H; y++) for (let i = 0; i < W; i++) {
      const v = grid[y * W + i], up = at(i, y - 1); let c;
      if (v === 1) c = WALL; else if (v === 4) c = NANA; else if (v === 5) c = CORAL;
      else if (v === 2) {
        const d = Math.hypot(i - 110, y - 164 - O), band = y < 132 + O ? 0 : y < 246 + O ? 1 : 2, tint = floors.some(Boolean) ? null : y > 510 + O ? 'rgba(0,70,110,.28)' : y > 320 + O ? 'rgba(90,20,120,.26)' : null;
        c = backdrop ? (wall(up) || wall(at(i - 1, y)) ? 'rgba(6,3,24,.6)' : d < 37 && d > 35 ? 'rgba(255,217,61,.55)' : d <= 35 ? 'rgba(20,10,60,.35)' : tint) : wall(up) || wall(at(i - 1, y)) ? '#0c0628' : d < 37 && d > 35 ? '#4a39b8' : d <= 35 ? ((i + y) % 2 ? '#2b1d7c' : '#271a72') : (i + y) % 14 < 1 || (i - y + 420) % 14 < 1 ? ['#2d2078', '#281b6c', '#20155a'][band] : ['#221663', '#1c1152', '#170d44'][band];
      } else if (v === 3) {
        const cx = i < W / 2 ? 0 : W - 1, a = Math.atan2(y - 22, Math.abs(i - cx)), d = Math.hypot(i - cx, y - 22);
        c = y > 22 && y < 70 && d < 46 && Math.sin(a * 11 + d * .08) > -.2 ? (Math.sin(a * 11 + d * .08) > .55 ? '#2ea866' : '#17603c') : (i * 7 + y * 13) % 37 === 0 ? '#2a1c6e' : INK;
      } else if (i > 38 && i < 144 && y > 36 + O && y < 124 + O) {
        const m = Math.hypot(i - 132, y - 54 - O);
        c = y > 117 + O ? ((i >> 2) + (y >> 1)) % 2 ? '#4834e1' : '#3525b0' : m < 9 ? (m < 7.5 ? '#ffeeb0' : '#8d7fd6') : (i * 5 + y * 11) % 53 === 0 ? '#b9a8ff' : y > 96 + O ? '#1a0f4a' : y > 70 + O ? '#140b3c' : '#0f0830';
      } else c = wall(up) ? '#8f80ff' : (i + y) % 2 ? PURPLE : '#3f2dd0';
      if (c) { x.fillStyle = c; x.fillRect(i, y, 1, 1); }
    }
    if (backdrop) { x.globalCompositeOperation = 'destination-over'; floors.forEach((f, i) => { if (f) x.drawImage(f, 0, 0, W, 200, 0, [328, 520][i] + O, W, 200); }); x.drawImage(backdrop, 0, 0, W, 340); x.save(); x.translate(0, 680); x.scale(1, -1); x.drawImage(backdrop, 0, 0, W, 340); x.restore(); x.drawImage(backdrop, 0, 0, W, 60, 0, 680, W, 60); x.globalCompositeOperation = 'source-over'; } // the jungle, under everything painted so far
    x.fillStyle = INK; x.fillRect(0, 0, W, 21); x.fillStyle = PURPLE; x.fillRect(0, 21, W, 1);
    // painted-on arrows and names
    const keep = g; g = x;
    const chev = (cx, cy, c) => { for (let k = 0; k < 4; k++) { rect(cx - k, cy + k, 1, 2, c); rect(cx + k, cy + k, 1, 2, c); } };
    for (const y of [150, 158, 166]) chev(64, y + O, '#4a39b8');
    for (const y of [132, 140]) { chev(30, y + O, '#4a39b8'); chev(162, y + O, '#4a39b8'); }
    tiny('GORILLAGEAR', 67, 214 + O, '#4a39b8'); for (const d of [0, 190]) { tiny('LIFT', 8, 374 + d + O, '#b9a8ff'); tiny('LIFT', 156, 374 + d + O, '#b9a8ff'); } tiny('JUNGLE PARADE', 64, 396 + O, '#b9a8ff'); tiny('LOADING BAY', 68, 640 + O, '#b9a8ff');
 tiny('LOOP', 14, 122 + O, '#6a58d8'); tiny('LOOP', 151, 122 + O, '#6a58d8'); tiny('KIT IN', 53, 176 + O, '#4a39b8');
    for (const t of targets) { disc(t.ix, t.iy, 10, '#0c0628'); disc(t.ix, t.iy, 9, '#3a2a9a'); disc(t.ix, t.iy, 8, '#150c3c'); }
    for (let i = 0; i < 2; i++) { disc(51 + i * 27, 139 + O, 7, '#0c0628'); disc(51 + i * 27, 139 + O, 6, '#150c3c'); }
    for (const c of bumpers) disc(c.x, c.y + 2, 11, '#0c0628');
    g = keep;
  })();

  // ---------- the game ----------
  const state = { mode: 'attract', score: 0, ball: 0, atPlunger: false, charge: 0 };
  const input = { left: false, right: false, plunge: false };
  let ejected = 0, balls = [], T = 0, timers = [], was = {}, floats = [], popup = null, ticker = null, shake = 0;
  let door, knocks, locked, multi, job, kits, bananas, bumps, bonusX, gear, gearDone, rage, frenzy, saveT, tiltWarn, tilted, extra, usedExtra,
    skill, combo, comboT, racc, band, chain, chainT, mission, boss, myst, swapT, won, paradeT = 0, liftT = -9, bumpT = 0, sparks = [], chatT = -9, kitT = 40, kitN = 0, rapid = 0, rapidPh = 0, rapidLeft = 0, plungeWas = false, elem = null, fx = null, orb = null, orbT = 20, orbN = 0, laser = null, fog = null, dark = 0, track = null, scene, snail, mouse, drone, spin, charging, pending, entry, bonus, best, name, caughtN, attractT = 0, flash = 0;
  const later = (s, fn) => timers.push({ t: T + s, fn });
  const load = () => { try { const v = JSON.parse(store?.getItem('gbpin.scores') || 'null'); if (Array.isArray(v) && v.length) return v.slice(0, 5); } catch {} return [['GOR', 250000], ['ILA', 150000], ['BOX', 100000], ['RAC', 60000], ['SNL', 30000]]; };
  best = load();
  scene = { base: 'sleep', one: null, t: 0, bt: 0 };
  racc = { on: false, t: 0, next: 30 }; spin = { a: 0, w: 0 };
  snail = { x: 60, y: 232 + O, dir: 1, alive: true, t: 0, n: 0 }; mouse = { on: false, next: 14, x: 0, y: 206 + O, dir: 1 }; drone = { on: false, next: 26, t: 0, x: 0, y: 0 };
  gear = [false, false, false, false]; door = 'shut'; bonusX = 1; job = 0;

  const say = (s, sec = 2.6) => { ticker = { s, until: T + sec }; };
  const pop = (s, c = NANA, s2) => { popup = { s, s2, c, t: T }; chat(s); };
  const note = (s, s2) => { say(s2 ? s + ': ' + s2 : s, 2.4); chat(s); };   // small things get a quiet line at the bottom, not a big title
  // the gorilla eggs you on: a line for most things that happen, never more than one every few seconds
  const CHAT = {
    'SKILL SHOT': ['Ooh. Fancy.', 'Did you mean that?', 'Show-off.'], 'JOB DONE': ['Not bad. For a human.', 'Next job. Chop chop.', 'I could get used to you.'], 'BALL SAVED': ['I saw that. Have it back.', 'Lucky. Very lucky.'],
    'MULTIBALL': ['NOW we are cooking!', 'Three balls! Keep up!'], 'JACKPOT': ['YES! Again!', 'That is how you pack a box.'], 'BOX OPEN': ['Kit goes IN the box.', 'Door is open. Aim.'], 'KIT LOCKED ': ['One in. More.', 'Tidy.'],
    'GROUND POUND': ['Oops. Did I do that?', 'Hold on tighter next time.'], 'HELD ON!': ['Hmph. Strong thumbs.'], 'HE FELL ASLEEP': ['Zzz... five more minutes...'], 'WAKEY WAKEY': ['I was NOT asleep.', 'Who? What? Rude.'],
    'GOT IT!': ['Mine now. Catch!', 'Nice throw. Watch mine.'], 'SAY CHEESE': ['Smile! Lovely. Terrible. Lovely.', 'One for the shop wall.'], 'DRUM SOLO': ['Feel the rhythm!', 'Drums! DRUMS!'], 'GORILLA RAGE': ['STOP. POKING. ME.', 'Right. That is it.'],
    'STAMPEDE': ['Who let that lot out?', 'Mayhem! I love it.'], 'CASES BURST OPEN': ['Mind the flight cases!', 'More balls. More problems.'], 'BANANA SPLIT': ['Banana split! Get it?'], 'KIT WALL DOWN': ['The whole wall. Nice.'],
    rapid: ['Again! Again!', 'Keep them coming!', 'Now you are showing off.'], 'RAPID FIRE': ['That is a lot of balls.', 'Mayhem. I love it.'], 'GIMBAL': ['Smooth. Take your time.', 'Steady as a gimbal.'], 'FLASH GUN': ['Where did it go?', 'Blink and you miss it.'], 'STUDIO LIGHT': ['Hot stuff! It all pays double.', 'Do not burn my box.'], 'KIT BAG': ['Who packed balls in the bag?', 'It is raining balls!'], 'ZOOM LENS': ['Look at the size of those.', 'Zoomed right in. You cannot miss.'], 'WIDE LENS': ['Tiny flippers, triple scores. Brave.', 'Everything looks small on a wide lens.'], 'CARD ERROR': ['Left is right now. Triple scores if you cope.', 'Always format your cards.'], 'PARTY SPEAKER': ['Turn it up!', 'Now THAT is loud.'], 'CAMERA LASER': ['That camera is NOT meant to do that.', 'Duck!'], 'DODGED IT': ['Nimble.'], 'ZAPPED': ['Ha! Crispy.'], 'FOG MACHINE': ['Who left the fog machine on?', 'Atmospheric, is it not?'], 'LIGHTS OUT': ['Who turned the lights off?', 'I can still see you.'], 'GIMBAL LOCK': ['It has got you in its sights.', 'Smile! It is tracking you.'], 'LENS DODGED': ['Lenses are expensive, you know.'],
    'CAUGHT HIM': ['Good. He owes me bananas.', 'Get out of my box, raccoon.'], 'BANANA BACK': ['My banana! Thank you.'], 'DRONE DOWN': ['That was a rental, you know.'], 'TILT': ['Hands OFF the machine.', 'Now look what you did.'],
    'MYSTERY BANANA': ['Ooh, what did you get?'], 'EXTRA BALL': ['An extra ball. Do not waste it.'], 'TOO SLOW': ['Too slow. My nan packs faster.'], 'SHOWDOWN': ['You and me. Right now.'], 'KING OF THE JUNGLE': ['...Fine. You win. This once.'], 'HE WINS THIS ROUND': ['Still the king.'],
    start: ['Right. Do not break anything.', 'Pack the kit. Mind my box.', 'Off you go. I am watching.'], drain: ['Butterfingers.', 'That one was on you.', 'Gone. Like my patience.', 'Were you even looking?'], over: ['Shop is shut. Come back tomorrow.', 'Good effort. Ish.'],
    combo: ['Keep going! Keep going!', 'Faster! FASTER!', 'Now you are getting it!'], low: ['You are in the basement. Come back up!', 'Find a lift. I am bored up here.'], lift: ['Going up!', 'Welcome back.'], idle: ['Hit something. Anything.', 'I have seen snails play faster.', 'Left flipper. No, your other left.'] };
  function chat(k, force) { const l = CHAT[k]; if (!l || !onTalk || (T - chatT < 5 && !force)) return; chatT = T; onTalk(l[Math.random() * l.length | 0]); }
  function add(n, x, y, label) { if (tilted) return; if (asleep) n = Math.round(n / 2); if (elem?.k === 'fire') n *= 2; if (fx && (fx.k === 'short' || fx.k === 'swap')) n *= 3; n *= (frenzy > 0 ? 2 : 1) * (T < chainT ? Math.min(5, Math.max(1, chain)) : 1); state.score += n; if (x != null) floats.push({ x, y, s: label || String(n), t: T }); }
  // prizes for the room, kept in the browser
  won = (() => { try { const v = JSON.parse(store?.getItem('gbpin.prizes') || '[]'); return Array.isArray(v) ? v : []; } catch { return []; } })();
  function prize(id) { if (won.includes(id)) return; const p = PRIZES.find(q => q.id === id); if (!p) return; won.push(id); try { store?.setItem('gbpin.prizes', JSON.stringify(won)); } catch {} later(1.2, () => { pop('PRIZE WON', GREEN, p.name); sfx('bank'); }); onPrize?.(p); }
  // combos: a shot soon after the last one builds a chain, and everything scores times the chain (up to 5)
  function shot() {
    chain = T < chainT ? chain + 1 : 1; chainT = T + 5;
    if (chain === 3) chat('combo');
    if (chain >= 2 && chain <= 5) { say('COMBO X' + chain + '! KEEP SHOOTING', 2); sfx('orbit', chain); } if (chain === 3) react('chest'); if (chain === 5) { flash = .3; drumT = 15; if (door === 'shut' && !racc.on && !asleep) act('chest'); pop('DRUM SOLO', NANA, 'BUMPERS PAY 5 TIMES OVER'); }
  }
  // missions: each job is a timed task. Seven done brings on the showdown with a giant gorilla.
  function missionStart() { const m = MISSIONS[job % MISSIONS.length]; mission = { ...m, got: 0, left: m.t, on: true }; pop('MISSION', CYAN, m.s + ' X' + m.n); say(JOBS[job % JOBS.length] + ': ' + m.s, 3.5); sfx('bank'); }
  function did(k) {
    if (boss && k === 'gorilla') { boss.hp--; add(5000); shake = .3; flash = .2; if (boss.hp <= 0) { boss = null; add(100000); pop('KING OF THE JUNGLE', NANA, '100000'); sfx('won'); act('thumbs'); prize('pinball-king'); saveT = Math.max(saveT, 10); mission = { on: false, wait: 8 }; } return; }
    if (!mission?.on || mission.k !== k) return;
    if (++mission.got < mission.n) { if (k !== 'bump') say(mission.s + ' ' + mission.got + ' OF ' + mission.n, 2); return; }
    const n = 15000 * (job + 1); add(n); pop('JOB DONE', GREEN, JOBS[job % JOBS.length] + ' ' + n); sfx('jackpot'); flash = .5; react('salute'); bonusX = Math.min(6, bonusX + 1);
    job++; mission = { on: false, wait: 8 }; sound?.music(true, Math.min(150, 112 + job * 6));
    if (job % MISSIONS.length === 0) later(3, () => { if (state.mode !== 'play') return; boss = { hp: 8, left: 45 }; mission = { on: false, wait: 999 }; pop('SHOWDOWN', CORAL, 'HIT THE GIANT GORILLA X8'); say('HE IS HUGE! HIT HIM 8 TIMES', 4); sfx('rage'); act('chest'); shake = .4; });
  }
  function missions(dt) {
    const live = balls.some(b => !b.lane); if (!live) return;
    if (boss) { if ((boss.left -= dt) <= 0) { boss = null; pop('HE WINS THIS ROUND', CORAL); sfx('drain'); mission = { on: false, wait: 8 }; } return; }
    if (!mission.on) { if ((mission.wait -= dt) <= 0) missionStart(); return; }
    if ((mission.left -= dt) <= 0) { mission = { on: false, wait: 10 }; note('TOO SLOW', 'MISSION COMES ROUND AGAIN'); sfx('drain'); return; }
    if (mission.k === 'mouse' && !mouse.on) mouse.next = Math.min(mouse.next, 2.5); if (mission.k === 'drone' && !drone.on) drone.next = Math.min(drone.next, 2.5); if (mission.k === 'snail' && !snail.alive) snail.t = Math.min(snail.t, 3);
  }
  // the mystery banana over the top of the arch: lit now and then, a ball under it wins a prize or a prank
  const LUCK = [
    ['25000 POINTS', () => add(25000)], ['DOUBLE SCORES', () => { frenzy = Math.max(frenzy, 20); }], ['BALL SAVER', () => { saveT = Math.max(saveT, 20); }], ['THE BOX OPENS', () => { if (!openDoor()) add(10000); }],
    ['ELEMENT BALL', () => element(ELEMS[Math.random() * 2 | 0])], ['EXTRA BALL', () => { if (usedExtra) add(15000); else { usedExtra = true; extra++; } }], ['FLIPPERS SWAPPED!', () => { swapT = 10; }], ['SNAIL TAX: MINUS 5000', () => { state.score = Math.max(0, state.score - 5000); }], ['BANANA BUNCH X10', () => { bananas += 10; add(5000); }], ['BANANA SPLIT', () => { const b = balls.find(q => !q.lane) || { x: 89, y: 200 }; later(.8, () => burst(1, b.x, b.y, 'BANANA SPLIT')); }]];
  function mystery() { if (!myst.lit) return; myst.lit = false; myst.next = rnd(25, 40); const [name, fn] = LUCK[Math.random() * LUCK.length | 0]; fn(); pop('MYSTERY BANANA', NANA, name); sfx(name[0] === 'F' || name[0] === 'S' ? 'joke' : 'jackpot'); flash = .3; shot(); }
  const act = n => { scene.one = n; scene.t = 0; };
  // extra balls burst onto a table: a little multiball with no rules, just mayhem. Never more than three balls, and one burst every 15 s at most.
  const MAXB = 3; let burstAt = -99;   // Suhail, 2 Jan: about half as many balls
  function burst(n, x, y, why) {
    n = Math.min(n, MAXB - inPlay()); if (n <= 0 || T - burstAt < 15) { add(5000); return; } burstAt = T;
    for (let k = 0; k < n; k++) { pending++; later(.3 + k * .35, () => { pending--; balls.push({ x: x + rnd(-6, 6), y, vx: rnd(-160, 160), vy: -rnd(180, 300), z: {}, still: 0, cool: .3, extra: true }); sfx('launch'); }); }
    saveT = Math.max(saveT, 8); flash = .4; pop(why, CORAL, n + ' MORE BALL' + (n > 1 ? 'S' : '') + '! MAYHEM'); sfx('jackpot');
  }
  // ---------- the gorilla's antics: each of his clips does something to the table ----------
  let easeT = 0; const GAP = 7;
  let room = null, sloth = { on: false, x: 0, dir: 1, next: 25 };
  let asleep = false, napT = 0, anticT = 30, anticN = 0, drumT = 0, peel = null, grabCool = 0, warnT = 0;
  const quiet = () => !room && door === 'shut' && !scene.one && !racc.on && !boss && !tilted && state.mode === 'play' && balls.some(b => !b.lane);
  function wake(hit) {
    if (!asleep) return false; asleep = false; napT = 0; scene.base = door === 'shut' ? 'ready' : 'hold';
    if (hit) { act('fright'); const n = 7500 * (job + 1); add(n); pop('WAKEY WAKEY', NANA, String(n)); sfx('squeak'); shake = .3; } return true;
  }
  function slam() {   // he lands: every loose ball jumps, the drop targets fall over, the snails turn round
    if (state.mode !== 'play') return; shake = .5; flash = .25; sfx('gorilla'); sfx('bump', 0);
    let held = 0; for (const b of balls) { if (b.lane) continue; if (T - (b.onFlip || -9) < .25 && (input.left || input.right)) { held++; continue; } b.vx += rnd(140, 300) * (Math.random() < .5 ? -1 : 1); b.vy -= rnd(160, 340); }
    let n = 0; for (const t of drops) if (t.on && t.grp !== 'room') { t.on = false; n++; } later(5, () => { for (const t of drops) t.on = true; }); add(n * 250); pests.forEach(q => { q.dir *= -1; });
    if (held) { add(5000); note('HELD ON!', '5000'); } else pop('GROUND POUND', CORAL, 'EVERYTHING JUMPS');
  }
  function snapshot() {   // the flash freezes every ball for a second; the nearer to him, the better the photo
    if (state.mode !== 'play') return; flash = .6; sfx('bank'); let best = 0;
    for (const b of balls) { if (b.lane) continue; b.frozen = 1; best = Math.max(best, Math.round(Math.max(500, 12000 - Math.hypot(b.x - 113, b.y - 100 - O) * 40) / 500) * 500); }
    if (best) { add(best); pop('SAY CHEESE', CYAN, 'PHOTO BONUS ' + best); }
  }
  function grab() {   // he catches a hard shot, shows off, and hurls it down to the Loading Bay
    pending++; act('flex'); note('GOT IT!', 'HERE IT COMES'); sfx('gorilla');
    later(1.9, () => { pending--; balls.push({ x: rnd(72, 106), y: 548 + O, vx: rnd(-40, 40), vy: 320, z: {}, still: 0, cool: .3 }); add(5000); sfx('launch'); shake = .2; say('THROWN TO THE LOADING BAY', 2); });
  }
  // the hire kit misbehaves: a camera fires a laser across the table, the fog machine hides part of it, the lights go out
  // elemental balls: a glowing orb turns up on the table, and the ball that touches it changes for a while
  const ELEM = { ice: ['GIMBAL', CYAN, 'STEADY BALL: SMOOTH AND SLOW'], zap: ['FLASH GUN', NANA, 'FLASH BALL: NOW YOU SEE IT'], fire: ['STUDIO LIGHT', CORAL, 'HOT BALL: IT ALL PAYS DOUBLE'] }, ELEMS = ['ice', 'fire'], ORBS = ['ice', 'long', 'bag', 'swap', 'fire', 'power', 'short'], PICK = ['ice', 'zap', 'fire', 'long', 'short', 'power', 'swap', 'bag'],
    FLIP = { long: ['ZOOM LENS', GREEN, 'LONG FLIPPERS', 'LONG FLIPPERS'], short: ['WIDE LENS', CORAL, 'TINY FLIPPERS, TRIPLE SCORES', 'TINY FLIPPERS X3'], swap: ['CARD ERROR', CORAL, 'FLIPPERS SWAPPED, TRIPLE SCORES', 'SWAPPED X3'], power: ['PARTY SPEAKER', GREEN, 'FLIPPERS TURNED UP TO 11', 'LOUD FLIPPERS'] };
  function flipFx(k) { fx = { k, until: T + 12 }; if (k === 'swap') swapT = 12; pop(FLIP[k][0], FLIP[k][1], FLIP[k][2]); sfx(k === 'long' || k === 'power' ? 'bank' : 'joke'); flash = .2; }
  function element(k) { elem = { k, until: T + 14, t: T }; pop(ELEM[k][0], ELEM[k][1], ELEM[k][2]); sfx(k === 'zap' ? 'zap' : 'bank'); flash = .2; for (const b of balls) b.zapT = rnd(1, 1.6); }
  function elements(dt) {
    if (elem && T > elem.until) { elem = null; say('THE BALL IS BACK TO NORMAL', 2); }
    if (orb && T > orb.until) orb = null;
    if (fx && T > fx.until) { fx = null; say('FLIPPERS BACK TO NORMAL', 2); }
    { const want = fx?.k === 'long' ? 36 : fx?.k === 'short' ? 19 : 29; FL += Math.max(-.5, Math.min(.5, want - FL)); }
    if (state.mode !== 'play' || tilted) return;
    const free = balls.filter(b => !b.lane);
    if (orb) for (const b of free) if (Math.hypot(b.x - orb.x, b.y - orb.y) < 12) { const k = orb.k; orb = null; add(2000, b.x, b.y - 8); if (k === 'bag') burst(1, b.x, b.y - 6, 'KIT BAG'); else if (ELEM[k]) element(k); else flipFx(k); break; }
    if (!orb && !elem && !fx && free.length && (orbT -= dt) <= 0 && easeT >= GAP) { orbT = rnd(30, 42); easeT = 0; const low = free.reduce((a, b) => b.y > a.y ? b : a), lv = LV.find(d => low.y < 332 + d + O) ?? LOW; if (ORBS[orbN % ORBS.length] === 'bag' && inPlay() > 1) orbN++; orb = { x: rnd(56, 122), y: rnd(226, 258) + lv + O, k: ORBS[orbN++ % ORBS.length], t: T, until: T + 14 }; sfx('lane', 2); }
    if (elem?.k === 'zap') for (const b of free) { if (b.gone > 0) continue; b.zapT = (b.zapT ?? 1.5) - dt; if (b.zapT > 0) continue; b.zapT = rnd(1.8, 3);
      const lv = LV.find(d => b.y < 332 + d + O) ?? LOW; for (let k = 0; k < 10; k++) sparks.push({ x: b.x, y: b.y, vx: rnd(-90, 90), vy: rnd(-90, 90), t: T, life: .3, c: k % 2 ? NANA : CREAM, s: 2 });
      b.x = rnd(44, 134); b.y = rnd(168, 222) + lv + O; b.vx = rnd(-110, 110); b.vy = rnd(30, 110); b.gone = .4; b.z = {}; add(1000, b.x, b.y - 8, 'ZAP'); sfx('zap'); }
  }
  function kitTrouble(dt) {
    if (dark > 0) dark -= dt; if (fog && T > fog.until) fog = null;
    if (laser) { const a = T - laser.t;
      if (a > 1.4 && a < 2.7) for (const b of balls) if (!b.lane && !(b.zap > laser.t) && Math.abs(b.y - laser.y) < 6) { b.zap = T; b.vx = laser.dir * 430; b.vy -= 140; laser.hit = true; shake = .2; sfx('zap'); note('ZAPPED'); }
      if (a >= 2.9) laser = null; else if (a >= 2.7 && !laser.done) { laser.done = true; if (!laser.hit) { add(3000); note('DODGED IT', '3000'); } } }
    if (track) { const a = T - track.t, tb = balls.filter(b => !b.lane && !(b.gone > 0)).reduce((m, b) => !m || Math.abs(b.y - track.gy) < Math.abs(m.y - track.gy) ? b : m, null);
      // the gimbal follows the ball with a crosshair, locks on, then fires its lens at the spot
      if (track.ph === 'aim') { if (tb) { track.cx += (tb.x - track.cx) * Math.min(1, dt * 5); track.cy += (tb.y - track.cy) * Math.min(1, dt * 5); } if (a > track.at) { track.ph = 'lock'; track.at = a + .45; sfx('buzz'); } }
      else if (track.ph === 'lock') { if (a > track.at) { track.ph = 'fire'; track.lx = track.gx + (track.left ? 6 : -6); track.ly = track.gy - 9; sfx('launch'); } }
      else if (track.ph === 'fire') { const dx = track.cx - track.lx, dy = track.cy - track.ly, d = Math.hypot(dx, dy), st = 520 * dt;
        if (d <= st) { let got = false; for (const b of balls) if (!b.lane && Math.hypot(b.x - track.cx, b.y - track.cy) < 13) { const ux = (b.x - track.gx) / (Math.hypot(b.x - track.gx, b.y - track.gy) || 1), uy = (b.y - track.gy) / (Math.hypot(b.x - track.gx, b.y - track.gy) || 1); b.vx = ux * 380 + rnd(-60, 60); b.vy = uy * 380 - 60; got = true; }
          for (let k = 0; k < 10; k++) sparks.push({ x: track.cx, y: track.cy, vx: rnd(-90, 90), vy: rnd(-90, 90), t: T, life: .35, c: k % 2 ? CREAM : CYAN, s: 2 });
          if (got) { track.hits++; shake = .25; sfx('bump', 0); floats.push({ x: track.cx, y: track.cy - 8, s: 'BONK', t: T }); } else sfx('lane', 1);
          if (--track.shots > 0) { track.ph = 'aim'; track.at = a + 1.5; } else { track.ph = 'done'; track.at = a + .7; if (!track.hits) { add(5000); note('LENS DODGED', '5000'); } } }
        else { track.lx += dx / d * st; track.ly += dy / d * st; } }
      else if (a > track.at) track = null; }
    if (state.mode !== 'play' || tilted || laser || fog || track || dark > 0 || !balls.some(b => !b.lane) || (kitT -= dt) > 0 || easeT < GAP) return;
    kitT = rnd(45, 60); easeT = 0; const low = balls.filter(b => !b.lane).reduce((a, b) => b.y > a.y ? b : a), lv = LV.find(d => low.y < 332 + d + O) ?? LOW, k = kitN++ % 4;
    if (k === 0) { laser = { y: 212 + lv + O, t: T, dir: Math.random() < .5 ? 1 : -1, hit: false }; pop('CAMERA LASER', CORAL, 'KEEP OFF THE RED LINE'); sfx('buzz'); }
    else if (k === 1) { fog = { y: 150 + lv + O, until: T + 9, t: T }; pop('FOG MACHINE', LILAC, 'WHERE DID THE BALL GO?'); sfx('spin'); }
    else if (k === 3) { const left = Math.random() < .5, gx = left ? 14 : 164, gy = 176 + lv + O; track = { gx, gy, cx: 89, cy: gy + 40, t: T, ph: 'aim', at: 1.9, shots: 3, hits: 0, left }; pop('GIMBAL LOCK', CORAL, 'IT IS TRACKING YOU. KEEP MOVING'); sfx('buzz'); }
    else { dark = 7.9; pop('LIGHTS OUT', LILAC, 'FOLLOW THE SPOTLIGHT'); sfx('latch'); }
  }
  // one thing at a time (Suhail, 2 Jan): kit trouble, a gorilla antic and a pick-up never overlap, and a calm gap follows each
  function antics(dt) {
    easeT = (room || laser || fog || track || dark > 0 || warnT > 0 || orb || elem || fx || multi || rapid) ? 0 : easeT + dt;
    kitTrouble(dt); elements(dt);
    if (T - chatT > 14 && state.mode === 'play' && balls.some(b => !b.lane)) chat(balls.every(b => b.y > 340 + O) ? 'low' : 'idle');
    if (drumT > 0) drumT -= dt; if (grabCool > 0) grabCool -= dt;
    if (asleep && door !== 'shut') wake(false);
    if (peel) for (const b of balls) if (!b.lane && !(b.slip > T) && Math.hypot(b.x - peel.x, b.y - peel.y) < 8) {
      b.slip = T + .5; b.vx = rnd(230, 330) * (b.vx >= 0 ? 1 : -1); b.vy *= .5; add(300, peel.x, peel.y - 8, 'WHOOPS'); sfx('snail');
      if (--peel.n <= 0) { peel = null; add(1000); say('PEEL KNOCKED AWAY', 2); break; }
    }
    if (warnT > 0) { if ((warnT -= dt) <= 0 && door === 'shut' && !racc.on && state.mode === 'play') { act('pound'); later(1.3, slam); } return; }
    if (asleep || !quiet()) return;
    if ((napT += dt) > 40) { asleep = true; act('doze'); scene.base = 'sleep'; pop('HE FELL ASLEEP', LILAC, 'SCORES HALVED. WAKE HIM UP'); return; }
    if ((anticT -= dt) > 0 || easeT < GAP) return; anticT = rnd(40, 55); easeT = -5; const k = anticN++ % 2;
    if (k === 0) { warnT = 2.2; say('HE IS GOING TO JUMP! HOLD THE BALL ON A FLIPPER', 2.4); sfx('lane', 0); }
    else if (k === 1) { act('banana'); later(2.6, () => { if (state.mode === 'play') { peel = { x: rnd(45, 135), y: rnd(192, 218) + O, n: 2 }; say('BANANA PEEL ON THE TABLE', 2.5); } }); }
  }
  const react = n => { if (door === 'shut' && !scene.one && !racc.on && state.mode === 'play') act(n); };

  function newGame() {
    state.score = 0; state.ball = 1; state.mode = 'play'; balls = []; timers = []; floats = []; popup = null; room = null; sloth = { on: false, x: 0, dir: 1, next: 25 };
    door = 'shut'; doorSeg.on = true; knocks = 0; locked = 0; multi = false; job = 0; kits = 0; bananas = 0; bumps = 0; bonusX = 1;
    gear = [false, false, false, false]; gearDone = 0; rage = 0; frenzy = 0; tiltWarn = 0; laser = null; fog = null; dark = 0; track = null; kitT = 40; kitN = 0; elem = null; fx = null; FL = 29; orb = null; orbT = 20; orbN = Math.random() * 7 | 0; asleep = false; napT = 0; anticT = 30; anticN = 0; drumT = 0; peel = null; grabCool = 0; warnT = 0; tilted = false; extra = 0; usedExtra = false; caughtN = 0;
    combo = 0; comboT = 0; chain = 0; chainT = 0; boss = null; swapT = 0; mission = { on: false, wait: 6 }; myst = { lit: false, next: rnd(12, 20) }; pending = 0; racc = { on: false, t: 0, next: rnd(22, 34) }; for (const t of targets) t.on = true;
    snail = { x: 60, y: 232 + O, dir: 1, alive: true, t: 0, n: 0 }; for (const t of drops) t.on = true; pests.forEach((q, i) => { q.alive = true; q.x = 50 + i * 34; q.dir = 1; }); paradeT = 0; mouse.on = false; mouse.next = rnd(12, 20); drone.on = false; drone.next = rnd(24, 36);
    scene.base = 'ready'; act('fright'); sound?.music(true); sfx('go'); serve(true); chat('start', true); say('JOB 1: ' + JOBS[0], 3);
  }
  function loadRapid() {   // the next ball drops onto the plunger straight away, the square moves, the clock starts
    pending++; const was = band; do band = rnd(.62, .93); while (Math.abs(band - was) < .08); rapidLeft = Math.max(1.6, 3.2 - rapid * .4); rapidPh = Math.random() * 2; flash = .15;
    later(.1, () => { pending--; balls.push({ x: REST_X, y: REST_Y, vx: 0, vy: 0, lane: true, z: {}, still: 0, auto: 0, extra: true }); });
  }
  function serve(fresh, auto) {
    balls.push({ x: REST_X, y: REST_Y, vx: 0, vy: 0, lane: true, z: {}, still: 0, auto: auto ? .5 : 0, fresh });
    band = rnd(.7, .93);   // where on the power bar the skill shot is, this launch
    if (fresh) rapid = 0;
    if (fresh) { if (tilted && scene.base === 'sad') scene.base = 'ready'; tilted = false; tiltWarn = 0; skill = -1; entry = 0; if (!auto) say('HOLD LONGER TO LAUNCH HARDER', 4); }
  }
  const inPlay = () => balls.length + pending;

  function openDoor() {
    if (door !== 'shut' || racc.on) return false;
    door = 'opening'; act('thud'); knocks = 0; say('PIN OK! THE BOX IS OPENING', 3);
    later(1.25, () => { if (door !== 'opening') return; door = 'open'; doorSeg.on = false; scene.base = 'hold'; sfx('latch'); shake = .25; pop('BOX OPEN', GREEN, 'SHOOT THE KIT IN'); });
    return true;
  }
  function shutDoor() {
    if (door !== 'open') return; door = 'closing'; doorSeg.on = true; scene.base = 'ready'; act('pound');
    later(2.05, () => { sfx('slam'); shake = .3; }); later(2.6, () => { door = 'shut'; });
  }
  function enterRoom() {
    room = { t: 25, in: T }; pending++; for (const q of drops) if (q.grp === 'room') q.on = true; pop('BONUS ROOM', NANA, 'KNOCK DOWN ALL THE KIT'); sfx('jackpot'); flash = .5;
    later(1.3, () => { pending--; if (room) balls.push({ x: 98, y: RY + 104 + O, vx: rnd(-50, 50), vy: 40, z: {}, still: 0, cool: .3, room: true }); });
  }
  function tryRoom() {   // for tests only: straight in, from anywhere
    if (room) return; if (state.mode !== 'play') press('start'); if (state.mode !== 'play') return; balls = []; rapid = 0; state.charge = 0; laser = fog = track = orb = null; dark = 0; warnT = 0; enterRoom();
  }
  function leaveRoom(why) {
    if (!room) return; room = null; for (let i = balls.length - 1; i >= 0; i--) if (balls[i].room) balls.splice(i, 1); flash = .3;
    if (why !== 'cleared') note(why === 'time' ? 'TIME UP IN THE BONUS ROOM' : 'OUT OF THE BONUS ROOM', 'BACK TO THE TABLE');
    later(1.2, () => { if (state.mode === 'play' && !inPlay()) { serve(false); saveT = 0; entry = -1; } });
  }
  function eject(k = 0) {
    pending++;
    later(.5 + k * .7, () => { pending--; const right = (ejected++) % 2; balls.push({ x: 64.5, y: 131 + O, vx: right ? rnd(80, 95) : rnd(-18, -4), vy: rnd(170, 200), z: { scoop: true }, still: 0, cool: .6 }); sfx('launch'); });
  }
  function intoBox(b) {
    balls.splice(balls.indexOf(b), 1);
    if (multi) { const n = 20000 * (job + 1); add(n); pop('JACKPOT', NANA, String(n * (frenzy > 0 ? 2 : 1))); sfx('jackpot'); flash = .5; eject(); return; }
    locked++; kits++; shot();
    if (locked < 3) {
      add(10000 * locked); pop('KIT LOCKED ' + locked, GREEN, locked === 2 ? 'ONE MORE FOR MULTIBALL' : 'TWO MORE FOR MULTIBALL'); sfx('lock'); shutDoor();
      if (locked === 1 && !inPlay() && !boss) later(1.2, enterRoom); else if (!inPlay()) later(1.6, () => { if (state.mode === 'play' && !inPlay()) { serve(false); saveT = 0; entry = -1; } });
    } else {
      multi = true; add(25000); sfx('won'); flash = .8; pop('MULTIBALL', CORAL, 'SHOOT THE BOX');
      say('SHOOT THE BOX FOR JACKPOTS', 5); locked = 0; saveT = 10; for (let k = 0; k < 3 - balls.length; k++) eject(k);
    }
  }
  function endMulti() {
    multi = false; shutDoor(); for (const t of targets) t.on = true; say('MULTIBALL OVER. BACK TO THE JOB', 3);
  }
  function bankCheck(t) {
    const set = targets.slice(t.i < 3 ? 0 : 3, t.i < 3 ? 3 : 6);
    if (set.some(q => q.on)) return;
    kits++; add(5000); sfx('bank');
    later(.8, () => { for (const q of set) q.on = true; });
    if (!openDoor()) { note('KIT PACKED', '5000'); } else pop('KIT PACKED', NANA, 'THE BOX IS OPENING');
  }
  function gearCheck() {
    if (!gear.every(Boolean)) return;
    gear = [false, false, false, false]; gearDone++; bonusX = Math.min(6, bonusX + 1); bananas++; add(3000); sfx('bank');
    if (gearDone === 3 && !usedExtra) { usedExtra = true; extra++; pop('EXTRA BALL', GREEN); react('salute'); } else { pop('GEAR!', CYAN, 'BONUS X' + bonusX); react('thumbs'); }
  }

  // every bounce comes through here
  function hit(b, s, v, nx, ny) {
    if (s.kind === 'sling') { if (v < 45) return; b.vx += nx * 150; b.vy += ny * 150; slingT[s.side] = T; slingT.lv = s.lv; add(30); sfx('sling'); return; }
    if (s.kind === 'gorilla') {
      if (v < 30) return; napT = 0; if (wake(true)) { b.vy += 170; return; }
      if (v > 330 && grabCool <= 0 && !boss && door === 'shut' && !racc.on && !tilted) { grabCool = 25; b.grab = true; shot(); did('gorilla'); return; }
      b.vy += 170; b.vx += rnd(-70, 70); shot(); add(300, b.x, b.y + 8); sfx('gorilla'); shake = Math.max(shake, .12); did('gorilla');
      if (frenzy <= 0 && ++rage >= 5) { rage = 0; frenzy = 20; add(2500); pop('GORILLA RAGE', CORAL, 'ALL SCORES DOUBLE'); sfx('rage'); react('chest'); } else react(Math.random() < .5 ? 'flex' : 'chest');
      return;
    }
    if (s.kind === 'door') {
      if (v < 30) return;
      const f = raccFrame();
      if (racc.on && f >= 4 && f <= 10) { racc.on = false; racc.next = rnd(30, 50); act('caught'); caughtN++; shot(); add(15000); if (caughtN >= 3) prize('pinball-raccoon'); say('GOT HIM! OUT YOU COME', 3); pop('CAUGHT HIM', NANA, 'RACCOON 15000'); sfx('joke'); flash = .4; return; }
      if (door !== 'shut' || scene.one === 'caught') return;
      knocks++; shot(); add(250, b.x, b.y + 8, 'KNOCK'); sfx('knock', knocks);
      if (knocks >= 4) openDoor(); else say('KNOCK ' + knocks + ' OF 4, OR PACK A KIT', 2.2);
      return;
    }
    if (s.kind === 'drop') {
      s.on = false; shot(); add(750, (s.x1 + s.x2) / 2, (s.y1 + s.y2) / 2 - 8); sfx('target', drops.indexOf(s) % 6);
      if (s.grp === 'room') add(5000);
      const set = drops.filter(q => q.grp === s.grp); if (set.some(q => q.on)) return;
      if (s.grp === 'room') { const n = 50000 * (job + 1); add(n); pop('ROOM CLEARED', NANA, String(n)); sfx('jackpot'); react('thumbs'); later(.9, () => leaveRoom('cleared')); return; }
      later(1, () => { for (const q of set) q.on = true; }); sfx('bank');
      if (s.grp === 'rec') { add(8000); pop('KIT WALL DOWN', CORAL, 'MYSTERY BANANA IS LIT'); myst.lit = true; } else { add(8000); saveT = Math.max(saveT, 15); burst(1, 89, 570 + O, 'CASES BURST OPEN'); }
      return;
    }
    if (s.kind === 'target') {
      s.on = false; shot(); add(500, s.ix, s.iy - 10); did('kit'); sfx('target', s.i); say(KITNAME[s.i] + ' PACKED', 1.8);
            bankCheck(s); return;
    }
    if (v > 140) sfx('wall');
  }

  function collide(b, s) {
    const dx = s.x2 - s.x1, dy = s.y2 - s.y1; let t = ((b.x - s.x1) * dx + (b.y - s.y1) * dy) / (dx * dx + dy * dy); t = t < 0 ? 0 : t > 1 ? 1 : t;
    const qx = s.x1 + dx * t, qy = s.y1 + dy * t; let nx = b.x - qx, ny = b.y - qy; const d2 = nx * nx + ny * ny;
    if (d2 >= R * R || d2 === 0) return;
    if (s.oneway && (dx * (b.y - s.y1) - dy * (b.x - s.x1)) * s.oneway < 0) return;
    const d = Math.sqrt(d2); nx /= d; ny /= d; b.x = qx + nx * R; b.y = qy + ny * R;
    const vn = b.vx * nx + b.vy * ny; if (vn >= 0) return;
    const e = -vn < 45 ? 0 : s.e; b.vx -= (1 + e) * vn * nx; b.vy -= (1 + e) * vn * ny; hit(b, s, -vn, nx, ny);
  }
  function round(b, c, rr, kick, fn) {
    let nx = b.x - c.x, ny = b.y - c.y; const d = Math.hypot(nx, ny), sum = R + rr; if (d >= sum || d === 0) return false;
    nx /= d; ny /= d; b.x = c.x + nx * sum; b.y = c.y + ny * sum;
    let vn = b.vx * nx + b.vy * ny; if (vn < 0) { b.vx -= 1.3 * vn * nx; b.vy -= 1.3 * vn * ny; vn = -.3 * vn; }
    if (kick && vn < kick) { b.vx += (kick - vn) * nx; b.vy += (kick - vn) * ny; }
    fn?.(); return true;
  }
  function flipHit(b, f) {
    const cx = f.dir * Math.cos(f.a), cy = Math.sin(f.a); let t = ((b.x - f.px) * cx + (b.y - f.py) * cy) / FL; t = t < 0 ? 0 : t > 1 ? 1 : t;
    const s = t * FL, qx = f.px + cx * s, qy = f.py + cy * s; let nx = b.x - qx, ny = b.y - qy; const d = Math.hypot(nx, ny), sum = R + 3.4 - t;
    if (d >= sum || d === 0) return;
    nx /= d; ny /= d; b.x = qx + nx * sum; b.y = qy + ny * sum; if (f.a < .2) b.onFlip = T;
    const vx = b.vx + f.dir * Math.sin(f.a) * s * f.w, vy = b.vy - Math.cos(f.a) * s * f.w, vn = vx * nx + vy * ny;
    if (vn >= 0) return; const e = -vn < 60 ? 0 : .3; b.vx -= (1 + e) * vn * nx; b.vy -= (1 + e) * vn * ny;
  }
  const inside = (b, z) => b.x > z[0] && b.x < z[2] && b.y > z[1] && b.y < z[3];
  function sense(b) {
    for (const k in zones) {
      const now = inside(b, zones[k]); if (now === !!b.z[k]) continue; b.z[k] = now; if (now && k === 'lane') b.lane = true; if (!now) { if (k === 'lane' && b.lane && b.y < 90 + O) { b.lane = false; if (b.fresh && !entry) { entry = T; saveT = 12; } else if (entry === -1) { entry = T; saveT = Math.max(saveT, 5); } } continue; }
      if (k[0] === 'g') { const i = +k[1]; add(200); if (!gear[i]) { gear[i] = true; sfx('lane', i); gearCheck(); } else sfx('lane', i); }
      else if (k === 'spin') { spin.w += b.vy / 55; if (b.vy < 0) b.orb = { s: 'L', t: T }; else orbit(b, 'R'); }
      else if (k === 'right') { if (b.vy < 0) b.orb = { s: 'R', t: T }; else orbit(b, 'L'); }
      else if (k === 'top') mystery();
      else if (k[0] === 'v') {   // a vine lift: up one level, thrown out over the flippers above
        const left = k[1] === 'l', up = k[2] === '1' ? 0 : 190; add(500); shot(); sfx('orbit', 2); sfx('launch'); say('VINE LIFT! GOING UP', 1.8);
        b.x = left ? 26 : 152; b.y = 236 + up + O; b.vx = left ? rnd(70, 120) : -rnd(70, 120); b.vy = -rnd(300, 360); b.z = {}; liftT = T; chat('lift'); break;
      }
      else if (k === 'scoop' && door === 'open' && !(b.cool > 0)) { intoBox(b); return true; }
    }
  }
  function orbit(b, from) {
    if (b.orb?.s !== from || T - b.orb.t > 3) return; b.orb = null;
    combo = T < comboT ? combo + 1 : 1; comboT = T + 7; bananas++; shot(); did('loop'); const n = 2000 * combo; add(n); sfx('orbit', combo);
    pop(combo > 1 ? 'LOOP X' + combo : 'LOOP', CYAN, String(n * (frenzy > 0 ? 2 : 1)));
  }
  function drained(b) {
    balls.splice(balls.indexOf(b), 1);
    if (multi && saveT > 0 && !tilted) { eject(); return; }
    if (multi) { if (inPlay() <= 1) endMulti(); if (inPlay() >= 1) return; }
    if (inPlay() > 0) return;
    if (saveT > 0 && !tilted) { pop('BALL SAVED', GREEN, 'LAUNCH IT AGAIN'); sfx('lane', 3); serve(false); return; }
    sfx('drain'); sound?.music(false); react('shrug'); state.mode = 'bonus'; chat('drain', true);
    const rows = tilted ? [['TILT', 'NO BONUS']] : [['KITS ' + kits, kits * 1000], ['BANANAS ' + bananas, bananas * 500], ['BUMPERS ' + bumps, bumps * 20], ['RACCOONS ' + caughtN, caughtN * 2000]];
    const sum = tilted ? 0 : rows.reduce((a, r) => a + r[1], 0) * bonusX * (job + 1);
    bonus = { rows, sum, t: T, x: bonusX * (job + 1), paid: false };
  }
  function afterBonus() {
    if (!bonus.paid) { state.score += bonus.sum; bonus.paid = true; }
    bonus = null; bonusX = 1; bumps = 0; frenzy = 0; rage = 0; saveT = 0;
    if (extra > 0) { extra--; pop('SHOOT AGAIN', GREEN); } else state.ball++;
    if (state.ball > 3) return gameOver();
    state.mode = 'play'; sound?.music(true); serve(true);
  }
  function gameOver() {
    sound?.music(false); sfx('over'); chat('over', true); scene.base = 'sad'; act('sit'); if (door === 'open') { door = 'shut'; doorSeg.on = true; }
    racc.on = false; mouse.on = false; drone.on = false; attractT = 0;
    if (state.score > best[best.length - 1][1]) { state.mode = 'name'; name = { s: ['A', 'A', 'A'], i: 0 }; } else state.mode = 'over';
  }
  function nudge() {
    if (state.mode !== 'play' || tilted) return;
    for (const b of balls) if (!b.lane) { b.vy -= 95; b.vx += rnd(-55, 55); }
    shake = .2; sfx('nudge'); tiltWarn += 1;
    if (tiltWarn > 2.6) { tilted = true; saveT = 0; frenzy = 0; pop('TILT', CORAL, 'HANDS OFF THE MACHINE'); sfx('tilt'); asleep = false; act('sit'); scene.base = 'sad'; say('HE PLAYS THE BLUES UNTIL THIS BALL IS GONE', 4); } else if (tiltWarn > 1.6) say('CAREFUL! ONE MORE AND IT TILTS', 2);
  }
  const raccFrame = () => { if (!racc.on) return -1; const f = racc.t * 6; return f < 7 ? f | 0 : racc.t < 6.5 ? [6, 7, 8, 9, 8, 7][((racc.t - 7 / 6) * 4 | 0) % 6] : Math.min(15, 10 + ((racc.t - 6.5) * 6 | 0)); };

  function critters(dt) {
    // the snail plods across the middle
    if (snail.alive) { snail.x += snail.dir * 7 * dt; if (snail.x > 140) snail.dir = -1; if (snail.x < 36) snail.dir = 1; }
    else if ((snail.t -= dt) <= 0) { snail.alive = true; snail.dir = Math.random() < .5 ? 1 : -1; snail.x = snail.dir > 0 ? 36 : 140; }
    // the sloth wheels a flight case across the Loading Bay, very slowly; bump him and he signs for the delivery
    if (sloth.on) { sloth.x += sloth.dir * 9 * dt; if (sloth.x < 28 || sloth.x > 150) { sloth.on = false; sloth.next = rnd(30, 45); } }
    else if (!room && balls.some(b => !b.lane && b.y > 522 + O) && (sloth.next -= dt) <= 0) { sloth.on = true; sloth.dir = Math.random() < .5 ? 1 : -1; sloth.x = sloth.dir > 0 ? 30 : 148; sloth.y = 552 + O; say('A DELIVERY IS CROSSING THE LOADING BAY', 2.5); }
    if (mouse.on) { mouse.x += mouse.dir * 46 * dt; if (mouse.x < -14 || mouse.x > 180) { mouse.on = false; mouse.next = rnd(16, 28); } }
    else if (!multi && (mouse.next -= dt) <= 0) { mouse.on = true; mouse.dir = Math.random() < .5 ? 1 : -1; mouse.x = mouse.dir > 0 ? 8 : 170; say('A MOUSE HAS YOUR BANANA', 2.5); sfx('squeak'); }
    if (drone.on) { drone.t += dt; const k = Math.min(1, drone.t / 1.5, (11 - drone.t) / 1.5); drone.x = -20 + 68 * k + Math.sin(drone.t * 1.3) * 12 * k; drone.y = 176 + O + Math.sin(drone.t * 2.1) * 7; if (drone.t > 11) { drone.on = false; drone.next = rnd(28, 44); } }
    else if ((drone.next -= dt) <= 0) { drone.on = true; drone.t = 0; say('DRONE OVER THE TABLE', 2.5); sfx('buzz'); }
    { // the lower bumpers never keep still: the flight cases circle, the mushrooms sway. A drum solo speeds them up.
      const sp = drumT > 0 ? 2.6 : 1; bumpT += dt * sp;
      for (const c of bumpers) { if (c.i < 3) continue; if (c.i < 6) { const a = bumpT * .5 + (c.i - 3) * 2.094; c.x = 89 + Math.cos(a) * 30; c.y = 592 + O + Math.sin(a) * 19; } else c.x = c.bx + Math.sin(bumpT * .8 + c.i) * 15; }
    }
    const anyUp = pests.some(q => q.alive);
    if (anyUp) { for (const q of pests) q.x += q.dir * 14 * dt; const xs = pests.filter(q => q.alive).map(q => q.x); if (Math.max(...xs) > 150) pests.forEach(q => q.dir = -1); if (Math.min(...xs) < 28) pests.forEach(q => q.dir = 1); }
    else if ((paradeT -= dt) <= 0) pests.forEach((q, i) => { q.alive = true; q.x = 50 + i * 34; });
    for (const b of balls) for (const q of pests) if (q.alive && round(b, q, 6, 130)) {
      q.alive = false; shot(); did('snail'); add(1500, q.x, q.y - 8, ['RIBBIT', 'SQUAWK', 'CUT!'][pests.indexOf(q)]); sfx(['snail', 'banana', 'lane'][pests.indexOf(q)]); for (let k = 0; k < 8; k++) sparks.push({ x: q.x, y: q.y, vx: rnd(-70, 70), vy: rnd(-90, 10), t: T, life: .4, c: [GREEN, NANA, CREAM][pests.indexOf(q)], s: 2 });
      if (!pests.some(z => z.alive)) { paradeT = 12; add(10000); burst(2, 89, 400 + O, 'STAMPEDE'); }
    }
    for (const b of balls) {
      if (snail.alive && round(b, snail, 6, 120)) { snail.alive = false; snail.t = 14; snail.n++; shot(); did('snail'); add(1000 + snail.n * 1000, snail.x, snail.y - 8); sfx('snail'); say('SNAIL MAIL!', 2); }
      if (sloth.on && round(b, sloth, 10, 120)) { sloth.on = false; sloth.next = rnd(30, 45); shot(); add(7500, sloth.x, sloth.y - 12); saveT = Math.max(saveT, 12); sfx('bank'); note('SPECIAL DELIVERY', 'BALL SAVER ON'); }
      if (mouse.on && round(b, mouse, 6, 100)) { mouse.on = false; mouse.next = rnd(18, 30); bananas += 2; shot(); did('mouse'); add(5000, mouse.x, mouse.y - 8); sfx('banana'); note('BANANA BACK', '5000'); }
      if (drone.on && drone.t > 1 && round(b, drone, 8, 150)) { drone.on = false; drone.next = rnd(30, 46); shot(); did('drone'); add(7500, drone.x, drone.y - 8); saveT = Math.max(saveT, 15); sfx('zap'); pop('DRONE DOWN', CYAN, 'BALL SAVER ON'); }
    }
  }

  function physics() {
    const dt = 1 / 60 / SUB, live = state.mode === 'play' && !tilted;
    for (let n = 0; n < SUB; n++) {
      for (const f of flips) { const want = live && ((f.dir > 0) !== (swapT > 0) ? input.left : input.right) ? UP : REST, sp = want < f.a ? (fx?.k === 'power' ? -40 : -27) : 16; const a = sp < 0 ? Math.max(want, f.a + sp * dt) : Math.min(want, f.a + sp * dt); f.w = (a - f.a) / dt; f.a = a; }
      if (state.mode !== 'play') continue;
      for (let i = balls.length - 1; i >= 0; i--) {
        const b = balls[i]; if (b.cool > 0) b.cool -= dt; if (b.frozen > 0) { b.frozen -= dt; continue; } if (b.gone > 0) { b.gone -= dt; continue; }
        const icy = elem?.k === 'ice' && !b.lane; b.vy += (b.lane || icy ? G * .5 : G) * dt; b.vx -= b.vx * .16 * dt; b.vy -= b.vy * .16 * dt;
        const v = Math.hypot(b.vx, b.vy), vm = b.lane ? 900 : icy ? 340 : VMAX; if (v > vm) { b.vx *= vm / v; b.vy *= vm / v; }
        const py = b.y; b.x += b.vx * dt; b.y += b.vy * dt;
        if (!b.lane) for (const d of [0, 190]) if (py < 336 + d + O && b.y >= 336 + d + O && Math.abs(b.vx) < 50) b.vx = (Math.random() < .5 ? -1 : 1) * rnd(70, 120);   // a ball that falls to the next table never drops dead straight into its drain
        for (const s of segs) if (s.on) collide(b, s);
        if (b.grab) { balls.splice(i, 1); grab(); continue; }
        for (const c of bumpers) round(b, c, c.r, 190, () => { c.t = T; bumps++; add(drumT > 0 ? 500 : 100); did('bump'); sfx('bump', bumpers.indexOf(c)); });
        for (const f of flips) flipHit(b, f);
        for (let j = 0; j < i; j++) { const o = balls[j], dx = b.x - o.x, dy = b.y - o.y, d = Math.hypot(dx, dy); if (d < 2 * R && d > 0) { const nx = dx / d, ny = dy / d, p = (b.vx - o.vx) * nx + (b.vy - o.vy) * ny, m = (2 * R - d) / 2; b.x += nx * m; b.y += ny * m; o.x -= nx * m; o.y -= ny * m; if (p < 0) { b.vx -= p * nx; b.vy -= p * ny; o.vx += p * nx; o.vy += p * ny; } } }
        if (door === 'open' && b.vy < 0 && b.y < 150 + O && b.y > 124 + O && Math.abs(b.x - 64.5) < 16) b.vx += (64.5 - b.x) * 9 * dt; // a little help into the box
        if (sense(b)) continue;
        if (b.room) { if (b.y > RY + 300 + O || b.y < RY || b.x < 20 || b.x > 176) { leaveRoom('out'); break; } }
        else if (b.y > H + 12 || !(b.x > -20 && b.x < W + 20 && b.y > -20)) drained(b);
      }
    }
  }

  function play(dt) {
    const L = input.left && !was.left, Rr = input.right && !was.right;
    if (!tilted) {
      if (L) { sfx('flip'); gear.push(gear.shift()); } if (Rr) { sfx('flip'); gear.unshift(gear.pop()); }
    }
    // the plunger
    const wait = balls.find(b => b.lane && b.y > REST_Y - 3 && Math.abs(b.vy) < 25);
    state.atPlunger = !!wait && !wait.auto;
    if (wait?.auto) { if ((wait.auto -= dt) <= 0) { wait.auto = 0; wait.vy = -rnd(720, 760); sfx('launch'); } }
    else if (wait && rapid) {   // rapid fire: the bar runs by itself, a tap fires, and there isn't long
      rapidPh += dt * (1.5 + .45 * rapid); const tri = rapidPh % 2; state.charge = .55 + .45 * (tri < 1 ? tri : 2 - tri); rapidLeft -= dt; charging = false;
      const tap = input.plunge && !plungeWas, late = rapidLeft <= 0;
      if (tap || late) { wait.vy = -rnd(720, 760); sfx('launch'); const hit = tap && Math.abs(state.charge - band) < .07;
        if (hit && rapid < 2 && inPlay() < MAXB) { add(2500 * rapid); sfx('bank'); rapid++; loadRapid(); }
        else { if (hit) add(2500 * rapid); pop('RAPID FIRE', CORAL, (hit ? rapid + 1 : rapid) + ' BALLS! MAYHEM'); sfx('jackpot'); rapid = 0; state.charge = 0; } } }
    else if (wait) { if (input.plunge) { charging = true; state.charge = Math.min(1, state.charge + dt / 1.3); } else if (charging) { wait.vy = -(500 + 270 * state.charge); if (Math.abs(state.charge - band) < .055) { const n = 10000 * (job + 1); add(n); pop('SKILL SHOT', CYAN, String(n)); react('thumbs'); sfx('bank'); saveT = Math.max(saveT, 8);
        // rapid fire: nail the square and another ball loads at once, with the square somewhere new and a quicker bar
        if (inPlay() < MAXB) { rapid = 1; loadRapid(); chat('rapid', true); } }   // a short pull doesn't get out of the lane, a full one goes right round the arch
      charging = false; state.charge = 0; sfx('launch'); } }
    else { charging = false; if (!rapid) state.charge = 0; }
    plungeWas = input.plunge;
    if (swapT > 0) swapT -= dt; if (!myst.lit && (myst.next -= dt) <= 0) { myst.lit = true; say('MYSTERY BANANA IS LIT: SHOOT THE TOP', 3); }
    if (room) { if (balls.some(b => b.room) && (room.t -= dt) <= 0) leaveRoom('time'); } else missions(dt);
    if (state.score >= 1e6) prize('pinball-100k'); if (state.score >= 3e6) prize('pinball-300k'); if (state.score >= 8e6) prize('pinball-750k');
    physics(); critters(dt); antics(dt);
    for (const b of balls) { // free a ball that has come to rest somewhere it shouldn't
      const slow = Math.hypot(b.vx, b.vy) < 9 && !(b.lane && b.y > REST_Y - 4) && T - (b.onFlip || -9) > .3; b.still = slow ? b.still + dt : 0;
      if (b.still > 2.5) { b.vx += rnd(-90, 90); b.vy -= rnd(60, 140); b.still = 0; }
    }
    if (saveT > 0 && entry > 0) saveT -= dt; if (frenzy > 0) frenzy -= dt; tiltWarn = Math.max(0, tiltWarn - dt / 3);
    spin.a += spin.w * dt * 6.28; const ticks = Math.floor(spin.a / 3.14); if (ticks !== spin.n) { spin.n = ticks; if (Math.abs(spin.w) > .4) { add(100); sfx('spin'); } } spin.w *= Math.exp(-1.1 * dt);
    if (racc.on) { racc.t += dt; if (raccFrame() >= 15 && racc.t > 7.4) { racc.on = false; racc.next = rnd(28, 46); say('THE RACCOON GOT AWAY', 2.5); } }
    else if (door === 'shut' && !scene.one && !multi && !tilted && balls.some(b => !b.lane) && (racc.next -= dt) <= 0) { racc.on = true; racc.t = 0; say('RACCOON! HIT THE DOOR', 4); sfx('squeak'); }
    if (tilted && scene.one === 'stop' && scene.t > 2.5) scene.t = 1;
  }

  function step() {
    const dt = 1 / 60; T += dt;
    for (let i = timers.length - 1; i >= 0; i--) if (timers[i].t <= T) timers.splice(i, 1)[0].fn();
    if (state.mode === 'play') play(dt); else physics();
    if (state.mode === 'bonus' && T - bonus.t > 3.2) afterBonus();
    if (state.mode === 'over' || state.mode === 'attract') attractT += dt;
    if (scene.one) { scene.t += dt; if (scene.t * 6 >= art.clips[scene.one].length) scene.one = null; } else scene.bt += dt;
    if (shake > 0) shake -= dt; if (flash > 0) flash -= dt;
    was = { left: input.left, right: input.right };
  }

  function press(k) {
    const m = state.mode;
    if (k === 'pause') { if (m === 'play') { state.mode = 'paused'; sound?.music(false); } else if (m === 'paused') { state.mode = 'play'; sound?.music(true); } return; }
    if (m === 'paused') { if (k === 'start') press('pause'); return; }
    if (m === 'name') {
      const A = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', c = A.indexOf(name.s[name.i]);
      if (k === 'left') { name.s[name.i] = A[(c + 25) % 26]; sfx('lane', 0); } else if (k === 'right') { name.s[name.i] = A[(c + 1) % 26]; sfx('lane', 1); }
      else if (k === 'start') { sfx('target', name.i); if (++name.i > 2) { best.push([name.s.join(''), state.score]); best.sort((a, b) => b[1] - a[1]); best = best.slice(0, 5); try { store?.setItem('gbpin.scores', JSON.stringify(best)); } catch {} state.mode = 'over'; attractT = 3.5; } }
      return;
    }
    if (k === 'start') { if (m === 'attract' || (m === 'over' && attractT > .8)) newGame(); else if (m === 'bonus' && T - bonus.t > .6) afterBonus(); }
    if (k === 'nudge') nudge();
  }

  // ---------- drawing ----------
  function capsule(f, grow, c) { const cx = f.dir * Math.cos(f.a), cy = Math.sin(f.a); for (let s = 0; s <= FL; s += 1) disc(f.px + cx * s, f.py + cy * s, 3 - s / FL + grow, c); }
  function draw() {
    const sx = shake > 0 && !calm ? Math.round(Math.sin(T * 90) * 1.5) : 0;
    { // the window sits on the table the lowest ball is on, with that table's flippers near the bottom, and lifts to follow a ball that climbs out of it
      if (!room && camY > H - VH) camY = H - VH;
      const low = balls.reduce((a, b) => !a || b.y > a.y ? b : a, null); let aim = camY;
      if (low) { const lv = LV.find(d => low.y < 332 + d + O) ?? LOW; aim = 340 + lv + O - VH; if (low.y < aim + 70) aim = low.y - 70; if (low.y > aim + VH - 24) aim = low.y - VH + 24; }
      else if (state.mode !== 'play' && state.mode !== 'bonus' && state.mode !== 'paused') aim = (Math.sin(T * .25) * .5 + .5) * (H - VH);
      aim = Math.max(0, Math.min(H - VH, aim)); if (room) camY = aim = RY + O - Math.max(0, VH - 300 >> 1); const gap = aim - camY; camY += Math.abs(gap) < .5 ? gap : gap * (low ? .16 : .03); }
    const cy = Math.round(camY);
    g.setTransform(1, 0, 0, 1, 0, 0); if (room) { rect(0, 0, W, VH, '#0c0826'); if (pics.room) g.drawImage(pics.room, sx, RY + O - cy); else { rect(44 + sx, RY + 51 + O - cy, 108, 237, '#24164f'); } } else g.drawImage(bg, sx, -cy); g.translate(sx, -cy);
    const blink = (T * 4 | 0) % 2 === 0, fast = (T * 8 | 0) % 2 === 0, playing = state.mode === 'play' || state.mode === 'paused' || state.mode === 'bonus';
    // lights set into the floor
    targets.forEach((t, i) => { const lit = playing ? !t.on || (skill === t.i && blink) : ((T * 3 | 0) + i) % 3 === 0; if (lit) { disc(t.ix, t.iy, 9, skill === t.i && t.on ? CYAN : NANA); disc(t.ix, t.iy, 8, '#2a1c8f'); } mid(KIT[t.i] + (lit ? '' : '_off'), t.ix, t.iy); });
    for (let i = 0; i < 2; i++) { if (locked > i) { disc(51 + i * 27, 139 + O, 6, GREEN); disc(51 + i * 27, 139 + O, 5, '#150c3c'); } mid(door === 'open' && blink ? 'unlock' : locked > i ? 'lock' : 'lock_off', 51 + i * 27, 139 + O); }
    if (door === 'open') for (let k = 0; k < 3; k++) if (((T * 6 | 0) + k) % 3 === 0) { const y = 166 - k * 8 + O; for (let j = 0; j < 4; j++) { rect(64 - j, y + j, 1, 2, GREEN); rect(64 + j, y + j, 1, 2, GREEN); } }
    'GEAR'.split('').forEach((ch, i) => { const x = [8, 22, 149, 163][i]; rect(x, 252 + LOW + O, 7, 9, gear[i] ? NANA : '#2a1c6e'); tiny(ch, x + 2, 254 + LOW + O, gear[i] ? INK : LILAC); });
    for (let i = 0; i < 5; i++) rect(96 + i * 8, 129 + O, 5, 3, frenzy > 0 ? (fast ? CORAL : NANA) : i < rage ? CORAL : '#2a1c6e');
    if (playing && saveT > 0 && (saveT > 3 || fast)) { rect(77, 322 + LOW + O, 25, 9, GREEN); tiny('SAVED', 80, 324 + LOW + O, INK); }
    if (T < comboT && blink) for (const x of [30, 162]) for (let j = 0; j < 4; j++) { rect(x - j, 132 + O + j, 1, 2, CYAN); rect(x + j, 132 + O + j, 1, 2, CYAN); }
    tiny('X' + bonusX * (job + 1), 83, 300 + LOW + O, DIM); if (extra > 0) tiny('EXTRA', 80, 308 + LOW + O, GREEN);
    for (const t of drops) { const cx = Math.round((t.x1 + t.x2) / 2), cy = Math.round((t.y1 + t.y2) / 2), wall = t.grp === 'rec';
      if (t.on) { g.fillStyle = wall ? CORAL : CYAN; const n = 10; for (let k = 0; k <= n; k++) g.fillRect(Math.round(t.x1 + (t.x2 - t.x1) * k / n) - 1, Math.round(t.y1 + (t.y2 - t.y1) * k / n) - 1, 3, 3); }
      mid(t.ch === 'reel' ? (t.on ? 'reel_lit' : 'reel') : t.ch + (t.on ? '' : '_off'), wall ? (t.x1 < 90 ? cx + 11 : cx - 11) : cx, wall ? cy : cy - 11); }
    pests.forEach((q, i) => { if (!q.alive) return; if (!pics.critters) { mid('snail' + ((T * 6 | 0) % 8), q.x, q.y - 3, q.dir < 0); return; }
      // a frog that hops, a toucan that flaps, a little monkey with a clapperboard
      const ph = (T * (i === 0 ? 1.6 : i === 1 ? 3 : 5) + i * .3) % 1, fr = i === 0 ? (ph < .45 ? 1 : 0) : ph < .5 ? 1 : 0, up = i === 0 ? (ph < .45 ? Math.round(Math.sin(ph / .45 * Math.PI) * 7) : 0) : i === 1 ? (fr ? 2 : 0) : (fr ? 1 : 0), x = Math.round(q.x) - 15, y = Math.round(q.y) - 19 - up;
      if (q.dir < 0) { g.save(); g.translate(x + 30, y); g.scale(-1, 1); g.drawImage(pics.critters, (i * 2 + fr) * 30, 0, 30, 26, 0, 0, 30, 26); g.restore(); } else g.drawImage(pics.critters, (i * 2 + fr) * 30, 0, 30, 26, x, y, 30, 26); });
    for (const [zx, zy] of [[7, 358], [158, 358], [7, 548], [158, 548]]) { rect(zx, zy + O, 13, 12, '#05030f'); rect(zx + 5, zy + 2 + O + ((T * 8 | 0) % 3) * 3, 3, 2, T - liftT < .4 ? CREAM : GREEN); }
    if (peel) mid('nana', peel.x, peel.y + (fast ? 0 : 1));
    if (myst?.lit) mid('nana', 94, 28 + O + Math.round(Math.sin(T * 6) * 2));
    // targets, door, spinner
    for (const t of targets) if (t.on) { g.fillStyle = skill === t.i && playing && fast ? CYAN : NANA; const n = 10; for (let k = 0; k <= n; k++) g.fillRect(Math.round(t.x1 + (t.x2 - t.x1) * k / n) - 1, Math.round(t.y1 + (t.y2 - t.y1) * k / n) - 1, 3, 2); }
    if (doorSeg.on) rect(56, 124 + O, 18, 2, racc.on && fast ? CORAL : door === 'shut' && knocks ? NANA : LILAC); else rect(57, 111 + O, 16, 13, '#05030f');
    for (let i = 0; i < 4; i++) if (door === 'shut' && i < knocks) rect(58 + i * 4, 127 + O, 2, 2, NANA);
    { const h = Math.round(Math.abs(Math.cos(spin.a)) * 4) + 1; rect(11, 110 + O - (h >> 1), 22, h, Math.sin(spin.a) > 0 ? NANA : CORAL); rect(9, 109 + O, 2, 3, WALL); rect(33, 109 + O, 2, 3, WALL); }
    for (const m of [1, -1]) if (T - slingT[m] < .12) { const X = x => m > 0 ? x : 178 - x; g.fillStyle = NANA; for (let k = 0; k <= 20; k++) g.fillRect(Math.round(X(33 + 18 * k / 20) + m * 1), Math.round(248 + (slingT.lv || 0) + O + 38 * k / 20), 2, 2); }
    if (!lift) for (const c of bumpers) { const lit = T - c.t < .12 || (!playing && ((T * 3 | 0) + bumpers.indexOf(c)) % 3 === 0), pic = c.i >= 6 ? pics.mush : c.i >= 3 ? pics.case : null;
      if (pic) { disc(c.x, c.y + 2, 11, '#0c0628'); if (lit || (drumT > 0 && fast)) disc(c.x, c.y, 12, CREAM); g.drawImage(pic, Math.round(c.x) - 10, Math.round(c.y) - 10 - (lit ? 1 : 0)); continue; } disc(c.x, c.y, lit ? 11 : 10, INK); disc(c.x, c.y, lit ? 10 : 9, lit ? CREAM : NANA); disc(c.x, c.y, 7, lit ? NANA : '#2a1c8f'); mid(lit ? 'reel_lit' : 'reel', c.x, c.y); }
    if (!lift) {
      drawScene(g, DX, DY);
      if (snail.alive) mid('snail' + ((T * 6 | 0) % 8), snail.x, snail.y - 3, snail.dir < 0);
      if (sloth.on && pics.sloth) { const fr = (T * 2.5 | 0) % 2, x = Math.round(sloth.x - 17), y = Math.round(sloth.y - 22 + (fr ? 0 : -1)); if (sloth.dir > 0) { g.save(); g.translate(x + 34, y); g.scale(-1, 1); g.drawImage(pics.sloth, fr * 34, 0, 34, 32, 0, 0, 34, 32); g.restore(); } else g.drawImage(pics.sloth, fr * 34, 0, 34, 32, x, y, 34, 32); }
      if (mouse.on) mid('mouse' + ((T * 12 | 0) % 8), mouse.x - mouse.dir * 5, mouse.y - 2, mouse.dir < 0);
    }
    if (drone.on) { rect(drone.x - 6, drone.y + 12, 12, 2, '#0e0730'); if (!lift) mid('drone' + ((T * 14 | 0) % 8), drone.x, drone.y - 2); }
    // plunger, flippers, balls
    { const d = Math.round(state.charge * 9); rect(177, 327 + LOW + O + d, 6, 12, LILAC); rect(175, 326 + LOW + O + d, 10, 2, CORAL); }
    if (!lift) for (const f of flips) { capsule(f, 1, INK); capsule(f, 0, tilted ? '#8a84a8' : fx && (T * 8 | 0) % 4 === 0 ? CREAM : fx ? FLIP[fx.k][1] : swapT > 0 ? CORAL : NANA); disc(f.px, f.py, 1, CORAL); }
    { // what the ball is doing shows on the ball: on fire in a big combo or drum solo, sparks in a small one, ice when frozen, purple for the mayhem balls
      const hot = (T < chainT && chain >= 4) || drumT > 0 || frenzy > 0 || elem?.k === 'fire', warm = T < chainT && chain >= 2;
      for (const b of balls) { const v = Math.hypot(b.vx, b.vy); if (b.lane || calm) continue;
        if (hot && v > 40) for (let k = 0; k < 2; k++) sparks.push({ x: b.x + rnd(-3, 3), y: b.y + rnd(-3, 3), vx: -b.vx * .08 + rnd(-14, 14), vy: -b.vy * .08 - rnd(10, 40), t: T, life: rnd(.25, .5), c: [CORAL, '#ff9a3d', NANA][Math.random() * 3 | 0], s: 2 });
        else if ((warm || b.extra || T - liftT < .8) && v > 60 && fast) sparks.push({ x: b.x, y: b.y, vx: rnd(-20, 20), vy: rnd(-20, 20), t: T, life: .35, c: b.extra ? LILAC : T - liftT < .8 ? GREEN : NANA, s: 1 }); }
      if (sparks.length > 160) sparks.splice(0, sparks.length - 160);
      for (let i = sparks.length - 1; i >= 0; i--) { const q = sparks[i], a = (T - q.t) / q.life; if (a >= 1) { sparks.splice(i, 1); continue; } rect(Math.round(q.x + q.vx * (T - q.t)), Math.round(q.y + q.vy * (T - q.t)), a > .6 ? 1 : q.s, a > .6 ? 1 : q.s, q.c); }
      if (orb) { const good = !(orb.k === 'short' || orb.k === 'swap'), c = good ? GREEN : CORAL, bob = Math.round(Math.sin(T * 5) * 2), ox = Math.round(orb.x), oy = Math.round(orb.y) + bob, w = orb.k === 'bag' ? 'KIT BAG' : (ELEM[orb.k] || FLIP[orb.k])[0];
        if (orb.until - T > 3 || fast) { g.globalAlpha = .3; disc(ox, oy, 15 + (fast ? 1 : 0), c); g.globalAlpha = 1; disc(ox, oy, 13, c); disc(ox, oy, 11, '#e6e0f7'); if (pics.picks) g.drawImage(pics.picks, PICK.indexOf(orb.k) * 22, 0, 22, 22, ox - 11, oy - 11, 22, 22); else disc(ox, oy, 5, CREAM); tiny(w, Math.max(2, Math.min(W - w.length * 4 - 2, ox - w.length * 2)), oy - 21, c); if (!good) { rect(ox - 17, oy + 16, 35, 7, CORAL); tiny('DARE: X3', ox - 15, oy + 17, '#160d45'); } } }
      if (!lift) for (const b of balls) { if (b.gone > 0) { if (fast) { rect(b.x - 5, b.y, 10, 1, NANA); rect(b.x, b.y - 5, 1, 10, NANA); } continue; }
        if (elem && !b.lane) { if (elem.k === 'ice') { g.globalAlpha = .6; disc(b.x, b.y, 7, CYAN); g.globalAlpha = 1; rect(b.x - 7, b.y - 1, 2, 2, CREAM); rect(b.x + 5, b.y - 1, 2, 2, CREAM); rect(b.x - 1, b.y - 7, 2, 2, CREAM); } else if (elem.k === 'zap') { const j = (T * 20 | 0) % 4; rect(b.x - 8 + j, b.y - 6 + j * 2, 4, 1, NANA); rect(b.x + 4 - j, b.y + 5 - j * 2, 4, 1, NANA); rect(b.x - 6 + j * 3, b.y - 8, 1, 4, CREAM); } }
        if (hot && !b.lane) { disc(b.x, b.y, 6, fast ? CORAL : '#ff9a3d'); } if (b.frozen > 0) disc(b.x, b.y, 7, CYAN); if (b.hue == null) b.hue = hueN++ % 6; g.drawImage(balls.length > 1 ? ballPics[b.hue] : ballPic, Math.round(b.x) - 4, Math.round(b.y) - 4); if (b.frozen > 0) { rect(b.x - 1, b.y - 6, 2, 12, CREAM); rect(b.x - 6, b.y - 1, 12, 2, CREAM); } }
    }
    floats = floats.filter(f => T - f.t < .9); for (const f of floats) tiny(f.s, Math.max(2, Math.min(W - f.s.length * 4 - 2, Math.round(f.x - f.s.length * 2))), Math.round(f.y - (T - f.t) * 16), CREAM);
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.translate(0, -cy);
    if (track) { const a = T - track.t, sl = Math.round((1 - Math.min(1, a * 4, track.ph === 'done' ? (track.at - a) * 4 : 1)) * 36) * (track.left ? -1 : 1), gx = Math.round(track.gx) + sl, gy = Math.round(track.gy), cx = Math.round(track.cx), cy2 = Math.round(track.cy), c = track.ph === 'aim' ? NANA : CORAL;
      disc(gx, gy + 2, 20, c); disc(gx, gy + 2, 18, '#e6e0f7');
      if (pics.gimbal) { if (track.left) { g.save(); g.translate(gx + 13, gy - 15); g.scale(-1, 1); g.drawImage(pics.gimbal, 0, 0); g.restore(); } else g.drawImage(pics.gimbal, gx - 13, gy - 15); } else { rect(gx - 5, gy - 8, 10, 16, INK); }
      if (track.ph === 'aim' || track.ph === 'lock') { const r = track.ph === 'lock' ? 7 : 9 + ((T * 6 | 0) % 2); if (track.ph === 'aim') for (let k = 1; k < 8; k++) rect(gx + (cx - gx) * k / 8, gy + (cy2 - gy) * k / 8, 1, 1, c);
        if (track.ph === 'aim' || fast) { rect(cx - r, cy2, r - 3, 1, c); rect(cx + 4, cy2, r - 3, 1, c); rect(cx, cy2 - r, 1, r - 3, c); rect(cx, cy2 + 4, 1, r - 3, c); rect(cx - r, cy2 - r, 3, 1, c); rect(cx - r, cy2 - r, 1, 3, c); rect(cx + r - 2, cy2 - r, 3, 1, c); rect(cx + r, cy2 - r, 1, 3, c); rect(cx - r, cy2 + r, 3, 1, c); rect(cx - r, cy2 + r - 2, 1, 3, c); rect(cx + r - 2, cy2 + r, 3, 1, c); rect(cx + r, cy2 + r - 2, 1, 3, c); } }
      if (track.ph === 'fire') { if (pics.lens) g.drawImage(pics.lens, Math.round(track.lx) - 6, Math.round(track.ly) - 6); else disc(track.lx, track.ly, 4, INK); rect(cx - 2, cy2, 5, 1, CORAL); rect(cx, cy2 - 2, 1, 5, CORAL); } }
    if (laser) { const a = T - laser.t, x0 = laser.dir > 0 ? 8 : 170, sl = Math.round((1 - Math.min(1, a * 4, (2.9 - a) * 4)) * 34), kx = laser.dir > 0 ? 3 - sl : 159 + sl;
      if (a < 1.4) { if (fast) for (let x = 10; x < 170; x += 6) rect(x, laser.y, 3, 1, CORAL); } else if (a < 2.7) { rect(8, laser.y - 2, 163, 5, CORAL); rect(8, laser.y - 1, 163, 3, fast ? CREAM : NANA); }
      if (pics.camk) { if (laser.dir > 0) g.drawImage(pics.camk, kx, laser.y - 10); else { g.save(); g.translate(kx + 30, laser.y - 10); g.scale(-1, 1); g.drawImage(pics.camk, 0, 0); g.restore(); } const lx = laser.dir > 0 ? kx + 21 : kx + 8, ly = laser.y - 1; if (a >= 1.4 || fast) { rect(lx - 2, ly - 2, 5, 5, CORAL); rect(lx - 1, ly - 1, 3, 3, a >= 1.4 ? CREAM : NANA); } } else mid('cam', x0 + laser.dir * 8, laser.y - 9); }
    if (fog) { const age = T - fog.t, end = Math.min(1, (fog.until - T) * 2), ease = v => { v = Math.max(0, Math.min(1, v)); return 1 - (1 - v) * (1 - v); }, my = fog.y + 52, sl = Math.round((1 - ease(Math.min(age * 2.5, (fog.until - T) * 2.5))) * 32);
      g.globalAlpha = (calm ? .55 : .94) * Math.max(0, end);
      for (let k = 0; k < 16; k++) { const side = k % 2, e = ease((age - .45 - k * .07) / 1.3), rx = 20 + (k * 37 + Math.sin(T * .5 + k) * 14) % 150, ry = fog.y + (k * 53 % 110) + Math.cos(T * .4 + k * 2) * 6, nx = side ? 158 : 28, ny = my + 2; if (e > 0) disc(nx + (rx - nx) * e, ny + (ry - ny) * e, (20 + k % 4 * 4) * (.25 + .75 * e), k % 2 ? '#d9d2f0' : '#c3bae6'); }
      if (age > .4 && end >= 1) for (let k = 0; k < 6; k++) { const side = k % 2, ph = (T * 1.6 + k * .37) % 1, dir = side ? -1 : 1; disc((side ? 160 : 26) + dir * ph * 46, my + 2 + Math.sin(k * 2.1 + T) * 3 - ph * 6, 3 + ph * 9, '#ece8fa'); }
      g.globalAlpha = 1;
      if (pics.fogm) { g.drawImage(pics.fogm, 5 - sl, my - 18); g.save(); g.translate(187 + sl, my - 18); g.scale(-1, 1); g.drawImage(pics.fogm, 0, 0); g.restore(); if (age > .4 && fast) { rect(15 - sl, my + 8, 2, 2, GREEN); rect(175 + sl, my + 8, 2, 2, GREEN); } }
      else { rect(8 - sl, my, 14, 18, INK); rect(170 + sl, my, 14, 18, INK); } }
    g.setTransform(1, 0, 0, 1, 0, 0);
    if (dark > 0) { const lowb = balls.reduce((a, b) => !a || b.y > a.y ? b : a, null), hx = lowb ? Math.round(lowb.x) : 96, hy = lowb ? Math.round(lowb.y) - cy : VH / 2, r = 30; const dage = 7.9 - dark, lit = dage < .55 || (dage < .9 && fast) || dark < .45, lamp = lit ? pics.lamp : pics.lampoff, ls = Math.round((1 - Math.min(1, dage * 4)) * 40);
      g.globalAlpha = lit ? 0 : (calm ? .6 : .93);
      { const R2 = 34, top = Math.max(22, hy - R2), bot = Math.min(VH, hy + R2 + 1); rect(0, 22, W, Math.max(0, top - 22), '#05030f'); rect(0, bot, W, Math.max(0, VH - bot), '#05030f');
        for (let y = top; y < bot; y++) { const w = Math.floor(Math.sqrt(R2 * R2 - (y - hy) * (y - hy))); rect(0, y, Math.max(0, hx - w), 1, '#05030f'); rect(hx + w, y, Math.max(0, W - hx - w), 1, '#05030f'); }
        if (!lit) { g.globalAlpha = .1; disc(hx, hy, R2, NANA); g.globalAlpha = .16; for (let y = top; y < bot; y++) { const w = Math.floor(Math.sqrt(R2 * R2 - (y - hy) * (y - hy))), w2 = Math.floor(Math.sqrt(Math.max(0, (R2 - 4) * (R2 - 4) - (y - hy) * (y - hy)))); rect(hx - w, y, w - w2, 1, '#05030f'); rect(hx + w2, y, w - w2, 1, '#05030f'); } } }
      g.globalAlpha = 1;
      if (lamp) { if (lit) { g.globalAlpha = .28; disc(34 - ls, 40, 15, NANA); disc(W - 34 + ls, 40, 15, NANA); g.globalAlpha = 1; } g.drawImage(lamp, W - 37 + ls, 25); g.save(); g.translate(37 - ls, 25); g.scale(-1, 1); g.drawImage(lamp, 0, 0); g.restore(); } }
    if (flash > 0 && !calm && fast) { g.globalAlpha = .18; rect(0, 22, W, VH - 22, CREAM); g.globalAlpha = 1; }
    g.drawImage(bg, 0, 0, W, 22, 0, 0, W, 22);
    if (!lift) { pip(cy); over(); }
  }
  // he acts out of sight when the ball is on a lower table: show him in a little window
  const PIPS = { pound: 'GROUND POUND', snap: 'SMILE!', banana: 'SNACK TIME', chest: 'DRUM SOLO', doze: 'NAP TIME', sit: 'THE BLUES', caught: 'GOT HIM', flex: 'CATCH' };
  let pipIn = 0, pipClip = null, pipHold = 0;
  function pip(cy) {
    const on = state.mode === 'play' && scene.one && PIPS[scene.one] && cy > 120;
    if (on) { pipClip = scene.one; pipHold = T + .5; }
    const show = on || T < pipHold; pipIn = Math.max(0, Math.min(1, pipIn + (show ? .18 : -.18))); if (pipIn <= 0 || !pipClip) return;
    const x = Math.round(-70 + 73 * pipIn), y = 25, fr = art.clips[pipClip], fi = scene.one === pipClip ? Math.min(fr.length - 1, scene.t * 6 | 0) : fr.length - 1;
    rect(x, y, 68, 88, NANA); rect(x + 1, y + 1, 66, 86, INK); rect(x + 2, y + 2, 64, 75, '#3b2a9c');
    g.drawImage(sheet, fr[fi][0] + 34, fr[fi][1] + 14, 64, 75, x + 2, y + 2, 64, 75);
    const w = PIPS[pipClip]; tiny(w, x + 34 - w.length * 2, y + 79, NANA);
  }
  function hudLine(playing, blink) {
    let line = room && playing ? 'BONUS ROOM: KNOCK DOWN ALL THE KIT! ' + Math.max(0, Math.ceil(room.t)) : rapid && playing ? 'RAPID FIRE X' + (rapid + 1) + ': TAP IN THE BLUE! ' + Math.max(0, Math.ceil(rapidLeft)) : ticker && T < ticker.until ? ticker.s : null;
    if (!line && playing) line = tilted ? 'TILT' : multi ? 'MULTIBALL! SHOOT THE BOX' : rapid ? 'RAPID FIRE X' + (rapid + 1) + ': TAP IN THE BLUE! ' + Math.max(0, Math.ceil(rapidLeft)) : state.atPlunger ? 'LET GO IN THE BLUE FOR A SKILL SHOT' : swapT > 0 ? 'FLIPPERS SWAPPED! ' + (fx?.k === 'swap' ? 'TRIPLE SCORES ' : '') + Math.ceil(swapT) : fx && fx.k !== 'swap' ? FLIP[fx.k][3] + ' ' + Math.ceil(fx.until - T) : boss ? 'SHOWDOWN! HITS LEFT ' + boss.hp + '  TIME ' + Math.ceil(boss.left) : mission?.on ? mission.s + ' ' + mission.got + '/' + mission.n + '  TIME ' + Math.ceil(mission.left) : door === 'open' ? 'SHOOT THE KIT IN THE BOX' : racc.on ? 'RACCOON! HIT THE DOOR' : ['HIT THE YELLOW KIT TARGETS', 'JOB ' + (job + 1) + ': ' + JOBS[job % JOBS.length], 'LOCK 3 KITS FOR MULTIBALL', 'LIFTS CARRY THE BALL UP A LEVEL'][(T / 4 | 0) % 4];
    if (!line) line = state.mode === 'name' ? 'NEW HIGH SCORE' : blink ? 'PRESS START' : '';
    return line;
  }
  function over() {
    const blink = (T * 4 | 0) % 2 === 0, fast = (T * 8 | 0) % 2 === 0, playing = state.mode === 'play' || state.mode === 'paused' || state.mode === 'bonus';
    if (lift) { g.globalAlpha = .82; rect(0, 0, W, 22, INK); g.globalAlpha = 1; }
    text(String(state.score).padStart(7, '0'), 3, 2, NANA);
    if (playing) { text('BALL ' + Math.min(3, state.ball), W - 51, 2, CREAM); if (frenzy > 0 && fast) text('2X', 68, 2, CORAL); if (T < chainT && chain > 1) { text('X' + Math.min(5, chain), 88, 2, CYAN); rect(106, 8, Math.round((chainT - T) / 5 * 24), 2, CYAN); } }
    else text('PINBALL', W - 59, 2, LILAC);
    const line = hudLine(playing, blink);
    if (line.length > 24) tiny(line, 'c', 14); else text(line, 'c', 12, playing && (tilted || multi) ? CORAL : CYAN);
    if (state.atPlunger && state.mode === 'play') {   // the power of the launch, filling while the plunger is held back
      const n = Math.round(state.charge * 76), c = state.charge < .5 ? GREEN : state.charge < .85 ? NANA : CORAL;
      const py = 250; rect(56, py, 80, 12, INK); rect(57, py + 1, 78, 10, '#2a1c8f'); rect(58, py + 2, n, 8, c); { const bx = 58 + Math.round((band - .055) * 76), bw = Math.round(.11 * 76); rect(bx, py + 1, bw, 1, CYAN); rect(bx, py + 10, bw, 1, CYAN); rect(bx, py + 1, 1, 10, CYAN); rect(bx + bw, py + 1, 1, 10, CYAN); } tiny('POWER', 'c', py - 8, CREAM);
    }
    if (popup && T - popup.t < 1.9 && state.mode === 'play') {
      const k = popup.s.length > 11 ? 1 : 2, y = 196 + O - Math.round(Math.min(1, (T - popup.t) * 8) * 6);
      if (popup.s.length * 8 * k > W - 4) tiny(popup.s, 'c', y); else text(popup.s, 'c', y, fast ? popup.c : CREAM, k, INK);
      if (popup.s2) { const w = popup.s2.length * 4 + 6; rect((W - w) >> 1, y + 8 * k + 3, w, 9, INK); tiny(popup.s2, 'c', y + 8 * k + 5, CREAM); }
    }
    if (state.mode === 'bonus') panel(150, 120, () => {
      text('END OF BALL', 'c', 158, NANA); bonus.rows.forEach((r, i) => { if (T - bonus.t > .3 + i * .35) { tiny(r[0], 34, 176 + i * 11, CREAM); const v = String(r[1]); tiny(v, 158 - v.length * 4, 176 + i * 11, NANA); } });
      if (T - bonus.t > 1.9 && bonus.x > 1) tiny('TIMES ' + bonus.x, 34, 224, CYAN);
      if (T - bonus.t > 2.2) { text('BONUS', 34, 240, CREAM); const v = String(bonus.sum); text(v, 158 - v.length * 8, 240, NANA); }
    });
    if (state.mode === 'paused') panel(170, 50, () => { text('PAUSED', 'c', 182, NANA, 2); tiny('PRESS START TO CARRY ON', 'c', 204, CREAM); });
    if (state.mode === 'name') panel(140, 110, () => {
      text('NEW HIGH SCORE', 'c', 150, NANA); text(String(state.score), 'c', 164, CREAM);
      name.s.forEach((ch, i) => { const x = 66 + i * 22; text(ch, x, 186, i === name.i ? (blink ? NANA : CREAM) : i < name.i ? GREEN : DIM, 2); if (i === name.i) rect(x, 204, 16, 2, NANA); });
      tiny('FLIPPERS CHANGE THE LETTER', 'c', 218, LILAC); tiny('LAUNCH OR START TO PICK IT', 'c', 228, LILAC);
    });
    if (state.mode === 'attract' || state.mode === 'over') {
      const page = state.mode === 'over' && attractT < 3.5 ? 3 : (attractT / 5 | 0) % 3;
      panel(146, 132, () => {
        if (page === 3) { text('GAME OVER', 'c', 170, CORAL, 2); text(String(state.score), 'c', 200, NANA); tiny('THE BOX IS SHUT FOR THE NIGHT', 'c', 222, LILAC); }
        else if (page === 0) { text('GORILLA BOX', 'c', 158, NANA, 2, INK); text('PINBALL', 'c', 180, CREAM, 2, INK); tiny('A GORILLAGEAR GAME', 'c', 204, LILAC); if (blink) text('PRESS START', 'c', 222, GREEN); tiny('NO COINS NEEDED', 'c', 240, DIM); mid('snail' + ((T * 6 | 0) % 8), 40 + (T * 6 % 112), 262); }
        else if (page === 1) { text('BEST PACKERS', 'c', 156, NANA); best.forEach((r, i) => { text(i + 1 + ' ' + r[0], 36, 174 + i * 14, i ? CREAM : GREEN); const v = String(r[1]); text(v, 158 - v.length * 8, 174 + i * 14, i ? CREAM : GREEN); }); if (blink) tiny('PRESS START', 'c', 250, GREEN); }
        else { text('HOW TO PLAY', 'c', 156, NANA); ['HIT THE YELLOW KIT TARGETS', 'TO OPEN THE GORILLA BOX', 'SHOOT THREE KITS INSIDE', 'FOR MULTIBALL', 'CATCH THE RACCOON AT THE DOOR', 'DO NOT POKE THE GORILLA', '(OR DO. IT PAYS DOUBLE)'].forEach((s, i) => tiny(s, 'c', 174 + i * 10, i % 2 ? LILAC : CREAM)); if (blink) tiny('PRESS START', 'c', 256, GREEN); }
      });
    }
  }
  function drawScene(to, x = 0, y = 0) {
    const keep = g; g = to;
    const clip = racc.on ? 'peek' : scene.one || scene.base, fr = art.clips[clip];
    const fi = racc.on ? raccFrame() : scene.one ? Math.min(fr.length - 1, scene.t * 6 | 0) : (scene.bt * (clip === 'sleep' || clip === 'sad' ? 4 : 6) | 0) % fr.length;
    g.drawImage(sheet, fr[fi][0], fr[fi][1], art.cw, art.ch, x, y, art.cw, art.ch);
    if (clip === 'sleep') tiny('Z', x + 80 + ((T * 2 | 0) % 3) * 4, y + 19 - ((T * 2 | 0) % 3) * 4, LILAC);
    g = keep;
  }
  // for a 3D machine: the words and panels on their own see-through picture, and a way to draw with the game's own pens
  function drawOver(to) { const keep = g; g = to; g.clearRect(0, 0, W, VH); over(); g = keep; }
  function paint(to, fn) { const keep = g; g = to; fn({ text, tiny, spr, mid, rect, disc }); g = keep; }
  function panel(y, h, fn) { g.globalAlpha = .9; rect(18, y, W - 36, h, INK); g.globalAlpha = 1; rect(18, y, W - 36, 1, PURPLE); rect(18, y + h - 1, W - 36, 1, PURPLE); rect(18, y, 1, h, PURPLE); rect(W - 19, y, 1, h, PURPLE); fn(); }

  let owed = 0;
  function frame(sec) { owed = Math.min(owed + sec, .1); if (state.mode === 'paused') owed = 0; while (owed >= 1 / 60) { owed -= 1 / 60; step(); } draw(); }
  return { frame, press, input, state, step, draw, drawScene, drawOver, paint, cheat: { tryRoom, openDoor, nudge, enterRoom, leaveRoom, noSave() { saveT = 0; } }, won: () => won.slice(), setView(h) { VH = Math.max(300, Math.min(H, Math.round(h))); canvas.height = VH; g = canvas.getContext('2d'); g.imageSmoothingEnabled = false; camY = Math.min(camY, H - VH); }, peek: () => ({ room, RY, sloth, get easeT() { return easeT; }, set easeT(v) { easeT = v; }, track, rapidLeft, FL, fx, elem, orb, orbs: { get t() { return orbT; }, set t(v) { orbT = v; } }, rapid, band, laser, fog, dark, kit: { get t() { return kitT; }, set t(v) { kitT = v; } }, asleep, peel, drumT, warnT, antic: { get t() { return anticT; }, set t(v) { anticT = v; }, get nap() { return napT; }, set nap(v) { napT = v; } }, camY, VH, drops, pests, chain: T < chainT ? chain : 0, boss, mission, myst, swapT, band, slingT, spin, frenzy, flash, shake, balls, door, pending, bonus, snail, mouse, drone, knocks, gear, locked, multi, job, kits, T, racc, scene, saveT, tilted, flips, targets, segs, bumpers }) };
}
