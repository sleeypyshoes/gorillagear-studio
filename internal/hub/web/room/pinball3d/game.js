// Gorilla Box Pinball. The whole game on one small canvas: it knows nothing about the page round it,
// so the same file can run on a cabinet page or as the screen of a machine in the 3D room.
export const PRIZES = [   // things to win for the 3D room; scores never earn coins or anything worth money
  { id: 'pinball-100k', name: 'BRONZE BANANA', how: 'Score 100,000' }, { id: 'pinball-300k', name: 'SILVER BANANA', how: 'Score 300,000' }, { id: 'pinball-750k', name: 'GOLD BANANA', how: 'Score 750,000' },
  { id: 'pinball-raccoon', name: 'RACCOON CATCHER', how: 'Catch the raccoon 3 times in one game' }, { id: 'pinball-king', name: 'KING OF THE JUNGLE', how: 'Win the gorilla showdown' }];
export const W = 192, H = 340;
const O = 4;                      // the table sits this far below the score strip
const R = 4.5, G = 440, VMAX = 760, SUB = 8;
const INK = '#0b0720', NANA = '#ffd93d', CREAM = '#fff6de', CORAL = '#ff5d6c', GREEN = '#3ee07a', CYAN = '#35d6ff',
  PURPLE = '#4834e1', LILAC = '#b9a8ff', WALL = '#d8ceff', DIM = '#3a2a9a';
const JOBS = ['THE WEDDING', 'THE MUSIC VIDEO', 'THE PODCAST', 'THE COOKING SHOW', 'THE NATURE FILM', 'THE CAR ADVERT', 'THE MOON LANDING'];
const MISSIONS = [   // one for each job, in order: what to do, how many, and how long
  { k: 'kit', s: 'PACK KITS', n: 4, t: 45 }, { k: 'loop', s: 'SHOOT LOOPS', n: 2, t: 50 }, { k: 'mouse', s: 'CATCH THE MOUSE', n: 2, t: 50 }, { k: 'bump', s: 'BANG THE DRUMS', n: 20, t: 40 },
  { k: 'snail', s: 'SNAIL HUNT', n: 2, t: 50 }, { k: 'drone', s: 'DOWN THE DRONE', n: 2, t: 55 }, { k: 'gorilla', s: 'POKE THE GORILLA', n: 6, t: 45 }];
const KIT = ['cam', 'mic', 'light', 'clap', 'card', 'screen'], KITNAME = ['CAMERA', 'MICROPHONE', 'LIGHT', 'CLAPPER', 'CARD', 'MONITOR'];
const DX = 42, DY = 33 + O;       // where the gorilla and his box are drawn
const rnd = (a, b) => a + Math.random() * (b - a);

