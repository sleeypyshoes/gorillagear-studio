// The pinball machine as one three.js object, real size in metres, so it can stand in the 3D room.
// machine.root sits on the floor with the player's end towards +z. Call machine.update(seconds) every frame.
import * as THREE from '../vendor/three.module.min.js';
import { makeGame, W, H } from './game.js';

export const S = 0.0027;            // metres for one table pixel: the playfield is 0.52 m wide
const TOP = 22, LEN = H - TOP;      // the table's picture without the score strip
const HT = 345, TILT = 0.115;       // height of the middle of the table, and its slope
const NANA = 0xffd93d, PURPLE = 0x4834e1, INK = 0x0b0720, LILAC = 0xd8ceff, CORAL = 0xff5d6c, DEEP = 0x2a1c8f;

export function makeMachine({ backdrop = null, pics = {}, onPrize = null, sheet, art, sound, store, calm }) {
  const cv = (w, h) => { const c = document.createElement('canvas'); c.width = w; c.height = h; return c; };
  const low = cv(W, H), game = makeGame({ canvas: low, sheet, art, sound, store, calm, lift: true, backdrop, onPrize });
  const tex = c => { const t = new THREE.CanvasTexture(c); t.magFilter = t.minFilter = THREE.NearestFilter; t.generateMipmaps = false; t.colorSpace = THREE.SRGBColorSpace; return t; };
  const pic = (img, rx = 1, ry = 1, oy = 0) => { const t = new THREE.Texture(img); t.magFilter = t.minFilter = THREE.NearestFilter; t.generateMipmaps = false; t.colorSpace = THREE.SRGBColorSpace; t.repeat.set(rx, ry); t.offset.y = oy; t.needsUpdate = true; return t; };
  const mat = (color, o = {}) => new THREE.MeshLambertMaterial({ color, ...o });
  const box = (w, h, d, m, x = 0, y = 0, z = 0, to) => { const b = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), typeof m === 'number' ? mat(m) : m); b.position.set(x, y, z); (to || tab).add(b); return b; };
  const X = px => px - W / 2, Z = py => py - TOP - LEN / 2;

  const root = new THREE.Group(), m = new THREE.Group(); m.scale.setScalar(S); root.add(m);
  const tab = new THREE.Group(); tab.position.y = HT; tab.rotation.x = TILT; m.add(tab);

  // the playfield: the game's own picture, flat
  const fieldTex = tex(low), fg = new THREE.PlaneGeometry(W, LEN); fg.rotateX(-Math.PI / 2);
  { const uv = fg.attributes.uv; for (let i = 0; i < uv.count; i++) uv.setY(i, uv.getY(i) * LEN / H); }
  tab.add(new THREE.Mesh(fg, new THREE.MeshBasicMaterial({ map: fieldTex })));
  // every wall of the game stands up
  const p0 = game.peek(), wallMat = { 1: mat(LILAC), 4: mat(NANA), 5: mat(CORAL) };
  for (const s of p0.segs) {
    if (s.ghost) continue;
    const dx = s.x2 - s.x1, dy = s.y2 - s.y1, w = box(Math.hypot(dx, dy) + 1.2, 7, 1.6, wallMat[s.c || 1], X((s.x1 + s.x2) / 2), 3.5, Z((s.y1 + s.y2) / 2));
    w.rotation.y = -Math.atan2(dy, dx);
  }
  const targets = p0.targets.map(s => { const dx = s.x2 - s.x1, dy = s.y2 - s.y1, t = box(Math.hypot(dx, dy), 6, 2.6, mat(NANA, { emissive: 0x554400 }), X((s.x1 + s.x2) / 2), 3, Z((s.y1 + s.y2) / 2)); t.rotation.y = -Math.atan2(dy, dx); return t; });
  // cabinet, rails, legs and the back box
  box(W + 22, 86, LEN + 26, PURPLE, 0, -44.5, 2);
  for (const sx of [-1, 1]) { box(7, 22, LEN + 26, INK, sx * (W / 2 + 7.5), 6, 2); box(3, 3, LEN + 26, NANA, sx * (W / 2 + 7.5), 18, 2); if (pics.side) { const a = new THREE.Mesh(new THREE.PlaneGeometry(LEN + 22, 82), new THREE.MeshLambertMaterial({ map: pic(pics.side) })); a.position.set(sx * (W / 2 + 11.2), -44.5, 2); a.rotation.y = sx * Math.PI / 2; tab.add(a); } else box(1, 60, LEN - 20, NANA, sx * (W / 2 + 11.6), -44, 2);
    const fb = new THREE.Mesh(new THREE.CylinderGeometry(4, 4, 3, 12), mat(CORAL)); fb.rotation.z = Math.PI / 2; fb.position.set(sx * (W / 2 + 12), -6, LEN / 2 - 6); tab.add(fb); }   // flipper buttons
  box(W + 22, 16, 9, INK, 0, 3, LEN / 2 + 10.5); box(W + 22, 4, 11, NANA, 0, 13, LEN / 2 + 10.5); box(W + 22, 22, 7, INK, 0, 6, -LEN / 2 - 7.5);
  box(46, 34, 2, INK, 0, -40, LEN / 2 + 15.5); for (const sx of [-1, 1]) box(8, 14, 3, CORAL, sx * 10, -38, LEN / 2 + 16.5);
  box(14, 14, 16, NANA, W / 2 - 4, -22, LEN / 2 + 22);                       // the plunger knob
  for (const sx of [-1, 1]) for (const sz of [-1, 1]) box(9, HT - 40, 9, LILAC, sx * (W / 2 + 4), (HT - 40) / 2, sz * (LEN / 2 - 6), m);
  { const sb = new THREE.Mesh(new THREE.CylinderGeometry(5, 5, 3, 12), mat(NANA, { emissive: 0x665500 })); sb.rotation.x = Math.PI / 2; sb.position.set(-W / 2 + 8, -14, LEN / 2 + 15.5); tab.add(sb); }   // start button
  const BY = HT + 86, BZ = -LEN / 2 - 34;
  box(W + 30, 178, 62, PURPLE, 0, BY + 89, BZ, m); box(W + 34, 8, 66, NANA, 0, BY + 181, BZ, m); box(W + 10, 120, 40, INK, 0, BY - 56, BZ + 4, m);
  const glassC = cv(196, 148), glassTex = tex(glassC), glassG = glassC.getContext('2d');
  const glass = new THREE.Mesh(new THREE.PlaneGeometry(196, 148), new THREE.MeshBasicMaterial({ map: glassTex })); glass.position.set(0, BY + 92, BZ + 31.4); m.add(glass);
  box(204, 156, 1, INK, 0, BY + 92, BZ + 30.8, m);

  // the gorilla and his box stand up at the back of the table
  const stand = (c, t, w, h) => new THREE.Mesh(new THREE.PlaneGeometry(w, h), new THREE.MeshBasicMaterial({ map: t, transparent: true, alphaTest: .5, side: THREE.DoubleSide }));
  const critter = name => { const q = art.sprites[name + '0'], c = cv(q[2], q[3]), t = tex(c), mesh = stand(c, t, q[2], q[3]); mesh.visible = false; tab.add(mesh); return { name, c, g: c.getContext('2d'), t, mesh, w: q[2], h: q[3], f: -1 }; };
  const snail = critter('snail'), mouse = critter('mouse'), drone = critter('drone');
  function pose(k, on, x, y, up, frame, flip) {
    k.mesh.visible = !!on; if (!on) return; k.mesh.position.set(X(x), up + k.h / 2, Z(y)); k.mesh.scale.x = flip ? -1 : 1;
    if (frame !== k.f) { k.f = frame; const q = art.sprites[k.name + frame]; k.g.clearRect(0, 0, k.w, k.h); k.g.drawImage(sheet, q[0], q[1], q[2], q[3], 0, 0, q[2], q[3]); k.t.needsUpdate = true; }
  }
  // bumpers, flippers, balls
  const capC = n => { const q = art.sprites[n], c = cv(22, 22), g = c.getContext('2d'); g.fillStyle = n === 'reel' ? '#ead9a8' : '#fff6de'; g.beginPath(); g.arc(11, 11, 11, 0, 7); g.fill(); g.fillStyle = n === 'reel' ? '#d9c48a' : '#ffd93d'; g.beginPath(); g.arc(11, 11, 7, 0, 7); g.fill(); g.fillStyle = 'rgba(0,0,0,0)'; g.beginPath(); g.arc(11, 11, 11, 0, 7); g.fill(); g.drawImage(sheet, q[0], q[1], q[2], q[3], (22 - q[2]) >> 1, (22 - q[3]) >> 1, q[2], q[3]); return tex(c); };
  const capOff = new THREE.MeshBasicMaterial({ map: capC('reel') }), capOn = new THREE.MeshBasicMaterial({ map: capC('reel_lit') }), wood = mat(0x8a4f24), sideOff = mat(CORAL), sideOn = mat(0xfff6de, { emissive: 0xffd93d });
  const bumpers = p0.bumpers.map(b => { const g = new THREE.Group(); g.position.set(X(b.x), 0, Z(b.y)); const body = new THREE.Mesh(new THREE.CylinderGeometry(9.5, 7.5, 10, 16), wood); body.position.y = 5; const ring = new THREE.Mesh(new THREE.CylinderGeometry(10.5, 10.5, 2.5, 16), sideOff); ring.position.y = 10.5; const cap = new THREE.Mesh(new THREE.CircleGeometry(9.5, 16), capOff); cap.rotation.x = -Math.PI / 2; cap.position.y = 11.9; g.add(body, ring, cap); tab.add(g); return { g, body, ring, cap }; });
  const flipMat = mat(NANA, { emissive: 0x332200 }), flipGrey = mat(0x8a84a8);
  const flips = p0.flips.map(f => { const g = new THREE.Group(); g.position.set(X(f.px), 0, Z(f.py)); const shape = new THREE.Shape(); shape.absarc(0, 0, 3.6, Math.PI / 2, Math.PI * 1.5); shape.absarc(29, 0, 2.5, -Math.PI / 2, Math.PI / 2); const geo = new THREE.ExtrudeGeometry(shape, { depth: 6, bevelEnabled: false }); geo.rotateX(Math.PI / 2); geo.translate(0, 6.5, 0); const arm = new THREE.Mesh(geo, flipMat); const pin = new THREE.Mesh(new THREE.CylinderGeometry(1.6, 1.6, 8, 8), mat(CORAL)); pin.position.y = 4; g.add(arm, pin); tab.add(g); return { g, arm }; });
  const ballGeo = new THREE.SphereGeometry(4.5, 14, 10), ballMat = new THREE.MeshPhongMaterial({ color: 0xdedaf2, specular: 0xffffff, shininess: 90, emissive: 0x262238 });
  const shadeGeo = new THREE.CircleGeometry(4.6, 12); shadeGeo.rotateX(-Math.PI / 2); const shadeMat = new THREE.MeshBasicMaterial({ color: 0x05030f, transparent: true, opacity: .45 });
  const balls = Array.from({ length: 4 }, () => { const b = new THREE.Mesh(ballGeo, ballMat), s = new THREE.Mesh(shadeGeo, shadeMat); b.visible = s.visible = false; tab.add(b, s); return { b, s }; });
  const plunger = box(5, 5, 30, LILAC, X(180), 4, Z(H - 1) + 14);
  const lamp = new THREE.PointLight(0xfff0d0, 1.1, 900, 1.2); lamp.position.set(0, 150, 40); tab.add(lamp);

  let lastGlass = '';
  // ---------- the stage at the back: a slab of temple stone, a painted jungle behind it, the Gorilla Box and the gorilla's plinth ----------
  const stone = mat(0x77806c), dark = mat(0x4c5547), SY = 6;
  box(102, SY, 84, stone, X(91), SY / 2, Z(85)); box(106, 2, 4, dark, X(91), 1, Z(128)); for (let i = 0; i < 6; i++) box(1, SY + .3, 84.4, dark, X(48 + i * 17), SY / 2, Z(85));
  if (pics.board) { const b = new THREE.Mesh(new THREE.PlaneGeometry(W - 4, 62), new THREE.MeshBasicMaterial({ map: pic(pics.board, 1, .56, .1) })); b.position.set(0, 31, -LEN / 2 + 1.2); tab.add(b); }
  { const pl = new THREE.Mesh(new THREE.CylinderGeometry(17, 19, 4, 14), dark); pl.position.set(X(113), SY + 2, Z(103)); tab.add(pl); }
  const gb = new THREE.Group(); gb.position.set(X(65), SY, Z(114)); tab.add(gb);
  box(30, 48, 22, PURPLE, 0, 24, 0, gb); box(31.5, 2.5, 23.5, INK, 0, 1.25, 0, gb); box(31, 7, 23, DEEP, 0, 51.5, 0, gb); box(31.5, 1.2, 23.5, INK, 0, 55.6, 0, gb);
  for (const sx of [-1, 1]) { box(5, 4, .8, INK, sx * 11, 51.5, 11.6, gb); box(1.4, 1.4, 1, LILAC, sx * 12, 51.5, 12, gb); box(1.4, 1.4, 1, LILAC, sx * 10, 51.5, 12, gb); }
  { const c = cv(48, 9); game.paint(c.getContext('2d'), ({ tiny, rect }) => { rect(0, 0, 48, 9, '#2a1c8f'); tiny('GORILLAGEAR', 2, 2, '#ffd93d'); }); const n = new THREE.Mesh(new THREE.PlaneGeometry(15, 3.2), new THREE.MeshBasicMaterial({ map: tex(c) })); n.position.set(0, 51.5, 11.62); gb.add(n); }
  box(.9, 9, .9, INK, 11, 60, -7, gb); { const k = new THREE.Mesh(new THREE.SphereGeometry(1.5, 8, 6), mat(CORAL, { emissive: 0x661020 })); k.position.set(11, 65, -7); gb.add(k); }
  box(25, 43, .4, INK, 0, 24.5, 11.05, gb); const glow = new THREE.Mesh(new THREE.PlaneGeometry(23, 41), new THREE.MeshBasicMaterial({ color: 0xffd93d })); glow.position.set(0, 24.5, 11.3); glow.visible = false; gb.add(glow);
  const hinge = new THREE.Group(); hinge.position.set(-12.6, 0, 11.6); gb.add(hinge);
  { const c = cv(25, 43), g = c.getContext('2d'); g.fillStyle = '#0b0720'; g.fillRect(0, 0, 25, 43); g.fillStyle = '#5a45f0'; g.fillRect(2, 2, 21, 39); g.fillStyle = '#4834e1'; g.fillRect(2, 22, 21, 19);
    g.fillStyle = '#8f80ff'; for (let i = 0; i < 12; i++) { g.fillRect(4 + i, 16 - i, 2, 1); g.fillRect(9 + i, 34 - i, 1, 1); } g.fillStyle = '#0b0720'; g.fillRect(19, 18, 2, 9); g.fillStyle = '#b9a8ff'; g.fillRect(20, 19, 1, 7);
    const d = box(25, 43, 1.4, [mat(DEEP), mat(DEEP), mat(DEEP), mat(DEEP), new THREE.MeshBasicMaterial({ map: tex(c) }), mat(DEEP)], 12.5, 24.5, 0, hinge); d.userData.door = true; }
  let doorAt = 0, raccT = 0, flyT = 9, wasCaught = false;
  // the apron at the player's end, with its two cards, and the plastics over the slingshots
  const card = (lines, col) => { const c = cv(52, 12); game.paint(c.getContext('2d'), ({ text, rect }) => { rect(0, 0, 52, 12, '#fff6de'); rect(0, 0, 52, 1, col); rect(0, 11, 52, 1, col); for (let i = 0; i < 5; i++) rect(8 + i * 8, 4, 4, 4, i % 2 ? col : '#ffd93d'); }); return tex(c); };
  [[38, 70, 'FLIP', '#4834e1'], [139, 64, 'FLIP', '#ff5d6c']].forEach(([cx, w, lines, col]) => {
    const a = box(w, 7, 17, DEEP, X(cx), 3.5, Z(H - 9)); a.rotation.x = .12; const cd = new THREE.Mesh(new THREE.PlaneGeometry(44, 10), new THREE.MeshBasicMaterial({ map: card(lines, col) })); cd.rotation.x = -Math.PI / 2 + .12; cd.position.set(X(cx), 7.4, Z(H - 9)); tab.add(cd); });
  for (const sl of p0.segs) if (sl.kind === 'sling') {
    const sh = new THREE.Shape(); sh.moveTo(X(sl.x1), -Z(sl.y1)); sh.lineTo(X(sl.x2), -Z(sl.y2)); sh.lineTo(X(sl.x2), -Z(sl.y2 + 29)); sh.closePath();
    const geo = new THREE.ExtrudeGeometry(sh, { depth: 1, bevelEnabled: false }); geo.rotateX(-Math.PI / 2); const pm = new THREE.Mesh(geo, mat(NANA, { emissive: 0x4d3d00 })); pm.position.y = 8.5; tab.add(pm);
    for (const [px, py] of [[sl.x1, sl.y1], [sl.x2, sl.y2], [sl.x2, sl.y2 + 29]]) { const po = new THREE.Mesh(new THREE.CylinderGeometry(1.3, 1.3, 9, 8), mat(0xfff6de)); po.position.set(X(px), 4.5, Z(py)); tab.add(po); }
  }
  // 3D models made in Meshy from GORILLAGEAR's own drawings. Each loads by itself; until it has (or if it can't) the drawn one stays.
  // A model's texture sheet has white between its islands, which shows as pale speckles when the model is small.
  // Spread each island's own colour over the white, then the sheet can be shrunk smoothly.
  const bleed = (map, dye) => { try {
    const im = map.image, w = im.width, h = im.height, c = cv(w, h), g = c.getContext('2d', { willReadFrequently: true }); g.drawImage(im, 0, 0);
    const id = g.getImageData(0, 0, w, h), d = id.data, n = w * h; let bg = new Uint8Array(n), left = 0;
    for (let i = 0; i < n; i++) if (d[i * 4] > 246 && d[i * 4 + 1] > 246 && d[i * 4 + 2] > 246) { bg[i] = 1; left++; }
    if (dye) { for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) if (dye(x / w, y / h)) { const i = (y * w + x) * 4, l = Math.pow((d[i] * .3 + d[i + 1] * .5 + d[i + 2] * .2) / 255, 1.3); d[i] = 96 * l; d[i + 1] = 66 * l; d[i + 2] = 255 * l; } left = left || 1; }
    else if (left < n * .02 || left > n * .95) return map;
    for (let pass = 0; pass < 48 && left > 1 && !dye; pass++) { const nb = bg.slice();
      for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) { const i = y * w + x; if (!bg[i]) continue;
        const j = x > 0 && !bg[i - 1] ? i - 1 : x < w - 1 && !bg[i + 1] ? i + 1 : y > 0 && !bg[i - w] ? i - w : y < h - 1 && !bg[i + w] ? i + w : -1;
        if (j >= 0) { d[i * 4] = d[j * 4]; d[i * 4 + 1] = d[j * 4 + 1]; d[i * 4 + 2] = d[j * 4 + 2]; nb[i] = 0; left--; } }
      bg = nb; }
    g.putImageData(id, 0, 0); const t = new THREE.CanvasTexture(c); t.flipY = map.flipY; t.colorSpace = map.colorSpace; t.wrapS = map.wrapS; t.wrapT = map.wrapT; t.channel = map.channel; return t;
  } catch (e) { return map; } };
  const flat = (o, dye) => { const done = new Map(); o.traverse(q => { if (q.isMesh && q.material.map) { const old = q.material.map; if (!done.has(old)) done.set(old, bleed(old, dye)); const map = done.get(old); map.colorSpace = THREE.SRGBColorSpace; map.magFilter = THREE.NearestFilter; map.minFilter = THREE.LinearMipmapLinearFilter; map.generateMipmaps = true; map.needsUpdate = true; q.material = new THREE.MeshBasicMaterial({ map }); q.frustumCulled = false; } }); };
  const models = {}, loading = import('../vendor/loaders/GLTFLoader.js').then(({ GLTFLoader }) => new GLTFLoader()).catch(() => null);
  // tall: height in table pixels. Stands on the table at (px, py) with its middle over that spot.
  const PRIZE = { banana: 'banana', snail: 'snail', drone: 'drone', racc: 'racc', palm: 'palm' };   // the room has these five already, as its prizes
  const DYE = { gorilla: (u, v) => u < .5 && v > .36 && u > .012 };   // the back of his cape, which is pale on the sheet: make it GORILLAGEAR purple
  const model = (name, tall, then) => loading.then(L => L && L.load(new URL(PRIZE[name] ? `../models/prize-${PRIZE[name]}.gltf` : `./models/${name}/${name}.gltf`, import.meta.url).href, gltf => {
    const m = gltf.scene; flat(m, DYE[name]); const b = new THREE.Box3().setFromObject(m), size = b.getSize(new THREE.Vector3()), k = tall / size.y;
    m.scale.setScalar(k); m.position.set(-(b.min.x + size.x / 2) * k, -b.min.y * k, -(b.min.z + size.z / 2) * k);
    const g = new THREE.Group(); g.add(m); tab.add(g); models[name] = g; then && then(g, gltf);
  }, undefined, () => {}));
  // The gorilla has a skeleton and real moves. What the game makes him do picks the move; then he goes back to standing.
  let ape = null, mixer = null, apeClip = '', nowMove = null; const moves = {};
  const MOVE = { caught: 'Victory_Cheer', sit: 'Shrug', chest: 'Chest_Pound_Taunt', fright: 'Angry_Stomp', stop: 'Angry_Stomp', shrug: 'Shrug', thumbs: 'Victory_Cheer', salute: 'Victory_Cheer', flex: 'Chest_Pound_Taunt', wave: 'Big_Wave_Hello', banana: 'Confused_Scratch' };
  model('gorilla', 64, (g, gltf) => {
    g.position.set(X(113), SY + 4, Z(104)); mixer = new THREE.AnimationMixer(g.children[0]);
    for (const c of gltf.animations) { c.tracks = c.tracks.filter(t => !/Hips\.position|Root\.position|Armature\.position/i.test(t.name) || true); moves[c.name] = mixer.clipAction(c); }
    g.userData.y0 = g.children[0].position.y; ape = g; play('Idle', true);
  });
  const find = n => moves[n] || moves[Object.keys(moves).find(k => k.toLowerCase().replace(/[^a-z]/g, '').startsWith(n.toLowerCase().replace(/[^a-z]/g, '').slice(0, 8)))];
  function play(n, loop) {
    const a = find(n) || find('Idle'); if (!a || a === nowMove) return; a.reset(); a.setLoop(loop ? THREE.LoopRepeat : THREE.LoopOnce, Infinity); a.clampWhenFinished = true;
    if (nowMove) a.crossFadeFrom(nowMove, .25, false); a.play(); nowMove = a; nowMove.once = !loop;
  }
  // the snail and the mouse as models, a spinning coin on the spinner, and bananas and trees for show
  model('snail', 18, g => { g.visible = false; }); model('mouse', 18, g => { g.visible = false; });
  model('coin', 15, g => g.position.set(X(22), 9, Z(110 + 4)));
  model('palm', 54, g => { g.position.set(X(50), SY, Z(52)); g.rotation.y = .5; }); model('tree', 52, g => { g.position.set(X(134), SY, Z(52)); g.rotation.y = -.4; });
  model('racc', 20, g => { gb.add(g); g.visible = false; }); model('drone', 12, g => { g.visible = false; });
  model('rock', 30, g => { g.position.set(X(96), SY, Z(52)); }); model('banana', 16, g => { g.position.set(X(94), 16, Z(30)); g.visible = false; });   // the mystery banana, over the top of the arch
  function update(sec) {
    game.frame(sec); fieldTex.needsUpdate = true;
    const p = game.peek(), T = p.T, st = game.state;
    if (ape) {
      const want = p.scene.one && MOVE[p.scene.one] ? p.scene.one : '';
      if (want !== apeClip) { apeClip = want; if (want) play(MOVE[want], false); }
      if (nowMove && nowMove.once && (!nowMove.isRunning() || nowMove.time >= nowMove.getClip().duration - .05)) nowMove = (play(p.frenzy > 0 || p.multi || p.chain >= 4 ? 'FunnyDancing' : p.boss ? 'Angry_Stomp' : 'Idle', true), nowMove);
      else if (nowMove && !nowMove.once) play(p.frenzy > 0 || p.multi || p.chain >= 4 ? 'FunnyDancing' : p.boss ? 'Angry_Stomp' : 'Idle', true);
      { const big = p.boss ? 1.55 : 1; ape.scale.setScalar(ape.scale.x + (big - ape.scale.x) * Math.min(1, sec * 4)); }   // the showdown: he grows
      mixer.update(sec); ape.rotation.y = Math.sin(T * .7) * .1; ape.children[0].position.y = ape.userData.y0 + Math.abs(Math.sin(T * 1.6)) * 1.2; ape.rotation.x = -.3;   // leaning back a little, so the player looking down sees his face
    }
    // the box: its door swings open when it is unlocked, and stands ajar while the raccoon peeks out
    const caught = p.scene.one === 'caught'; if (caught && !wasCaught) flyT = 0; wasCaught = caught; flyT += sec; raccT = p.racc.on ? raccT + sec : 0;
    const openTo = p.door === 'open' ? 1.9 : p.racc.on || flyT < 1 ? .95 : 0; doorAt += (openTo - doorAt) * Math.min(1, sec * 7); hinge.rotation.y = -doorAt; glow.visible = doorAt > .15 && (p.door === 'open' ? (T * 4 | 0) % 2 === 0 : false);
    const rc = models.racc; if (rc) { const fly = flyT < 1.1; rc.visible = p.racc.on || fly; if (fly) { rc.position.set(flyT * 30, 8 + Math.sin(flyT / 1.1 * Math.PI) * 60, 14 + flyT * 40); rc.rotation.set(flyT * 9, flyT * 6, 0); } else { const u = Math.min(1, raccT * 4); rc.position.set(3, 2 + Math.abs(Math.sin(T * 6)) * 2 * u, 4 + u * 9); rc.rotation.set(0, Math.sin(T * 3) * .4, 0); } }
    const crawl = (g, q, on, x, y, dir, hop) => { if (!g) return false; q.mesh.visible = false; g.visible = !!on; if (on) { g.position.set(X(x), hop, Z(y)); g.rotation.y = dir < 0 ? -Math.PI / 2 : Math.PI / 2; } return true; };
    if (models.coin) { models.coin.rotation.y = p.spin.a + T * .6; }
    if (models.banana) { models.banana.visible = !!p.myst?.lit; models.banana.rotation.y = T * 3; models.banana.position.y = 16 + Math.abs(Math.sin(T * 4)) * 5; }
    p.targets.forEach((t, i) => { targets[i].position.y = t.on ? 3 : -3.2; });
    p.bumpers.forEach((b, i) => { const on = T - b.t < .12 || (st.mode !== 'play' && st.mode !== 'paused' && ((T * 3 | 0) + i) % 3 === 0), q = bumpers[i]; q.cap.material = on ? capOn : capOff; q.ring.material = on ? sideOn : sideOff; q.ring.position.y = T - b.t < .08 ? 8.5 : 10.5; });
    p.flips.forEach((f, i) => { flips[i].g.rotation.y = -Math.atan2(Math.sin(f.a), f.dir * Math.cos(f.a)); flips[i].arm.material = p.tilted ? flipGrey : flipMat; });
    balls.forEach((q, i) => { const b = p.balls[i]; q.b.visible = q.s.visible = !!b; if (b) { q.b.position.set(X(b.x), 4.5, Z(b.y)); q.b.rotation.x += b.vy * sec / 4.5; q.b.rotation.z -= b.vx * sec / 4.5; q.s.position.set(X(b.x) + 1.5, .3, Z(b.y) + 1.5); } });
    pose(snail, p.snail.alive, p.snail.x, p.snail.y, -1, (T * 6 | 0) % 8, p.snail.dir < 0);
    pose(mouse, p.mouse.on, p.mouse.x - p.mouse.dir * 5, p.mouse.y, -1, (T * 12 | 0) % 8, p.mouse.dir < 0);
    if (crawl(models.snail, snail, p.snail.alive, p.snail.x, p.snail.y, p.snail.dir, 0)) models.snail.scale.set(1 + Math.sin(T * 5) * .08, 1 - Math.sin(T * 5) * .05, 1);
    crawl(models.mouse, mouse, p.mouse.on, p.mouse.x - p.mouse.dir * 5, p.mouse.y, p.mouse.dir, Math.abs(Math.sin(T * 14)) * 3);
    pose(drone, p.drone.on, p.drone.x, p.drone.y, 16 + Math.sin(T * 3) * 2, (T * 14 | 0) % 8, false);
    if (models.drone) { drone.mesh.visible = false; models.drone.visible = !!p.drone.on; models.drone.position.set(X(p.drone.x), 16 + Math.sin(T * 3) * 2, Z(p.drone.y)); models.drone.rotation.set(Math.sin(T * 2) * .15, Math.PI / 2 + Math.sin(T * 1.3) * .3, 0); }
    plunger.position.z = Z(H - 1) + 14 + st.charge * 12;
    tab.position.x = p.shake > 0 && !calm ? Math.sin(T * 90) * 1.5 : 0;
    const key = st.score + '|' + st.ball + '|' + st.mode + '|' + (T * 2 | 0) % 2;
    if (key !== lastGlass) { lastGlass = key; game.paint(glassG, ({ text, tiny, rect, mid }) => {
      rect(0, 0, 196, 148, '#0b0720'); if (pics.glass) glassG.drawImage(pics.glass, 0, 14, 196, 112, 0, 0, 196, 112); else for (let i = 0; i < 60; i++) rect((i * 53) % 196, (i * 31) % 100, 1, 1, i % 3 ? '#4a39b8' : '#b9a8ff');
      const cx = s => (196 - s.length * 16) >> 1; text('GORILLA BOX', cx('GORILLA BOX'), 5, '#ffd93d', 2, '#0b0720'); text('PINBALL', (196 - 56) >> 1, 24, '#fff6de', 1, '#0b0720');
      rect(0, 112, 196, 2, '#ffd93d'); rect(0, 114, 196, 34, '#120600');
      const sc = String(st.score).padStart(7, '0'); text(sc, cx(sc) - 30, 119, '#ff8a1f', 2);
      const playing = st.mode === 'play' || st.mode === 'paused' || st.mode === 'bonus';
      const l = playing ? 'BALL ' + Math.min(3, st.ball) : (T * 2 | 0) % 2 ? 'PRESS START' : ''; text(l, playing ? 140 : (196 - l.length * 8) >> 1, playing ? 123 : 138, playing ? '#ffb347' : '#ff8a1f'); for (let y = 115; y < 148; y += 2) rect(0, y, 196, 1, 'rgba(0,0,0,.45)');
    }); glassTex.needsUpdate = true; }
  }
  return { root, game, update, tableHeight: HT * S, ball: () => { const b = game.peek().balls[0]; return b ? { x: X(b.x) * S, z: Z(b.y) * S } : null; } };
}
