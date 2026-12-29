// Folders, dragging, choosing several, and Studio's own right-click menu: one set of parts for every page that has a list.
// A page says what is in its list and what can be done with it (see projects.js), and all of the rest is here.
//
//   page.nodes()  [{ key, kind, id, parent, name, sub, at, made, only }]: parent is another's key, or null for the top.
//                 at is its place by hand, made is when it was made. key and id differ only for a thing that can be in two places.
//   page.at()     the key of what is open now, or null
//   page.go(key)  opens a folder or a project
//   page.move(nodes, to, before), copy(nodes, to, before), rename(node, name), make(kind, parent, name), away(nodes, 'archive' or 'delete')
//                 each does it, says what went wrong if it did, and gives back a function that undoes it, or nothing if it didn't happen
//   page.own(nodes), page.first(node)   its own entries in the menu: [label, does, key]
//   page.single()   whether the list down the side is the only one. It then has the search and the order too, page.mark(node) is what it says
//                 beside a project, and page.settle() is called before each drawing, to open one if none is
//   page.entries(nodes)   the whole menu, for a list that is no folder: nothing in it can be moved, copied or chosen. Then away() takes
//                 things off it, page.gone(name) says so, and page.copies(node) is whether there can be another
//   page.finds(words), page.found(node, words)   if it can look further than in names: called as somebody types, and for each node
import { icon, px } from './art.js';
import { esc } from './page.js';
import { practising } from './practice.js';

export const HOLDS = ['folder', 'project'];
const WORD = { folder: 'folder', project: 'project', part: 'part', recording: 'recording', script: 'script', look: 'look', sound: 'sound' };
const PICTURE = { folder: 'folder', project: 'projects', part: 'edit', recording: 'recording', script: 'script', look: 'lights', sound: 'sound' };
const TOP = 'top', LOOSE = 'loose', AWAY = { archive: 'archive', bin: 'delete' };
const SORTS = [['mine', 'My order'], ['name', 'By name'], ['new', 'Newest first'], ['used', 'Last used']];
// Which order was chosen, and when each project was last opened, are kept on this device. The order put by hand is with the projects
const remember = (key, value) => { try { if (!practising) localStorage.setItem(key, value); } catch { /* it is only for now */ } };
const remembered = (key) => { try { return (!practising && localStorage.getItem(key)) || ''; } catch { return ''; } };
let opened = {};
try { opened = JSON.parse(remembered('opened')) || {}; } catch { /* none yet */ }
/** A project was opened, or something in it was recorded. */
export function touched(id) {
  opened = Object.fromEntries([[id, Date.now()], ...Object.entries(opened).filter(([x]) => x !== id)].slice(0, 300));
  remember('opened', JSON.stringify(opened));
}
export const lastUsed = (p) => Math.max(p.created || 0, opened[p.id] || 0, ...[...p.parts.flatMap((x) => x.recordings), ...(p.loose || [])].map((r) => r.started || 0));
export const many = (n, one) => `${n} ${one}${n === 1 ? '' : 's'}`;
export const picture = (kind, size = 2) => px(PICTURE[kind], size);
const dots = (attrs, name) => `<button class="ic" ${attrs} aria-haspopup="menu" aria-label="Menu for ${esc(name)}">${icon.more}</button>`;