export function makeGame({ canvas, sheet, art, sound, store, calm = false, mk, lift = false, backdrop = null, onPrize = null }) {
  canvas.width = W; canvas.height = H;
  let g = canvas.getContext('2d'); g.imageSmoothingEnabled = false;
  mk ||= (w, h) => { const c = canvas.ownerDocument.createElement('canvas'); c.width = w; c.height = h; return c; };
  const sfx = (k, n) => sound?.play(k, n);

  // ---------- the table: every wall is a line, so the picture and the bounces always agree ----------
  const segs = [];
  const seg = (x1, y1, x2, y2, o = {}) => { const s = { x1, y1: y1 + O, x2, y2: y2 + O, e: .35, on: true, ...o }; segs.push(s); return s; };
  const run = (pts, o) => pts.slice(1).map((p, i) => seg(pts[i][0], pts[i][1], p[0], p[1], o));
  const arc = (cx, cy, r, a0, a1, n, o) => run(Array.from({ length: n + 1 }, (_, i) => { const a = (a0 + (a1 - a0) * i / n) * Math.PI / 180; return [cx + r * Math.cos(a), cy + r * Math.sin(a)]; }), o);
  const RAIL = { e: .08 }, GOLD = { e: .08, c: 4 };
  seg(5, 62, 5, 340); arc(47, 62, 42, 180, 270, 12, RAIL); seg(47, 20, 145, 20, RAIL); arc(145, 62, 42, 270, 360, 12, RAIL); seg(187, 62, 187, 340);
  seg(173, 76, 173, 340); seg(173, 326, 187, 326, { e: 0 });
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
    // lanes, slingshot and the guide down to the flipper
    run([[X(18), 246], [X(18), 283], [X(50), 299]]);
    seg(X(33), 248, X(33), 277); seg(X(33), 277, X(51), 286);
    seg(X(51), 286, X(33), 248, { kind: 'sling', side: m, e: .3, c: 4 });
  }
  const slingT = { 1: 0, '-1': 0 };
  const bumpers = [[96, 150], [124, 152], [110, 179]].map(([x, y]) => ({ x, y: y + O, r: 10, t: 0 }));
  const flips = [{ px: 52, py: 303 + O, dir: 1, a: .5, w: 0 }, { px: 126, py: 303 + O, dir: -1, a: .5, w: 0 }];
  const FL = 29, REST = .5, UP = -.55;
  const zones = {
    g0: [5, 262, 18, 274], g1: [18, 262, 33, 274], g2: [145, 262, 160, 274], g3: [160, 262, 173, 274],
    spin: [5, 106, 38, 114], top: [88, 20, 100, 36], right: [144, 94, 173, 102], scoop: [57, 110, 72, 121], lane: [173, 80, 187, 326],
  };
  for (const z of Object.values(zones)) { z[1] += O; z[3] += O; }
  const REST_X = 180, REST_Y = 326 + O - R;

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
  const ballPic = mk(9, 9); { const x = ballPic.getContext('2d'); for (let j = 0; j < 9; j++) for (let i = 0; i < 9; i++) { const d = Math.hypot(i - 4, j - 4); if (d > 4.6) continue; x.fillStyle = d > 3.6 ? INK : Math.hypot(i - 3, j - 3) < 1.5 ? '#ffffff' : i + j > 10 ? '#9d96c4' : '#e6e2f6'; x.fillRect(i, j, 1, 1); } }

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
        const d = Math.hypot(i - 110, y - 164 - O), band = y < 132 + O ? 0 : y < 246 + O ? 1 : 2;
        c = backdrop ? (wall(up) || wall(at(i - 1, y)) ? 'rgba(6,3,24,.6)' : d < 37 && d > 35 ? 'rgba(255,217,61,.55)' : d <= 35 ? 'rgba(20,10,60,.35)' : null) : wall(up) || wall(at(i - 1, y)) ? '#0c0628' : d < 37 && d > 35 ? '#4a39b8' : d <= 35 ? ((i + y) % 2 ? '#2b1d7c' : '#271a72') : (i + y) % 14 < 1 || (i - y + 420) % 14 < 1 ? ['#2d2078', '#281b6c', '#20155a'][band] : ['#221663', '#1c1152', '#170d44'][band];
      } else if (v === 3) {
        const cx = i < W / 2 ? 0 : W - 1, a = Math.atan2(y - 22, Math.abs(i - cx)), d = Math.hypot(i - cx, y - 22);
        c = y > 22 && y < 70 && d < 46 && Math.sin(a * 11 + d * .08) > -.2 ? (Math.sin(a * 11 + d * .08) > .55 ? '#2ea866' : '#17603c') : (i * 7 + y * 13) % 37 === 0 ? '#2a1c6e' : INK;
      } else if (i > 38 && i < 144 && y > 36 + O && y < 124 + O) {
        const m = Math.hypot(i - 132, y - 54 - O);
        c = y > 117 + O ? ((i >> 2) + (y >> 1)) % 2 ? '#4834e1' : '#3525b0' : m < 9 ? (m < 7.5 ? '#ffeeb0' : '#8d7fd6') : (i * 5 + y * 11) % 53 === 0 ? '#b9a8ff' : y > 96 + O ? '#1a0f4a' : y > 70 + O ? '#140b3c' : '#0f0830';
      } else c = wall(up) ? '#8f80ff' : (i + y) % 2 ? PURPLE : '#3f2dd0';
      if (c) { x.fillStyle = c; x.fillRect(i, y, 1, 1); }
    }
    if (backdrop) { x.globalCompositeOperation = 'destination-over'; x.drawImage(backdrop, 0, 0, W, H); x.globalCompositeOperation = 'source-over'; } // the jungle, under everything painted so far
    x.fillStyle = INK; x.fillRect(0, 0, W, 21); x.fillStyle = PURPLE; x.fillRect(0, 21, W, 1);
    // painted-on arrows and names
    const keep = g; g = x;
    const chev = (cx, cy, c) => { for (let k = 0; k < 4; k++) { rect(cx - k, cy + k, 1, 2, c); rect(cx + k, cy + k, 1, 2, c); } };
    for (const y of [150, 158, 166]) chev(64, y + O, '#4a39b8');
    for (const y of [132, 140]) { chev(30, y + O, '#4a39b8'); chev(162, y + O, '#4a39b8'); }
    tiny('GORILLAGEAR', 67, 214 + O, '#4a39b8'); tiny('LOOP', 14, 122 + O, '#6a58d8'); tiny('LOOP', 151, 122 + O, '#6a58d8'); tiny('KIT IN', 53, 176 + O, '#4a39b8');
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
    skill, combo, comboT, racc, band, chain, chainT, mission, boss, myst, swapT, won, scene, snail, mouse, drone, spin, charging, pending, entry, bonus, best, name, caughtN, attractT = 0, flash = 0;
  const later = (s, fn) => timers.push({ t: T + s, fn });
  const load = () => { try { const v = JSON.parse(store?.getItem('gbpin.scores') || 'null'); if (Array.isArray(v) && v.length) return v.slice(0, 5); } catch {} return [['GOR', 250000], ['ILA', 150000], ['BOX', 100000], ['RAC', 60000], ['SNL', 30000]]; };
  best = load();
  scene = { base: 'sleep', one: null, t: 0, bt: 0 };
  racc = { on: false, t: 0, next: 30 }; spin = { a: 0, w: 0 };
  snail = { x: 60, y: 232 + O, dir: 1, alive: true, t: 0, n: 0 }; mouse = { on: false, next: 14, x: 0, y: 206 + O, dir: 1 }; drone = { on: false, next: 26, t: 0, x: 0, y: 0 };
  gear = [false, false, false, false]; door = 'shut'; bonusX = 1; job = 0;

  const say = (s, sec = 2.6) => { ticker = { s, until: T + sec }; };
  const pop = (s, c = NANA, s2) => { popup = { s, s2, c, t: T }; };
  function add(n, x, y, label) { if (tilted) return; n *= (frenzy > 0 ? 2 : 1) * (T < chainT ? Math.min(5, Math.max(1, chain)) : 1); state.score += n; if (x != null) floats.push({ x, y, s: label || String(n), t: T }); }
  // prizes for the room, kept in the browser
  won = (() => { try { const v = JSON.parse(store?.getItem('gbpin.prizes') || '[]'); return Array.isArray(v) ? v : []; } catch { return []; } })();
  function prize(id) { if (won.includes(id)) return; const p = PRIZES.find(q => q.id === id); if (!p) return; won.push(id); try { store?.setItem('gbpin.prizes', JSON.stringify(won)); } catch {} later(1.2, () => { pop('PRIZE WON', GREEN, p.name); sfx('bank'); }); onPrize?.(p); }
  // combos: a shot soon after the last one builds a chain, and everything scores times the chain (up to 5)
  function shot() {
    chain = T < chainT ? chain + 1 : 1; chainT = T + 5;
    if (chain >= 2 && chain <= 5) { say('COMBO X' + chain + '! KEEP SHOOTING', 2); sfx('orbit', chain); } if (chain === 3) react('chest'); if (chain === 5) { react('thumbs'); flash = .3; }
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
    if ((mission.left -= dt) <= 0) { mission = { on: false, wait: 10 }; pop('TOO SLOW', CORAL, 'MISSION COMES ROUND AGAIN'); sfx('drain'); return; }
    if (mission.k === 'mouse' && !mouse.on) mouse.next = Math.min(mouse.next, 2.5); if (mission.k === 'drone' && !drone.on) drone.next = Math.min(drone.next, 2.5); if (mission.k === 'snail' && !snail.alive) snail.t = Math.min(snail.t, 3);
  }
  // the mystery banana over the top of the arch: lit now and then, a ball under it wins a prize or a prank
  const LUCK = [
    ['25000 POINTS', () => add(25000)], ['DOUBLE SCORES', () => { frenzy = Math.max(frenzy, 20); }], ['BALL SAVER', () => { saveT = Math.max(saveT, 20); }], ['THE BOX OPENS', () => { if (!openDoor()) add(10000); }],
    ['EXTRA BALL', () => { if (usedExtra) add(15000); else { usedExtra = true; extra++; } }], ['FLIPPERS SWAPPED!', () => { swapT = 10; }], ['SNAIL TAX: MINUS 5000', () => { state.score = Math.max(0, state.score - 5000); }], ['BANANA BUNCH X10', () => { bananas += 10; add(5000); }]];
  function mystery() { if (!myst.lit) return; myst.lit = false; myst.next = rnd(25, 40); const [name, fn] = LUCK[Math.random() * LUCK.length | 0]; fn(); pop('MYSTERY BANANA', NANA, name); sfx(name[0] === 'F' || name[0] === 'S' ? 'joke' : 'jackpot'); flash = .3; shot(); }
  const act = n => { scene.one = n; scene.t = 0; };
  const react = n => { if (door === 'shut' && !scene.one && !racc.on && state.mode === 'play') act(n); };

  function newGame() {
    state.score = 0; state.ball = 1; state.mode = 'play'; balls = []; timers = []; floats = []; popup = null;
    door = 'shut'; doorSeg.on = true; knocks = 0; locked = 0; multi = false; job = 0; kits = 0; bananas = 0; bumps = 0; bonusX = 1;
    gear = [false, false, false, false]; gearDone = 0; rage = 0; frenzy = 0; tiltWarn = 0; tilted = false; extra = 0; usedExtra = false; caughtN = 0;
    combo = 0; comboT = 0; chain = 0; chainT = 0; boss = null; swapT = 0; mission = { on: false, wait: 6 }; myst = { lit: false, next: rnd(12, 20) }; pending = 0; racc = { on: false, t: 0, next: rnd(22, 34) }; for (const t of targets) t.on = true;
    snail = { x: 60, y: 232 + O, dir: 1, alive: true, t: 0, n: 0 }; mouse.on = false; mouse.next = rnd(12, 20); drone.on = false; drone.next = rnd(24, 36);
    scene.base = 'ready'; act('fright'); sound?.music(true); sfx('go'); serve(true); say('JOB 1: ' + JOBS[0], 3);
  }
  function serve(fresh, auto) {
    balls.push({ x: REST_X, y: REST_Y, vx: 0, vy: 0, lane: true, z: {}, still: 0, auto: auto ? .5 : 0, fresh });
    band = rnd(.66, .93);   // where on the power bar the skill shot is, this launch
    if (fresh) { tilted = false; tiltWarn = 0; skill = -1; entry = 0; if (!auto) say('HOLD LONGER TO LAUNCH HARDER', 4); }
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
      if (!inPlay()) later(1.6, () => { if (state.mode === 'play' && !inPlay()) { serve(false); saveT = 0; entry = -1; } });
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
    if (!openDoor()) { pop('KIT PACKED', NANA, '5000'); } else pop('KIT PACKED', NANA, 'THE BOX IS OPENING');
  }
  function gearCheck() {
    if (!gear.every(Boolean)) return;
    gear = [false, false, false, false]; gearDone++; bonusX = Math.min(6, bonusX + 1); bananas++; add(3000); sfx('bank');
    if (gearDone === 3 && !usedExtra) { usedExtra = true; extra++; pop('EXTRA BALL', GREEN); react('salute'); } else { pop('GEAR!', CYAN, 'BONUS X' + bonusX); react('thumbs'); }
  }

  // every bounce comes through here
  function hit(b, s, v, nx, ny) {
    if (s.kind === 'sling') { if (v < 45) return; b.vx += nx * 230; b.vy += ny * 230; slingT[s.side] = T; add(30); sfx('sling'); return; }
    if (s.kind === 'gorilla') {
      if (v < 30) return; b.vy += 170; b.vx += rnd(-70, 70); shot(); add(300, b.x, b.y + 8); sfx('gorilla'); shake = Math.max(shake, .12); did('gorilla');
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
    let vn = b.vx * nx + b.vy * ny; if (vn < 0) { b.vx -= 1.5 * vn * nx; b.vy -= 1.5 * vn * ny; vn = -.5 * vn; }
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
    sfx('drain'); sound?.music(false); react('shrug'); state.mode = 'bonus';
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
    sound?.music(false); sfx('over'); scene.base = 'sad'; act('sit'); if (door === 'open') { door = 'shut'; doorSeg.on = true; }
    racc.on = false; mouse.on = false; drone.on = false; attractT = 0;
    if (state.score > best[best.length - 1][1]) { state.mode = 'name'; name = { s: ['A', 'A', 'A'], i: 0 }; } else state.mode = 'over';
  }
  function nudge() {
    if (state.mode !== 'play' || tilted) return;
    for (const b of balls) if (!b.lane) { b.vy -= 95; b.vx += rnd(-55, 55); }
    shake = .2; sfx('nudge'); tiltWarn += 1;
    if (tiltWarn > 2.6) { tilted = true; saveT = 0; frenzy = 0; pop('TILT', CORAL, 'HANDS OFF THE MACHINE'); sfx('tilt'); scene.one = 'stop'; scene.t = 0; } else if (tiltWarn > 1.6) say('CAREFUL! ONE MORE AND IT TILTS', 2);
  }
  const raccFrame = () => { if (!racc.on) return -1; const f = racc.t * 6; return f < 7 ? f | 0 : racc.t < 6.5 ? [6, 7, 8, 9, 8, 7][((racc.t - 7 / 6) * 4 | 0) % 6] : Math.min(15, 10 + ((racc.t - 6.5) * 6 | 0)); };

  function critters(dt) {
    // the snail plods across the middle
    if (snail.alive) { snail.x += snail.dir * 7 * dt; if (snail.x > 140) snail.dir = -1; if (snail.x < 36) snail.dir = 1; }
    else if ((snail.t -= dt) <= 0) { snail.alive = true; snail.dir = Math.random() < .5 ? 1 : -1; snail.x = snail.dir > 0 ? 36 : 140; }
    if (mouse.on) { mouse.x += mouse.dir * 46 * dt; if (mouse.x < -14 || mouse.x > 180) { mouse.on = false; mouse.next = rnd(16, 28); } }
    else if (!multi && (mouse.next -= dt) <= 0) { mouse.on = true; mouse.dir = Math.random() < .5 ? 1 : -1; mouse.x = mouse.dir > 0 ? 8 : 170; say('A MOUSE HAS YOUR BANANA', 2.5); sfx('squeak'); }
    if (drone.on) { drone.t += dt; const k = Math.min(1, drone.t / 1.5, (11 - drone.t) / 1.5); drone.x = -20 + 68 * k + Math.sin(drone.t * 1.3) * 12 * k; drone.y = 176 + O + Math.sin(drone.t * 2.1) * 7; if (drone.t > 11) { drone.on = false; drone.next = rnd(28, 44); } }
    else if ((drone.next -= dt) <= 0) { drone.on = true; drone.t = 0; say('DRONE OVER THE TABLE', 2.5); sfx('buzz'); }
    for (const b of balls) {
      if (snail.alive && round(b, snail, 6, 120)) { snail.alive = false; snail.t = 14; snail.n++; shot(); did('snail'); add(1000 + snail.n * 1000, snail.x, snail.y - 8); sfx('snail'); say('SNAIL MAIL!', 2); }
      if (mouse.on && round(b, mouse, 6, 100)) { mouse.on = false; mouse.next = rnd(18, 30); bananas += 2; shot(); did('mouse'); add(5000, mouse.x, mouse.y - 8); sfx('banana'); pop('BANANA BACK', NANA, '5000'); }
      if (drone.on && drone.t > 1 && round(b, drone, 8, 150)) { drone.on = false; drone.next = rnd(30, 46); shot(); did('drone'); add(7500, drone.x, drone.y - 8); saveT = Math.max(saveT, 15); sfx('zap'); pop('DRONE DOWN', CYAN, 'BALL SAVER ON'); }
    }
  }

  function physics() {
    const dt = 1 / 60 / SUB, live = state.mode === 'play' && !tilted;
    for (let n = 0; n < SUB; n++) {
      for (const f of flips) { const want = live && ((f.dir > 0) !== (swapT > 0) ? input.left : input.right) ? UP : REST, sp = want < f.a ? -26 : 15; const a = sp < 0 ? Math.max(want, f.a + sp * dt) : Math.min(want, f.a + sp * dt); f.w = (a - f.a) / dt; f.a = a; }
      if (state.mode !== 'play') continue;
      for (let i = balls.length - 1; i >= 0; i--) {
        const b = balls[i]; if (b.cool > 0) b.cool -= dt;
        b.vy += G * dt; b.vx -= b.vx * .1 * dt; b.vy -= b.vy * .1 * dt;
        const v = Math.hypot(b.vx, b.vy); if (v > VMAX) { b.vx *= VMAX / v; b.vy *= VMAX / v; }
        b.x += b.vx * dt; b.y += b.vy * dt;
        for (const s of segs) if (s.on) collide(b, s);
        for (const c of bumpers) round(b, c, c.r, 300, () => { c.t = T; bumps++; add(100); did('bump'); sfx('bump', bumpers.indexOf(c)); });
        for (const f of flips) flipHit(b, f);
        for (let j = 0; j < i; j++) { const o = balls[j], dx = b.x - o.x, dy = b.y - o.y, d = Math.hypot(dx, dy); if (d < 2 * R && d > 0) { const nx = dx / d, ny = dy / d, p = (b.vx - o.vx) * nx + (b.vy - o.vy) * ny, m = (2 * R - d) / 2; b.x += nx * m; b.y += ny * m; o.x -= nx * m; o.y -= ny * m; if (p < 0) { b.vx -= p * nx; b.vy -= p * ny; o.vx += p * nx; o.vy += p * ny; } } }
        if (door === 'open' && b.vy < 0 && b.y < 150 + O && b.y > 124 + O && Math.abs(b.x - 64.5) < 16) b.vx += (64.5 - b.x) * 9 * dt; // a little help into the box
        if (sense(b)) continue;
        if (b.y > H + 12 || !(b.x > -20 && b.x < W + 20 && b.y > -20)) drained(b);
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
    if (wait?.auto) { if ((wait.auto -= dt) <= 0) { wait.auto = 0; wait.vy = -rnd(700, 740); sfx('launch'); } }
    else if (wait) { if (input.plunge) { charging = true; state.charge = Math.min(1, state.charge + dt / 1.3); } else if (charging) { wait.vy = -(250 + 520 * state.charge); if (Math.abs(state.charge - band) < .055) { const n = 10000 * (job + 1); add(n); pop('SKILL SHOT', CYAN, String(n)); sfx('bank'); react('thumbs'); saveT = Math.max(saveT, 8); }   // a short pull doesn't get out of the lane, a full one goes right round the arch
      charging = false; state.charge = 0; sfx('launch'); } }
    else { charging = false; state.charge = 0; }
    if (swapT > 0) swapT -= dt; if (!myst.lit && (myst.next -= dt) <= 0) { myst.lit = true; say('MYSTERY BANANA IS LIT: SHOOT THE TOP', 3); }
    missions(dt); if (state.score >= 100000) prize('pinball-100k'); if (state.score >= 300000) prize('pinball-300k'); if (state.score >= 750000) prize('pinball-750k');
    physics(); critters(dt);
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
    g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(bg, 0, 0); if (sx) { g.drawImage(bg, 0, 22, W, H - 22, sx, 22, W, H - 22); g.translate(sx, 0); }
    const blink = (T * 4 | 0) % 2 === 0, fast = (T * 8 | 0) % 2 === 0, playing = state.mode === 'play' || state.mode === 'paused' || state.mode === 'bonus';
    // lights set into the floor
    targets.forEach((t, i) => { const lit = playing ? !t.on || (skill === t.i && blink) : ((T * 3 | 0) + i) % 3 === 0; if (lit) { disc(t.ix, t.iy, 9, skill === t.i && t.on ? CYAN : NANA); disc(t.ix, t.iy, 8, '#2a1c8f'); } mid(KIT[t.i] + (lit ? '' : '_off'), t.ix, t.iy); });
    for (let i = 0; i < 2; i++) { if (locked > i) { disc(51 + i * 27, 139 + O, 6, GREEN); disc(51 + i * 27, 139 + O, 5, '#150c3c'); } mid(door === 'open' && blink ? 'unlock' : locked > i ? 'lock' : 'lock_off', 51 + i * 27, 139 + O); }
    if (door === 'open') for (let k = 0; k < 3; k++) if (((T * 6 | 0) + k) % 3 === 0) { const y = 166 - k * 8 + O; for (let j = 0; j < 4; j++) { rect(64 - j, y + j, 1, 2, GREEN); rect(64 + j, y + j, 1, 2, GREEN); } }
    'GEAR'.split('').forEach((ch, i) => { const x = [8, 22, 149, 163][i]; rect(x, 252 + O, 7, 9, gear[i] ? NANA : '#2a1c6e'); tiny(ch, x + 2, 254 + O, gear[i] ? INK : LILAC); });
    for (let i = 0; i < 5; i++) rect(96 + i * 8, 129 + O, 5, 3, frenzy > 0 ? (fast ? CORAL : NANA) : i < rage ? CORAL : '#2a1c6e');
    if (playing && saveT > 0 && (saveT > 3 || fast)) { rect(77, 322 + O, 25, 9, GREEN); tiny('SAVED', 80, 324 + O, INK); }
    if (T < comboT && blink) for (const x of [30, 162]) for (let j = 0; j < 4; j++) { rect(x - j, 132 + O + j, 1, 2, CYAN); rect(x + j, 132 + O + j, 1, 2, CYAN); }
    tiny('X' + bonusX * (job + 1), 83, 300 + O, DIM); if (extra > 0) tiny('EXTRA', 80, 308 + O, GREEN);
    // targets, door, spinner
    for (const t of targets) if (t.on) { g.fillStyle = skill === t.i && playing && fast ? CYAN : NANA; const n = 10; for (let k = 0; k <= n; k++) g.fillRect(Math.round(t.x1 + (t.x2 - t.x1) * k / n) - 1, Math.round(t.y1 + (t.y2 - t.y1) * k / n) - 1, 3, 2); }
    if (doorSeg.on) rect(56, 124 + O, 18, 2, racc.on && fast ? CORAL : door === 'shut' && knocks ? NANA : LILAC); else rect(57, 111 + O, 16, 13, '#05030f');
    for (let i = 0; i < 4; i++) if (door === 'shut' && i < knocks) rect(58 + i * 4, 127 + O, 2, 2, NANA);
    { const h = Math.round(Math.abs(Math.cos(spin.a)) * 4) + 1; rect(11, 110 + O - (h >> 1), 22, h, Math.sin(spin.a) > 0 ? NANA : CORAL); rect(9, 109 + O, 2, 3, WALL); rect(33, 109 + O, 2, 3, WALL); }
    for (const m of [1, -1]) if (T - slingT[m] < .12) { const X = x => m > 0 ? x : 178 - x; g.fillStyle = NANA; for (let k = 0; k <= 20; k++) g.fillRect(Math.round(X(33 + 18 * k / 20) + m * 1), Math.round(248 + O + 38 * k / 20), 2, 2); }
    if (!lift) for (const c of bumpers) { const lit = T - c.t < .12 || (!playing && ((T * 3 | 0) + bumpers.indexOf(c)) % 3 === 0); disc(c.x, c.y, lit ? 11 : 10, INK); disc(c.x, c.y, lit ? 10 : 9, lit ? CREAM : NANA); disc(c.x, c.y, 7, lit ? NANA : '#2a1c8f'); mid(lit ? 'reel_lit' : 'reel', c.x, c.y); }
    if (!lift) {
      drawScene(g, DX, DY);
      if (snail.alive) mid('snail' + ((T * 6 | 0) % 8), snail.x, snail.y - 3, snail.dir < 0);
      if (mouse.on) mid('mouse' + ((T * 12 | 0) % 8), mouse.x - mouse.dir * 5, mouse.y - 2, mouse.dir < 0);
    }
    if (drone.on) { rect(drone.x - 6, drone.y + 12, 12, 2, '#0e0730'); if (!lift) mid('drone' + ((T * 14 | 0) % 8), drone.x, drone.y - 2); }
    // plunger, flippers, balls
    { const d = Math.round(state.charge * 9); rect(177, 327 + O + d, 6, 12, LILAC); rect(175, 326 + O + d, 10, 2, CORAL); }
    if (!lift) for (const f of flips) { capsule(f, 1, INK); capsule(f, 0, tilted ? '#8a84a8' : NANA); disc(f.px, f.py, 1, CORAL); }
    if (!lift) for (const b of balls) g.drawImage(ballPic, Math.round(b.x) - 4, Math.round(b.y) - 4);
    floats = floats.filter(f => T - f.t < .9); for (const f of floats) tiny(f.s, Math.max(2, Math.min(W - f.s.length * 4 - 2, Math.round(f.x - f.s.length * 2))), Math.round(f.y - (T - f.t) * 16), CREAM);
    g.setTransform(1, 0, 0, 1, 0, 0);
    if (flash > 0 && !calm && fast) { g.globalAlpha = .18; rect(0, 22, W, H - 22, CREAM); g.globalAlpha = 1; }
    if (!lift) over();
  }
  function hudLine(playing, blink) {
    let line = ticker && T < ticker.until ? ticker.s : null;
    if (!line && playing) line = tilted ? 'TILT' : multi ? 'MULTIBALL! SHOOT THE BOX' : state.atPlunger ? 'LET GO IN THE BLUE FOR A SKILL SHOT' : swapT > 0 ? 'FLIPPERS SWAPPED! ' + Math.ceil(swapT) : boss ? 'SHOWDOWN! HITS LEFT ' + boss.hp + '  TIME ' + Math.ceil(boss.left) : mission?.on ? mission.s + ' ' + mission.got + '/' + mission.n + '  TIME ' + Math.ceil(mission.left) : door === 'open' ? 'SHOOT THE KIT IN THE BOX' : racc.on ? 'RACCOON! HIT THE DOOR' : ['HIT THE YELLOW KIT TARGETS', 'JOB ' + (job + 1) + ': ' + JOBS[job % JOBS.length], 'LOCK 3 KITS FOR MULTIBALL'][(T / 4 | 0) % 3];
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
      rect(56, 296, 80, 12, INK); rect(57, 297, 78, 10, '#2a1c8f'); rect(58, 298, n, 8, c); { const bx = 58 + Math.round((band - .055) * 76), bw = Math.round(.11 * 76); rect(bx, 297, bw, 1, CYAN); rect(bx, 306, bw, 1, CYAN); rect(bx, 297, 1, 10, CYAN); rect(bx + bw, 297, 1, 10, CYAN); } tiny('POWER', 'c', 288, CREAM);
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
  function drawOver(to) { const keep = g; g = to; g.clearRect(0, 0, W, H); over(); g = keep; }
  function paint(to, fn) { const keep = g; g = to; fn({ text, tiny, spr, mid, rect, disc }); g = keep; }
  function panel(y, h, fn) { g.globalAlpha = .9; rect(18, y, W - 36, h, INK); g.globalAlpha = 1; rect(18, y, W - 36, 1, PURPLE); rect(18, y + h - 1, W - 36, 1, PURPLE); rect(18, y, 1, h, PURPLE); rect(W - 19, y, 1, h, PURPLE); fn(); }

  let owed = 0;
  function frame(sec) { owed = Math.min(owed + sec, .1); if (state.mode === 'paused') owed = 0; while (owed >= 1 / 60) { owed -= 1 / 60; step(); } draw(); }
  return { frame, press, input, state, step, draw, drawScene, drawOver, paint, cheat: { openDoor, nudge, noSave() { saveT = 0; } }, won: () => won.slice(), peek: () => ({ chain: T < chainT ? chain : 0, boss, mission, myst, swapT, band, slingT, spin, frenzy, flash, shake, balls, door, pending, bonus, snail, mouse, drone, knocks, gear, locked, multi, job, kits, T, racc, scene, saveT, tilted, flips, targets, segs, bumpers }) };
}
