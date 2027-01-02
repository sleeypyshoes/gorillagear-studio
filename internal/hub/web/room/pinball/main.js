// The page: the top-down table filling the screen, and every way of pressing.
import { W, H, PRIZES, makeGame } from './game.js';
import { makeSound } from './sound.js';
import art from './art/sheet.js';

const $ = id => document.getElementById(id), view = $('table');
let store = null; try { store = localStorage; } catch {}
const TUNE = document.documentElement.dataset.tune || null;   // no file named on <html data-tune>: the 8-bit tune written in code plays
const host = window.parent !== window ? window.parent : null, tell = m => { try { host?.postMessage({ gbpin: true, ...m }, location.origin); } catch {} };
const sound = makeSound('', TUNE), sheet = new Image(); sheet.src = 'art/sheet.webp';
const jungle = new Image(); jungle.src = 'art/jungle.png';
const pics = {}; const more = ['mush', 'case', 'fogm', 'camk', 'lamp', 'lampoff', 'picks', 'critters', 'gimbal', 'lens', 'room', 'sloth'].map(n => { const i = new Image(); i.src = `art/${n}.png`; return i.decode().then(() => { pics[n] = i; }).catch(() => {}); });
const floors = ['mid', 'low'].map(n => { const i = new Image(); i.src = `art/${n}.png`; return i; });
try { await sheet.decode(); await jungle.decode().catch(() => {}); await Promise.all(floors.map(i => i.decode().catch(() => {}))); await Promise.all(more); run(); } catch (e) { $('wait').textContent = 'The game didn’t load. Reload the page to try again.'; console.error(e); }