export function organiser({ el, show, say, page: pageNow }) {
  const o = { open: {}, sel: [], last: null, choosing: false, menu: null, ren: null, clip: null, q: '', sort: SORTS.some(([id]) => id === remembered('order')) ? remembered('order') : 'mine', pick: null, past: [], drag: null, busy: false };
  let page = null, nodes = [], byKey = new Map(), kids = new Map(), lines = [], side = [];

  // ---- What is where. Read afresh for each drawing of the page.
  function read() {
    page = pageNow();
    page?.settle?.();
    nodes = page ? page.nodes() : [];
    byKey = new Map(nodes.map((x) => [x.key, x]));
    kids = new Map();
    for (const x of nodes) (kids.get(x.parent) || kids.set(x.parent, []).get(x.parent)).push(x);
    for (const list of kids.values()) list.sort((a, b) => (a.at ?? 0) - (b.at ?? 0));
    o.sel = o.sel.filter((k) => byKey.has(k));
    if (o.ren && !byKey.has(o.ren)) o.ren = null;
    if (o.menu && !o.menu.keys.every((k) => byKey.has(k))) o.menu = null;
    if (o.pick && !o.pick.keys.every((k) => byKey.has(k))) o.pick = null;
  }
  const get = (key) => byKey.get(key);
  const held = (key) => get(key) || o.clip?.things.find((x) => x.key === key); // what was cut or copied can be from another page
  const alikeKinds = (x, y) => y.kind === x.kind || HOLDS.includes(y.kind) && HOLDS.includes(x.kind);
  const alike = (x) => inside(x.parent).filter((y) => alikeKinds(x, y)); // what it is in one order with
  const inside = (key) => kids.get(key) || [];
  const under = (key) => inside(key).flatMap((x) => [x, ...under(x.key)]);
  const path = (key) => { const out = []; for (let x = get(key); x; x = get(x.parent)) out.unshift(x); return out; };
  const shown = () => page.shown?.() ?? page.at(); // a project can be open in its list, which is still where things are
  const where = (key) => (key === LOOSE ? 'Not in a part yet' : key ? get(key)?.name : page.name);
  const tops = (keys) => keys.filter((k) => get(k) && !path(get(k).parent).some((x) => keys.includes(x.key)));
  const sortBy = (id) => { o.sort = id; remember('order', id); };
  const used = (x) => Math.max(x.used || x.made || 0, ...inside(x.key).filter((y) => HOLDS.includes(y.kind)).map(used));
  const BY = { mine: () => 0, name: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }), new: (a, b) => (b.made || 0) - (a.made || 0), used: (a, b) => used(b) - used(a) };
  /** What is in a folder: folders and projects together, then the rest, in the order that was chosen. */
  const sorted = (key) => [...inside(key)].sort((a, b) => !HOLDS.includes(a.kind) - !HOLDS.includes(b.kind) || BY[o.sort](a, b));
  const single = () => !!page.single?.();
  const named = (keys) => (keys.length === 1 ? get(keys[0])?.name : `${keys.length} things`);

  function accepts(to, keys) {
    const kind = to === null ? TOP : to === LOOSE || to in AWAY ? to : get(to)?.kind;
    if (!kind || !keys.length) return false;
    const up = path(to).map((x) => x.key);
    return keys.every((k) => {
      const x = held(k);
      if (!x || k === to || up.includes(k)) return false;
      if (kind in AWAY) return true;
      if (HOLDS.includes(x.kind)) return kind === 'folder' || kind === TOP;
      if (x.kind === 'part') return kind === 'project';
      if (x.kind === 'recording') return ['part', 'project', LOOSE].includes(kind);
      return ['folder', 'project', TOP].includes(kind);
    });
  }

  // ---- Doing things, one at a time, each with a way back
  async function doing(what) {
    if (o.busy) return undefined;
    o.busy = true;
    try { return await what(); } finally { o.busy = false; }
  }
  function done(text, back) {
    const step = { back };
    o.past = [...o.past, step].slice(-30);
    say(text, () => undo(step));
  }
  async function undo(step = o.past.at(-1)) {
    if (!step) { say('Nothing to undo'); return; }
    o.past = o.past.filter((x) => x !== step);
    if (await doing(step.back) !== false) say('Undone');
  }
  const clear = () => Object.assign(o, { sel: [], choosing: false, menu: null, pick: null });

  /** Moves things into a folder, a project or a part, before one that is there or to the end. */
  function move(keys, to, before = null) {
    keys = tops(keys);
    if (!accepts(to, keys)) { say(`That can’t go in ${where(to)}`); return undefined; }
    const name = named(keys), same = keys.every((k) => get(k).parent === to);
    if (same && before === null) { say(`${name} ${keys.length > 1 ? 'are' : 'is'} already in ${where(to)}`); return undefined; }
    // Each goes back to where it was, the last one first, so that the one after it is there again
    const was = keys.map((k) => { const x = get(k), all = alike(x); return { x, to: x.parent, before: all[all.indexOf(x) + 1]?.key || '' }; });
    const sort = o.sort, by = before !== null && sort !== 'mine' && keys.some((k) => HOLDS.includes(get(k).kind) || get(k).kind === page.item); // put somewhere by hand, so that is the order to show
    const text = `${name} moved${same ? '' : ` to ${where(to)}`}${by ? '. Back to My order' : ''}`;
    return doing(async () => {
      if (!await page.move(keys.map(get), to, before || '')) return;
      clear();
      if (o.clip?.cut) o.clip = null;
      if (to) o.open[to] = true;
      if (by) sortBy('mine');
      done(text, async () => {
        if (by) sortBy(sort);
        for (const w of was.reverse()) if (!await page.move([{ ...w.x, parent: to }], w.to, w.before)) return false;
        return true;
      });
    });
  }

  const footage = (x) => x.kind === 'recording' || under(x.key).some((y) => y.kind === 'recording');
  function copy(things, to, text, before = '') {
    const kept = things.some(footage);
    return doing(async () => {
      const back = await page.copy(things, to, before);
      if (!back) return;
      clear();
      if (to) o.open[to] = true;
      done(`${text}${kept ? '. Its footage is still kept once' : ''}`, back);
    });
  }
  const copies = (x) => x.kind !== 'recording'; // it is one recording, however many parts it is in: twice in one part means nothing
  function duplicate(keys) {
    keys = tops(keys).filter((k) => copies(get(k)));
    if (!keys.length) { say('A recording is kept once. Copy it, and paste it into another part'); return undefined; }
    const last = get(keys.at(-1)), all = alike(last); // beside what it is made from
    return copy(keys.map(get), last.parent, `${named(keys)} duplicated`, all[all.indexOf(last) + 1]?.key || '');
  }
  function paste(to) {
    if (!o.clip) { say('Nothing to paste yet'); return undefined; }
    const { keys, cut } = o.clip, there = keys.filter(get);
    if (!there.length && o.clip.page !== page) return bring(to);
    if (!there.length) { say('What you copied isn’t there any more'); return undefined; }
    if (cut) return move(there, to);
    if (!accepts(to, there)) { say(`That can’t go in ${where(to)}`); return undefined; }
    return copy(there.map(get), to, `${named(there)} copied to ${where(to)}`);
  }
  /** Pastes what is from another page, such as a script into a project on the Projects page. That page does it. */
  function bring(to) {
    const { keys, things, cut, page: theirs } = o.clip, name = things.length === 1 ? things[0].name : `${things.length} things`;
    if (!accepts(to, keys)) { say(`That can’t go in ${where(to)}`); return undefined; }
    return doing(async () => {
      const back = await (cut ? theirs.move(things, to, '') : theirs.copy(things, to, ''));
      if (!back) return;
      if (cut) o.clip = null;
      done(`${name} ${cut ? 'moved' : 'copied'} to ${where(to)}`, cut ? async () => {
        for (const x of things) if (!await theirs.move([x], x.parent, '')) return false;
        return true;
      } : back);
    });
  }
  const canPaste = (to) => o.clip && accepts(to, o.clip.keys.filter(o.clip.page === page ? get : held));
  function clip(keys, cut) {
    keys = tops(keys);
    o.clip = { keys, cut, page, things: keys.map(get) };
    o.menu = null;
    say(`${named(keys)} ${cut ? 'cut' : 'copied'}. Go anywhere and paste`);
  }
  function away(keys, how) {
    keys = tops(keys);
    const name = named(keys), list = keys.map(get), at = page.at();
    const goes = path(at).find((x) => keys.includes(x.key)); // where we are is going
    return doing(async () => {
      const back = await page.away(list, how);
      if (!back) return;
      clear();
      if (goes) page.go(goes.parent);
      done(page.gone?.(name) || `${name} ${keys.length > 1 ? 'are' : 'is'} in the ${how === 'delete' ? 'recycle bin' : 'Archive'}`, back);
    });
  }

  function rename(key) { Object.assign(o, { ren: key, menu: null, sel: [] }); show(); const i = document.getElementById('rename'); i?.focus(); i?.select(); }
  function renamed(keep) {
    const x = get(o.ren), name = document.getElementById('rename')?.value.trim();
    if (!x) return undefined;
    o.ren = null;
    show();
    [...el.querySelectorAll('[data-row] .go1,[data-tree] .tn')].find((b) => keyOf(b) === x.key)?.focus({ preventScroll: true });
    if (!keep || !name || name === x.name) return undefined;
    return doing(async () => { if (await page.rename(x, name)) done(`Renamed to ${name}`, () => page.rename(x, x.name)); });
  }
  /** Makes one with a plain name, and puts the keyboard in it. */
  function make(kind, parent = page.at()) {
    if (parent === LOOSE || !get(parent)) parent = null;
    if (kind === 'folder') while (get(parent) && get(parent).kind !== 'folder') parent = get(parent).parent;
    return doing(async () => {
      o.menu = null;
      const key = await page.make(kind, parent, `New ${WORD[kind]}`);
      if (!key) return;
      o.q = '';
      if (single() && kind !== 'part') { if (kind === 'project') page.go(key); } else if (page.at() !== parent) page.go(parent);
      if (parent) o.open[parent] = true;
      rename(key);
      document.getElementById('rename')?.scrollIntoView({ block: 'nearest' });
    });
  }
  const unfold = (key) => { o.open[key] = !o.open[key]; show(); };
  function go(key) { clear(); Object.assign(o, { q: '', ren: null }); for (const x of path(key).slice(0, -1)) o.open[x.key] = true; page.go(key); }

  // ---- The menu: opening it, its own things, then what everything has, then what puts it away
  function entries(keys, here) {
    if (!keys.length) {
      const [name, kind] = page.adds(here) || [], folders = page.folders(here);
      return [[kind && [name, () => page.add?.(kind, here) || make(kind, here)], folders && ['New folder', () => make('folder', here), 'Ctrl Shift N'], canPaste(here) && ['Paste', () => paste(here), 'Ctrl V']],
        [atSide(here) && ['Select several', () => { o.choosing = true; show(); say('Press each one you want'); }], listed(here).length && ['Select everything', () => all(here), 'Ctrl A']]];
    }
    if (page.entries) return page.entries(keys.map(get));
    const list = keys.map(get), x = list[0], one = keys.length === 1, first = one && page.first(x);
    const into = one && x.kind !== 'recording' && canPaste(x.key);
    return [[first && [...first, 'Enter', 'first']], page.own(list),
      [one && page.renames(x) && ['Rename', () => rename(x.key), 'F2'], list.some(copies) && ['Duplicate', () => duplicate(keys), 'Ctrl D'], ['Cut', () => clip(keys, true), 'Ctrl X'], ['Copy', () => clip(keys), 'Ctrl C'],
        into && ['Paste into it', () => paste(x.key), 'Ctrl V'], ['Move to…', () => pick(keys), 'Ctrl M']],
      [['Archive', () => away(keys, 'archive')], ['Delete', () => away(keys, 'delete'), 'Delete', 'bad']]];
  }
  const groups = (keys, here) => entries(keys, here).map((g) => g.filter(Boolean)).filter((g) => g.length);
  function openMenu(x, y, keys, here = null) {
    from = document.activeElement?.closest('[id]')?.id || '';
    o.menu = { keys, here, x: Math.max(8, Math.min(x, innerWidth - 294)), y };
    if (keys.length < 2) o.sel = o.choosing ? o.sel : [];
    show();
    const menu = el.querySelector('.menu'); // how tall it is differs by screen, so it is moved up once it is there
    if (menu) { o.menu.y = Math.max(8, Math.min(y, innerHeight - menu.offsetHeight - 8)); menu.style.top = `${o.menu.y}px`; }
    el.querySelector('.menu button')?.focus({ preventScroll: true });
  }
  let from = '';
  function shut() { const had = o.menu || o.pick; Object.assign(o, { menu: null, pick: null }); show(); if (had && from) document.getElementById(from)?.focus({ preventScroll: true }); }
  function pick(keys) { Object.assign(o, { pick: { keys: tops(keys), to: undefined }, menu: null }); show(); el.querySelector('.pickr button:not(:disabled)')?.focus(); }

  // ---- Choosing several
  const atSide = (here) => single() && !HOLDS.includes(get(here)?.kind); // the menu or the keyboard is on the list down the side
  const listed = (here) => (atSide(here) ? side : lines);
  const chosen = (key) => (o.sel.includes(key) ? o.sel : [key]);
  function all(here) { Object.assign(o, { sel: [...listed(here)], choosing: true, menu: null }); show(); }
  function tick(key, along) {
    const on = side.includes(key) ? side : lines, a = on.indexOf(o.last), b = on.indexOf(key);
    if (along && a >= 0 && b >= 0) o.sel = [...new Set([...o.sel, ...on.slice(Math.min(a, b), Math.max(a, b) + 1)])];
    else { o.sel = o.sel.includes(key) ? o.sel.filter((k) => k !== key) : [...o.sel, key]; o.last = key; }
    if (!o.sel.length) o.choosing = false;
    show();
  }

  // ---- Dragging: with a mouse from anywhere on a row, with a finger from its grip
  let last = null, start = null, finger = null, swallow = false, hold = 0, spring = 0, ghost = null;
  const keyOf = (t) => { const r = t?.closest?.('[data-row],[data-tree]'); return r ? r.dataset.row ?? r.dataset.tree : undefined; };

  function target(x, y, keys) {
    const t = document.elementFromPoint(x, y)?.closest('[data-drop],[data-tree],[data-row]');
    if (!t || !el.contains(t)) return null;
    if (t.dataset.drop !== undefined) {
      const to = t.dataset.drop === TOP ? null : t.dataset.drop;
      return accepts(to, keys) ? { t, mode: 'into', to } : null;
    }
    const on = keyOf(t);
    let row = get(on);
    if (row?.kind === 'recording') row = get(row.parent); // its part, or its project
    if (!row) return null;
    const r = t.getBoundingClientRect(), f = (y - r.top) / r.height, into = accepts(row.key, keys);
    if (into && (f > 0.25 && (f < 0.75 || t.dataset.tree && o.open[row.key]) || row.key !== on)) return { t, mode: 'into', to: row.key };
    const line = !keys.includes(row.key) && keys.every((k) => alikeKinds(get(k), row)) && !o.q && accepts(row.parent, keys);
    if (!line) return into ? { t, mode: 'into', to: row.key } : null;
    const same = (HOLDS.includes(row.kind) || row.kind === page.item ? sorted(row.parent) : inside(row.parent)).filter((x) => alikeKinds(x, row) && !keys.includes(x.key)), after = f >= 0.5;
    return { t, mode: after ? 'after' : 'before', to: row.parent, before: after ? same[same.indexOf(row) + 1]?.key || '' : row.key };
  }
  // The page isn't drawn again for each step of the way: only these marks change
  function mark() {
    for (const x of el.querySelectorAll('.into,.before,.after')) x.classList.remove('into', 'before', 'after');
    const d = o.drag;
    if (!d) return;
    d.at = target(d.x, d.y, d.keys);
    d.at?.t.classList.add(d.at.mode);
    for (const r of el.querySelectorAll('[data-row],[data-tree]')) r.classList.toggle('dim', d.keys.includes(keyOf(r)));
    ghost.style.transform = `translate(${Math.min(d.x + 14, innerWidth - 270)}px,${Math.min(d.y + 10, innerHeight - 80)}px)`;
    const to = d.at && (d.at.to in AWAY ? { archive: 'the Archive', bin: 'the recycle bin' }[d.at.to] : where(d.at.to));
    ghost.querySelector('small').textContent = !d.at ? 'Drop it on a place that lights up' : d.at.mode === 'into' ? `Into ${to}` : 'Here in the order';
  }
  function dragging(e) {
    if (!o.drag) {
      const keys = tops(chosen(start.key));
      if (!keys.length) { start = null; return; }
      o.drag = { keys };
      ghost = document.createElement('div');
      ghost.className = 'ghost';
      ghost.dataset.ggTheme = el.dataset.ggTheme;
      ghost.innerHTML = `${picture(get(keys[0]).kind)}<span>${esc(named(keys))}<small></small></span>`;
      document.body.append(ghost);
      el.classList.add('dragging');
    }
    Object.assign(o.drag, { x: e.clientX, y: e.clientY });
    const was = o.drag.at?.to;
    mark();
    const now = o.drag.at;
    if (now?.to !== was) {
      clearTimeout(spring);
      if (now?.mode === 'into' && now.to && !o.open[now.to]) spring = setTimeout(() => { o.open[now.to] = true; show(); }, 700); // held over a folder, it opens
    }
    if (e.clientY < 60 || e.clientY > innerHeight - 60) scrollBy(0, e.clientY < 60 ? -14 : 14);
  }
  function drop(let_go) {
    clearTimeout(hold); clearTimeout(spring);
    start = finger = null;
    const d = o.drag;
    if (!d) return;
    o.drag = null;
    ghost.remove();
    el.classList.remove('dragging');
    mark();
    for (const r of el.querySelectorAll('.fr.dim,.t.dim')) r.classList.remove('dim');
    swallow = true;
    setTimeout(() => { swallow = false; });
    if (!let_go || !d.at) return;
    if (d.at.to in AWAY) away(d.keys, AWAY[d.at.to]); else move(d.keys, d.at.to, d.at.mode === 'into' ? null : d.at.before);
  }

  el.addEventListener('pointerdown', (e) => {
    swallow = false;
    const key = page && !o.menu && !o.pick ? keyOf(e.target) : undefined;
    if (e.button || !get(key) || e.target.closest('input,select,textarea')) return;
    const grip = e.target.closest('.grip');
    if (e.pointerType === 'touch' && !grip) { // a finger held still opens the menu, and one that moves scrolls
      finger = { x: e.clientX, y: e.clientY };
      clearTimeout(hold);
      hold = setTimeout(() => { swallow = true; finger = null; openMenu(e.clientX, e.clientY, chosen(key)); }, 500);
      return;
    }
    if (page.entries) return;
    if (grip) e.target.releasePointerCapture?.(e.pointerId);
    start = { key, x: e.clientX, y: e.clientY };
  });
  addEventListener('pointermove', (e) => {
    if (finger && Math.hypot(e.clientX - finger.x, e.clientY - finger.y) > 8) { clearTimeout(hold); finger = null; }
    if (!start || !page) return;
    if (e.pointerType === 'mouse' && !e.buttons) { drop(false); return; } // let go outside the window
    if (o.drag || Math.hypot(e.clientX - start.x, e.clientY - start.y) >= 6) dragging(e);
  });
  addEventListener('pointerup', () => drop(true));
  addEventListener('pointercancel', () => drop(false));
  el.addEventListener('dragstart', (e) => { if (keyOf(e.target) !== undefined) e.preventDefault(); });

  // Before anything else hears of a press: the end of a drag isn't one, and with Shift or Ctrl it chooses
  el.addEventListener('click', (e) => {
    if (!page) return;
    const stop = () => { e.stopImmediatePropagation(); e.preventDefault(); };
    if (swallow) { swallow = false; stop(); return; }
    const row = e.target.closest('[data-row]');
    // A second click in the same place names what the first one was on, though that may have opened it by now
    const again = last && e.detail > 1 && e.timeStamp - last.t < 500 && Math.hypot(e.clientX - last.x, e.clientY - last.y) < 8 ? get(last.key) : null, on = keyOf(e.target.closest('.go1,.tn'));
    last = !again && get(on) && e.pointerType !== 'touch' && !e.shiftKey && !e.ctrlKey && !e.metaKey && !o.choosing ? { key: on, t: e.timeStamp, x: e.clientX, y: e.clientY } : null;
    if (again && page.renames(again)) { stop(); if (single() && HOLDS.includes(again.kind)) { if (again.kind === 'folder') o.open[again.key] = !o.open[again.key]; } else { page.shut?.(again); if (!single() && page.at() !== again.parent) go(again.parent); } rename(again.key); return; }
    const sided = single() && e.target.closest('.tn')?.closest('[data-tree]');
    if (sided && (e.shiftKey || e.ctrlKey || e.metaKey || o.choosing)) { stop(); tick(sided.dataset.tree, e.shiftKey); return; }
    if (row && get(row.dataset.row) && e.target.closest('.go1') && (e.shiftKey || e.ctrlKey || e.metaKey || o.choosing)) { stop(); tick(row.dataset.row, e.shiftKey); return; }
    const b = e.target.closest('[data-org]');
    if (!b) return;
    stop();
    presses[b.dataset.org]?.(b.dataset, e, b);
  }, true);
  el.addEventListener('contextmenu', (e) => {
    if (!page || e.shiftKey || e.target.closest('input,select,textarea,a[href]')) return; // the browser's own
    if (o.menu) { e.preventDefault(); if (!swallow) shut(); return; }
    const key = keyOf(e.target), blank = key === undefined && e.target.closest('.rows,[data-here]');
    if (!get(key) && !blank) return;
    e.preventDefault();
    clearTimeout(hold); finger = null; start = null;
    if (e.pointerType === 'touch') swallow = true;
    const r = e.target.getBoundingClientRect(), byKey_ = !e.clientX && !e.clientY; // the Menu key
    openMenu(byKey_ ? r.left + 60 : e.clientX, byKey_ ? r.top + 40 : e.clientY, blank ? [] : chosen(key), blank ? (single() && !e.target.closest('.tree') ? shown() : page.at()) : null);
  });
  el.addEventListener('focusout', (e) => { if (e.target.id === 'rename' && o.ren) setTimeout(() => { if (o.ren && document.activeElement?.id !== 'rename' && document.hasFocus()) renamed(true); }); });
  el.addEventListener('input', (e) => { if (e.target.id === 'orgfind') { o.q = e.target.value; o.sel = []; page.finds?.(o.q); show(); } });
  el.addEventListener('change', (e) => { if (e.target.id === 'orgsort') { sortBy(e.target.value); show(); } });

  addEventListener('keydown', (e) => {
    if (!page) return;
    const k = e.key.toLowerCase(), c = e.ctrlKey || e.metaKey, run = (f) => { e.preventDefault(); f(); };
    if (e.target.id === 'rename') { if (k === 'enter' || k === 'escape') run(() => renamed(k === 'enter')); return; }
    if (k === 'escape') { if (o.drag) drop(false); else if (o.menu || o.pick) run(shut); else if (o.sel.length || o.choosing) { clear(); show(); } return; }
    if (o.menu || o.pick) {
      const list = [...el.querySelectorAll(o.menu ? '.menu button' : '.pickr button:not(:disabled)')], i = list.indexOf(document.activeElement);
      const by = k === 'arrowdown' || k === 'tab' && !e.shiftKey ? 1 : k === 'arrowup' || k === 'tab' ? -1 : 0;
      if (by) run(() => list.at((i + by + list.length) % list.length)?.focus());
      return;
    }
    if (e.target.closest?.('input,select,textarea,dialog,[role=dialog]') || !(e.target === document.body || el.contains(e.target))) return;
    const on = keyOf(e.target), keys = o.sel.length ? o.sel : get(on) ? [on] : [];
    if (c && k === 'c' && String(getSelection())) return; // some words on the page
    if (page.entries && (!keys.length || !['f2', 'delete', 'd'].includes(k) || k !== 'f2' && !page[k === 'd' ? 'copies' : 'drops'](get(keys[0]))) && !(c && k === 'z')) return;
    if (e.altKey && !c && ['arrowup', 'arrowdown'].includes(k) && HOLDS.includes(get(on)?.kind) && !page.entries) { run(() => step(on, k === 'arrowup' ? -1 : 1)); return; }
    if (k === 'f2' && keys.length === 1 && page.renames(get(keys[0]))) run(() => rename(keys[0]));
    else if (k === 'delete' && keys.length) run(() => away(keys, 'delete'));
    else if (!c) return;
    else if (k === 'z') run(() => undo());
    else if (k === 'a') { const here = single() && !e.target.closest?.('.tree') ? shown() : null; if (listed(here).length) run(() => all(here)); }
    else if (k === 'v') run(() => paste([single() && get(on)?.kind === 'folder' ? on : shown(), shown()].find(canPaste) ?? page.at()));
    else if (e.shiftKey && k === 'n') run(() => make('folder'));
    else if (!keys.length) return;
    else if (k === 'c') run(() => clip(keys));
    else if (k === 'x') run(() => clip(keys, true));
    else if (k === 'd') run(() => duplicate(keys));
    else if (k === 'm') run(() => pick(keys));
  });

  /** Alt and an arrow: one place up or down, with the keyboard still on it. */
  async function step(key, by) {
    const x = get(key), all = sorted(x.parent).filter((y) => alikeKinds(x, y)), i = all.indexOf(x), tree = !!document.activeElement?.closest('.tree');
    if (!all[i + by]) return;
    await move([key], x.parent, (by < 0 ? all[i - 1] : all[i + 2])?.key || '');
    document.getElementById(`${tree ? 'at' : 'go'}-${key}`)?.focus();
  }

  const presses = {
    go: (d) => go(d.key || null),
    turn: (d) => unfold(d.key),
    fresh: (d, e, b) => { const r = b.getBoundingClientRect(); openMenu(r.left, r.bottom + 4, []); },
    tick: (d, e) => { o.choosing = true; tick(d.key, e.shiftKey); },
    dots: (d, e, b) => { const r = b.getBoundingClientRect(); openMenu(r.right - 284, r.bottom + 4, d.key ? chosen(d.key) : [], page.at()); },
    item: (d) => { const { keys, here } = o.menu, f = groups(keys, here)[d.g][d.i][1]; o.menu = null; show(); f(); },
    shut,
    choose: () => { o.choosing = !o.choosing; o.sel = []; show(); },
    clear: () => { clear(); show(); },
    folder: () => make('folder'),
    add: (d) => page.add?.(d.kind, page.at()) || make(d.kind),
    pick: () => pick(o.sel),
    copy: () => { clip(o.sel); clear(); show(); },
    away: (d) => away(o.sel, d.how),
    several: (d, e, b) => { const r = b.getBoundingClientRect(); openMenu(r.right - 284, r.top - 300, o.sel); },
    to: (d) => { o.pick.to = d.key || null; show(); },
    put: () => { const { keys, to, of } = o.pick; o.pick = null; show(); if (of) of.put(of.list.find((x) => x.id === to)); else move(keys, to); },
  };

  // ---- Drawing
  const amount = (x) => (x.kind === 'part' ? inside(x.key).length : x.kind === 'project' && page.item === 'project' ? 0 : under(x.key).filter((y) => y.kind === page.item).length);
  // Where to move something to, in the box that asks
  function branch(parent, deep, p) {
    const its_ = get(parent)?.kind === 'project' ? inside(parent) : sorted(parent); // parts stay in their own order
    return its_.filter((x) => HOLDS.includes(x.kind) || x.kind === 'part').map((x) => {
      const its = branch(x.key, deep + 1, p), ok = accepts(x.key, p.keys), open = !!o.open[x.key], key = esc(x.key), on = p.to === x.key, n = amount(x);
      if (!ok && !its) return '';
      return `<div class="t${on ? ' on' : ''}" id="to-${key}" style="padding-left:${deep * 16}px">${turner(x, open, its)}<button class="tn" data-org="to" data-key="${key}"${ok ? '' : ' disabled'}${on ? ' aria-current="true"' : ''}>${picture(x.kind, 1)}<span>${esc(x.name)}</span></button>${n ? `<span class="m">${n}</span>` : ''}</div>${open ? its : ''}`;
    }).join('');
  }
  const turner = (x, open, its) => `<button class="tw${open ? ' o' : ''}${its ? '' : ' none'}" data-org="turn" data-key="${esc(x.key)}" aria-expanded="${open}" aria-label="${open ? 'Shut' : 'Open'} ${esc(x.name)}">${icon.open}</button>`;

  /** The folders and projects down the side. hits: only these, while something is looked for */
  function limb(parent, deep, hits) {
    const one = single(), now = get(shown()), on_ = now?.kind === 'part' ? now.parent : now?.key;
    return sorted(parent).filter((x) => HOLDS.includes(x.kind) && (!hits || hits.has(x.key))).map((x) => {
      const key = esc(x.key), name = esc(x.name), folder = x.kind === 'folder', open = !!hits || !!o.open[x.key], on = on_ === x.key, sel = o.sel.includes(x.key);
      side.push(x.key);
      const n = amount(x), says = one && page.mark(x) || (n ? `<span class="m">${n}</span>` : ''), full = inside(x.key).some((y) => HOLDS.includes(y.kind));
      const cls = ['t', on && 'on', sel && 'sel', o.clip?.cut && o.clip.keys.includes(x.key) && 'dim'].filter(Boolean).join(' ');
      const button = one && o.ren === x.key ? `<input class="field" id="rename" aria-label="New name" value="${name}" maxlength="80" autocomplete="off">`
        : `<button class="tn" id="at-${key}" data-org="${one && folder ? 'turn' : 'go'}" data-key="${key}"${one && folder ? ` aria-expanded="${open}"` : ''}${on ? ' aria-current="true"' : ''}${sel ? ' aria-pressed="true"' : ''}>${picture(x.kind, 1)}<span>${name}</span></button>`;
      return `<div class="${cls}" id="tree-${key}" data-tree="${key}" style="padding-left:${deep * 16}px">${turner(x, open, folder && full)}${button}${says}${one ? dots(`data-org="dots" data-key="${key}"`, x.name) : ''}<span class="grip" aria-hidden="true">${icon.grip}</span></div>${folder && open ? limb(x.key, deep + 1, hits) : ''}`;
    }).join('');
  }
  const fixed = (name, drawing, attrs, on, drop_, n = '') => `<div class="t${on ? ' on' : ''}" data-drop="${drop_}"><span class="tw none"></span><button class="tn" ${attrs}${on ? ' aria-current="true"' : ''}>${drawing}<span>${name}</span></button>${n ? `<span class="m">${n}</span>` : ''}</div>`;

  function menuHTML() {
    const { keys, here, x, y } = o.menu, name = !keys.length ? where(here) : keys.length === 1 ? get(keys[0]).name : `${keys.length} selected`;
    return `<button class="veil menuv" data-org="shut" aria-label="Shut the menu" tabindex="-1"></button><div class="menu" id="menu" role="menu" aria-label="${esc(name)}" style="left:${x}px;top:${y}px"><p>${esc(name)}</p>${groups(keys, here).map((g, i) => `${i ? '<hr>' : ''}${g.map(([label, , key = '', cls = ''], j) => `<button role="menuitem" class="${cls}" data-org="item" data-g="${i}" data-i="${j}"><span>${esc(label)}</span>${key ? `<kbd>${key}</kbd>` : ''}</button>`).join('')}`).join('')}</div>`;
  }
  function pickHTML() {
    if (o.pick.of) return chooseHTML(o.pick);
    const p = o.pick, title = `Move ${named(p.keys)} to…`, top = [null, LOOSE].filter((t) => accepts(t, p.keys)), at = p.to === undefined ? '' : where(p.to);
    return `<button class="veil dark" data-org="shut" aria-label="Cancel" tabindex="-1"></button><section class="pickr" id="pickr" role="dialog" aria-modal="true" aria-label="${esc(title)}"><h2>${esc(title)}</h2><div class="in2">${top.map((t) => `<div class="t${p.to === t ? ' on' : ''}"><button class="tn" style="padding-left:10px" data-org="to" data-key="${t || ''}"><span>${t ? 'Not in a part yet' : `${esc(page.name)}, in no folder`}</span></button></div>`).join('')}${branch(null, 0, p)}</div><div class="opts"><button class="b" data-org="shut">Cancel</button><button class="b p" data-org="put"${p.to === undefined ? ' disabled' : ''}>${at ? `Move to ${esc(at)}` : 'Move here'}</button></div></section>`;
  }

  /** The same box for a page's own list, such as the parts that a look can be for. of: { title, button, list: [{ id, name, sub }], put(one) } */
  function chooseHTML({ of, to }) {
    const at = of.list.find((x) => x.id === to);
    return `<button class="veil dark" data-org="shut" aria-label="Cancel" tabindex="-1"></button><section class="pickr" id="pickr" role="dialog" aria-modal="true" aria-label="${esc(of.title)}"><h2>${esc(of.title)}</h2><div class="in2">${of.list.map((x) => `<div class="t${x === at ? ' on' : ''}"><button class="tn" style="padding-left:10px" data-org="to" data-key="${esc(x.id)}"${x === at ? ' aria-current="true"' : ''}><span>${esc(x.name)}</span><span class="m">${esc(x.sub)}</span></button></div>`).join('')}</div><div class="opts"><button class="b" data-org="shut">Cancel</button><button class="b p" data-org="put"${at ? '' : ' disabled'}>${at ? `${esc(of.button)} ${esc(at.name)}` : esc(of.button)}</button></div></section>`;
  }
  function choose(of) { Object.assign(o, { pick: { keys: [], to: undefined, of }, menu: null }); show(); el.querySelector('.pickr .in2 button')?.focus(); }

  const sortBox = () => `<select class="field" id="orgsort" aria-label="Order">${SORTS.map(([id, name]) => `<option value="${id}"${o.sort === id ? ' selected' : ''}>${name}</option>`).join('')}</select>`;
  const findBox = (find, short = find) => `<input class="field" type="search" id="orgfind" aria-label="${find}" placeholder="${short}" value="${esc(o.q)}" autocomplete="off">`;
  function found() {
    const words = o.q.toLowerCase().split(/\s+/).filter(Boolean);
    return words.length ? nodes.filter((x) => { const t = [x.name, ...path(x.parent).map((y) => y.name)].join(' ').toLowerCase(); return words.every((w) => t.includes(w)) || page.found?.(x, o.q); }) : null;
  }

  return {
    o, get, inside, path, go, unfold, sorted, found, make, rename, duplicate, move, away, undo, many, choose, pick,
    /** Call before a page is drawn. */
    read,
    leave() { if (o.drag) drop(false); Object.assign(o, { sel: [], choosing: false, menu: null, pick: null, ren: null, q: '' }); },
    /** The name of something that isn't in a row of ours, or the box while it is being given another. */
    naming: (key, name, tag) => (o.ren === key ? `<input class="field" id="rename" aria-label="New name" value="${esc(name)}" maxlength="80" autocomplete="off">` : `<${tag}>${esc(name)}</${tag.split(' ')[0]}>`),
    dots: (key, name) => dots(`data-org="dots" data-key="${esc(key)}"`, name),
    openMenuFor: (key) => { const b = document.querySelector(`[data-org=dots][data-key="${CSS.escape(key)}"]`); if (b) presses.dots({ key }, null, b); },

    /** The folders and projects, down the side. */
    tree() {
      if (!page || page.entries) return '';
      const one = single(), look = one && found(), hits = look && new Set(look.flatMap((x) => path(x.key).map((y) => y.key)));
      const head = one ? `<h2><span>${esc(page.name)}</span>${sortBox()}<button class="ic" id="fresh" data-org="fresh" aria-haspopup="menu" aria-label="New project or folder">${icon.plus}</button></h2>${findBox(page.find, 'Find a project or part')}`
        : `<h2><span>Folders</span><button class="ic" data-org="folder" aria-label="New folder">${icon.plus}</button></h2>${page.up ? fixed(page.up[1], picture('project', 1), page.up[2], false, '') : fixed(page.all, picture(page.item, 1), 'data-org="go"', shown() === null, TOP)}`;
      const its = limb(null, 0, hits);
      return `<aside class="tree${one ? ' lone' : ''}${one && o.choosing ? ' some' : ''}" id="tree" data-here="1" aria-label="${one ? esc(page.name) : 'Folders'}">${head}${its || (hits ? '<p class="m">No projects with that.</p>' : '')}<hr>${page.side(fixed)}</aside>`;
    },

    /** The way back up, and each step of it takes things that are dropped on it. */
    crumbs() {
      const up = path(page.at()).slice(0, -1);
      const top = page.at() === null, root = page.up ? `<button ${page.up[2]}>${page.up[0]}</button>` : '';
      return top && !root ? '' : `<nav class="crumbs" aria-label="Where this is">${root}${top ? '' : `${root && `<span>${icon.open}</span>`}<button data-org="go" data-drop="${TOP}">${esc(page.name)}</button>`}${up.map((x) => `<span>${icon.open}</span><button data-org="go" data-key="${esc(x.key)}" data-drop="${esc(x.key)}">${esc(x.name)}</button>`).join('')}</nav>`;
    },
    head(kind, name, under_, buttons = '', key = page.at()) {
      const ren = !single() && o.ren && o.ren === key;
      return `<div class="fh">${picture(kind, 3)}<div class="w">${ren ? `<input class="field" id="rename" aria-label="New name" value="${esc(name)}" maxlength="80" autocomplete="off">` : `<h1 class="j">${esc(name)}</h1>`}${under_ ? `<p class="m">${under_}</p>` : ''}</div>${buttons}${dots(`id="dots" data-org="dots"${key ? ` data-key="${esc(key)}"` : ''}`, name)}</div>`;
    },
    tools(find, { sorts = true, adds = null } = {}) {
      return `<div class="tb">${findBox(find)}${sorts ? sortBox() : ''}<button class="b onlysmall" data-org="choose" aria-pressed="${o.choosing}">${o.choosing ? 'Done' : 'Select'}</button>${page.folders(page.at()) ? '<button class="b" data-org="folder">New folder</button>' : ''}${adds ? `<button class="b p" data-org="add" data-kind="${adds[1]}">${adds[0]}</button>` : ''}</div>`;
    },

    /** One line of a list. more: { act: a button of its own, extra: what is beside it, num, cls, press: the attributes of its own press } */
    row(x, more = {}) {
      const key = esc(x.key), sel = o.sel.includes(x.key), name = esc(x.name);
      const cls = ['fr', more.cls, sel && 'sel', (o.clip?.cut && o.clip.keys.includes(x.key) || o.drag?.keys.includes(x.key)) && 'dim'].filter(Boolean).join(' ');
      lines.push(x.key);
      const open = o.ren === x.key ? `<input class="field" id="rename" aria-label="New name" value="${name}" maxlength="80" autocomplete="off">`
        : `<button class="go1 ${more.press ? more.press.cls || '' : ''}" id="go-${key}" ${more.press ? more.press.attrs : `data-org="go" data-key="${key}"`}>${more.num ? `<span class="n m">${more.num}</span>` : ''}${more.drawing ?? (more.num ? '' : picture(x.kind))}<span class="ws"><strong>${name}</strong>${more.lead ? '' : `<span class="m">${esc(more.sub ?? (o.q ? `${WORD[x.kind][0].toUpperCase()}${WORD[x.kind].slice(1)} in ${path(x.parent).map((y) => y.name).join(' › ') || (x.parent === LOOSE ? where(LOOSE) : page.name)}` : x.sub))}</span>`}</span></button>`;
      return `<section class="${cls}" id="row-${key}" data-row="${key}"><button class="tick" data-org="tick" data-key="${key}" aria-pressed="${sel}" aria-label="Select ${name}"><i>${icon.small}</i></button>${more.lead || ''}${open}${more.extra || ''}${more.act || ''}${dots(`data-org="dots" data-key="${key}"`, x.name)}<span class="grip" aria-hidden="true">${icon.grip}</span></section>`;
    },
    list: (inner, empty) => `<div class="rows${o.choosing ? ' some' : ''}" data-here="1">${inner || `<div class="none"><p>${empty}</p></div>`}</div>`,

    /** Over the page: the bar for several, the menu, and where to move something. */
    over() {
      if (!page) return '';
      const n = o.sel.length;
      return `${n ? `<div class="selbar" id="selbar" role="group" aria-label="With everything selected"><strong role="status">${n} selected</strong><button class="b" data-org="pick">Move to…</button><button class="b" data-org="copy">Copy</button><button class="b" data-org="away" data-how="archive">Archive</button><button class="b" data-org="away" data-how="delete">Delete</button><button class="ic" data-org="several" aria-label="More for everything selected">${icon.more}</button><button class="ic shut" data-org="clear" aria-label="Clear the selection">${icon.shut}</button></div>` : ''}${o.menu ? menuHTML() : ''}${o.pick ? pickHTML() : ''}`;
    },
    /** Call as a page starts to be drawn, and once it has been. */
    begin() { lines = []; side = []; read(); },
    drawn() { if (o.drag) mark(); },
  };
}