function run() {
  $('wait').remove();
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const prizes = () => { const ul = $('prizes'), have = game.won(); ul.textContent = ''; for (const q of PRIZES) { const li = document.createElement('li'); li.textContent = (have.includes(q.id) ? '★ ' : '☆ ') + q.name.toLowerCase().replace(/(^|\s)\w/g, c => c.toUpperCase()) + ': ' + q.how; if (have.includes(q.id)) li.className = 'won'; ul.append(li); } };
  const game = makeGame({ canvas: view, sheet, art, sound, store, calm, backdrop: jungle.naturalWidth ? jungle : null, floors: floors.map(i => i.naturalWidth ? i : null), pics, onTalk: t => talk(t), onPrize: p => { prizes(); tell({ event: 'prize', id: p.id }); } }), { input, press, state } = game; prizes();
  window.Pinball = game;
  // the gorilla's chat box: his face from the game's own art, and a line that types itself out
  const face = $('face').getContext('2d'); face.imageSmoothingEnabled = false; face.drawImage(sheet, art.clips.ready[0][0] + 59, art.clips.ready[0][1] + 13, 26, 26, 0, 0, 26, 26);
  let talkT = 0, typing = 0;
  function talk(t) { const box = $('talk'), out = $('says'); clearTimeout(talkT); clearInterval(typing); box.hidden = false; let n = 0; out.textContent = ''; typing = setInterval(() => { out.textContent = t.slice(0, ++n); if (n >= t.length) clearInterval(typing); }, calm ? 0 : 22); talkT = setTimeout(() => { box.hidden = true; }, 3800); }

  // the table is 192 pixels wide; show as much of its height as the screen has, in whole screen pixels per pixel where we can
  function fit() {
    const w = innerWidth, h = innerHeight; let s = Math.min(w / W, h / 300); if (s >= 2) s = Math.floor(s * 2) / 2;
    const vh = Math.min(H, Math.max(300, Math.floor(h / s))); s = Math.min(s, h / vh); game.setView(vh);
    view.style.width = Math.floor(W * s) + 'px'; view.style.height = Math.floor(vh * s) + 'px';
  }
  fit(); addEventListener('resize', fit);

  // ---------- pressing ----------
  const held = { key: {}, mouse: {}, touch: {}, pad: {} };
  const any = k => held.key[k] || held.mouse[k] || held.touch[k] || held.pad[k] || false;
  function begin() { sound.start(); press('start'); }
  // a press that isn't a flipper: starts a game, picks a letter, or carries on from a pause. Says whether it was used up.
  function other(k) {
    sound.start();
    if (state.mode === 'paused') { press('pause'); return true; }
    if (state.mode === 'name') { press(k === 'left' || k === 'right' ? k : 'start'); return true; }
    if (state.mode !== 'play') { if (k !== 'nudge') begin(); return true; }
    if (k === 'nudge') { press('nudge'); return true; }
    return false;
  }
  const KEYS = { left: ['ArrowLeft', 'KeyZ', 'KeyA', 'ShiftLeft'], right: ['ArrowRight', 'Slash', 'KeyD', 'ShiftRight'], plunge: ['Space', 'ArrowDown', 'Enter'], nudge: ['ArrowUp', 'KeyW', 'KeyX'] };
  const which = code => Object.keys(KEYS).find(k => KEYS[k].includes(code));
  addEventListener('keydown', e => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.target.closest?.('button') && ['Space', 'Enter'].includes(e.code)) return;
    const k = which(e.code), extra = ['KeyP', 'Escape', 'KeyM', 'KeyF'].includes(e.code); if (!k && !extra) return;
    e.preventDefault(); if (e.repeat) return; sound.start();
    if (e.code === 'KeyM') return mute(); if (e.code === 'KeyP' || e.code === 'Escape') return pause(); if (e.code === 'KeyF') return full();
    if (!other(k)) held.key[k] = true;
  });
  addEventListener('keyup', e => { const k = which(e.code); if (k) held.key[k] = false; });

  // the mouse: left button is the left flipper, right button the right one. With a ball waiting, holding either pulls the plunger.
  const side = b => b === 2 ? 'right' : b === 0 ? 'left' : null;
  view.addEventListener('mousedown', e => { e.preventDefault(); view.focus({ preventScroll: true }); const k = side(e.button); if (!k) return; if (other(k)) return; held.mouse[k] = true; if (state.atPlunger) held.mouse.plunge = true; });
  addEventListener('mouseup', e => { const k = side(e.button); if (k) held.mouse[k] = false; if (!held.mouse.left && !held.mouse.right) held.mouse.plunge = false; });
  addEventListener('contextmenu', e => { if (!e.target.closest?.('.side')) e.preventDefault(); });
  // fingers: the left half of the screen is the left flipper, the right half the right one, anywhere on the page
  const fingers = new Map();
  const touched = () => { const v = [...fingers.values()]; held.touch.left = v.includes('left'); held.touch.right = v.includes('right'); held.touch.plunge = v.length > 0 && (state.atPlunger || held.touch.plunge); };
  addEventListener('touchstart', e => { if (e.target.closest?.('button')) return; e.preventDefault(); for (const t of e.changedTouches) { const k = t.clientX < innerWidth / 2 ? 'left' : 'right'; if (other(k)) continue; fingers.set(t.identifier, k); } touched(); }, { passive: false });
  for (const n of ['touchend', 'touchcancel']) addEventListener(n, e => { for (const t of e.changedTouches) fingers.delete(t.identifier); touched(); }, { passive: false });

  const back = () => view.focus({ preventScroll: true });
  const pause = () => { if (state.mode === 'play' || state.mode === 'paused') press('pause'); };
  const mute = on => { const off = sound.mute(typeof on === 'boolean' ? on : undefined); $('mute').textContent = off ? 'Sound off' : 'Sound on'; $('mute').setAttribute('aria-pressed', off); };
  const full = () => { try { document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.().catch(() => {}); } catch {} };
  $('nudge').addEventListener('click', () => { other('nudge'); back(); }); $('pause').addEventListener('click', () => { sound.start(); pause(); back(); });
  $('mute').addEventListener('click', () => { sound.start(); mute(); back(); });
  // inside a frame (Studio's room): tell the page that holds us what happened, and do as it says
  if (host) { $('leave').hidden = false; $('leave').addEventListener('click', () => tell({ event: 'leave' })); tell({ event: 'ready' });
    addEventListener('message', e => { if (e.origin !== location.origin || !e.data || e.data.gbpin !== true) return; const d = e.data.do; if (d === 'mute') mute(true); else if (d === 'unmute') mute(false); else if (d === 'pause' && state.mode === 'play') press('pause'); }); }
  if (new URLSearchParams(location.search).has('quiet')) mute(true); $('full').addEventListener('click', () => { full(); back(); });
  const away = () => { for (const s of Object.values(held)) for (const k in s) s[k] = false; fingers.clear(); if (state.mode === 'play') press('pause'); };
  addEventListener('blur', away);
  document.addEventListener('visibilitychange', () => { if (document.hidden) away(); sound.sleep(document.hidden); });

  // a controller: bumpers, triggers or the D-pad flip; A launches; Y nudges; Menu pauses
  let was = {};
  function pad() {
    if (new URLSearchParams(location.search).has('nopad')) return;
    let p = null; try { p = [...navigator.getGamepads()].find(q => q?.connected); } catch {}
    if (!p) { if (was.any) { held.pad = {}; was = {}; } return; }
    const bt = i => !!p.buttons[i]?.pressed || (p.buttons[i]?.value || 0) > .4;
    const now = { left: bt(4) || bt(6) || bt(14) || bt(2), right: bt(5) || bt(7) || bt(15) || bt(1), plunge: bt(0) || bt(13), nudge: bt(3) || bt(12), menu: bt(9), any: true };
    for (const k of ['left', 'right', 'plunge', 'nudge']) { if (now[k] && !was[k]) held.pad[k] = !other(k) && k !== 'nudge'; else if (!now[k]) held.pad[k] = false; }
    if (now.menu && !was.menu) { sound.start(); if (state.mode === 'play' || state.mode === 'paused') press('pause'); else begin(); }
    was = now;
  }

  const dot = $('dot'), tip = $('tip'), TIPS = ['Three tables, one on top of the other. Only the bottom one loses the ball.', 'The green LIFT pockets at the sides carry the ball back up a table.', 'Knock down the wall of kit to light the mystery banana.', 'Clear the snail parade, or the four kit targets in the Loading Bay, for extra balls.', 'When a camera aims a laser, keep the ball off the red line.', 'Hit things quickly one after another and everything scores up to five times over.'];
  let last = performance.now(), n = 0;
  requestAnimationFrame(function loop(t) {
    const dt = Math.min(.1, Math.max(0, (t - last) / 1000)); last = t;
    pad(); input.left = any('left'); input.right = any('right'); input.plunge = any('plunge');
    game.frame(dt);
    if (++n % 6 === 0) { const p = game.peek(), b = p.balls[0]; dot.style.top = (b ? Math.max(2, Math.min(98, b.y / H * 100)) : 92) + '%'; dot.style.left = (b ? 10 + b.x / W * 80 : 88) + '%'; tip.textContent = TIPS[(t / 9000 | 0) % TIPS.length]; }
    requestAnimationFrame(loop);
  });
  window.PinballView = { held, fit };
}
