import { altEnter } from './alt-enter.js';
import { icon, logo, px } from './art.js';
import { behaveActions } from './behave.js';
import { AIS, asking } from './connect.js';
import { heardIt, troubleStrip } from './condition.js';
import { copyActions, copyAsks, copyOffer, copyStep } from './copy-setup.js';
import { tryKit } from './kit.js';
import { addButton, addDevice } from './add-device.js';
import { editorActions, editorDrawn, editorPage } from './editor.js';
import './lent.js';
import { askWhere, screensOf, showOn } from './where.js';
import { deviceMenu, devices, door, hello, isPhone, kindOfMachine, lettingIn, lookingAt, nameOf, oldOnes, ownId, sent, studiosIn, joinedNow, typeOf, whichStudio, waitingOnes } from './letin.js';
import { sendLinksOut } from './links.js';
import { hireHint, hireItem, hirePage, mayHire } from './hire.js';
import { interviewActions } from './interview.js';
import { podcastActions, podcastDrawn, podcastPage } from './podcast.js';
import { machineTiles, openApps } from './open-apps.js';
import { draw, esc, visit } from './page.js';
import { partActions, partsDrawn } from './part-settings.js';
import { copy, play } from './plugins.js';
import { answer, made, practising } from './practice.js';
import { projectActions, projectsPage } from './projects.js';
import { rescueActions, rescuePage } from './rescue.js';
import { SECTIONS, appSection, sectionActions, sectionOf, sectionOpen, sectionPage, sectionsDrawn } from './sections.js';
import { CLIPS, clipsPage, entryOf, settingsPage, settingsTop, toSettings } from './settings.js';
import { clipsTile, emptyPanel, shootPanel } from './shoot.js';
import { showMe } from './show-me.js';
import { lookActions } from './looks.js';
import { scriptActions } from './scripts.js';
import { statusBar } from './status.js';
import { opened, updateActions, updateReady, updateTile, updatingPage } from './update.js';

const el = document.getElementById('hub');
const ui = { page: 'home', picked: null, shoot: null, note: '', busy: false,
  tab: 'added', plug: null, step: 0, want: '', forApp: 'multicam', copied: false, answer: '', problem: null, tried: null, plays: 0, setPin: false, way: localStorage.getItem('way') || '', more: false,
  set: 'machine', setOpen: false, from: 'home', clipsFrom: 'projects', find: '', look: '', kind: 'claude', addAI: false, adding: false, firstAI: null, models: {}, making: null, said: '',
  behave: null, behaveSaved: null, newKey: null, which: 'claude', how: 'desktop', connecting: false, keys: false };
if (location.hash === '#podcast') { ui.page = 'podcast'; history.replaceState(null, '', location.pathname); } // the call screen comes back here
const CLIPS_FROM = { projects: 'Projects', home: 'Home', settings: 'Settings' }; // what opens the clips coming in
let plugins = null;
let projects = null; // the running orders on this machine
let interview = null; // the one there is now, if any
let podcast = null; // and the same of a podcast in the room
let editing = null; // the edit on the Editor page
let rescuing = null; // the lost clips and broken videos
let ai = null; // the AIs, without their keys
let connector = null; // the AIs that may use the suite, without their keys
let here = null; // the hub that served this page
let other = null; // the linked machine, or { error }
let knew = null; // who that is, from when it last answered
const beside = {}; // the machines beside it, by id: what each last said, or { error }
let lost = false;
let went = null; // when an AI last turned the page. Null until the first answer

const inSettings = (id) => ui.page === 'settings' && ui.set === id;

// ---- Talking to the hub

async function call(path, send, signal) {
  if (practising) return answer(path, send);
  let res;
  try {
    res = await fetch(path, send && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(send), signal });
  } catch {
    throw Object.assign(new Error('The hub isn’t answering.'), { lost: true });
  }
  const data = await res.json().catch(() => undefined);
  if (!res.ok) throw Object.assign(new Error(data?.error || 'Something went wrong. Try again.'), { needsPin: data?.needs_pin, away: data?.away, using: data?.using, last: data?.last });
  if (data === undefined) throw Object.assign(new Error('The hub isn’t answering.'), { lost: true }); // cut off half way, as on the way to another page
  return data;
}

// This window's name for itself, and whether it is the one Studio opened or a page in a browser. The address says that at first (hub.go).
const me = Math.random().toString(36).slice(2);
let own = matchMedia('(display-mode: standalone)').matches;
try {
  if (new URLSearchParams(location.search).has('own')) { sessionStorage.setItem('own', '1'); history.replaceState(null, '', location.pathname + location.hash); }
  own ||= !!sessionStorage.getItem('own');
} catch { /* a browser that keeps nothing */ }

// What can be seen of this window, in the hub's words for it (screens.go): nothing while it is hidden, or its section isn't open yet.
function onScreen() {
  if (document.hidden) return '';
  if (sectionOf(ui.page) && !sectionOpen(ui)) return '';
  return encodeURIComponent([ui.page, ui.page === 'prompter' ? ui.way : ui.page === 'settings' ? ui.set || '' : ''].filter(Boolean).join('.'));
}

function turnTo(go) {
  if (go.way) ui.way = go.way; // for now only: which of the two somebody likes best stays as they chose it
  if (go.set) settings(go.set, go.find || '');
  else if (ui.page !== go.page || go.way || go.in) does.page({ to: go.page });
  if (go.in) { ui.go = go.in; show(); }
  setTimeout(refresh, 700); // so that the hub hears at once that it is there
}

async function refresh() {
  try {
    const now = await call(`/api/state${practising ? '' : !here ? '' : here.here ? `?on=${onScreen()}&window=${me}${own ? '&own=1' : ''}` : `?on=${onScreen()}&device=${ownId()}`}`);
    if (here && here.version !== now.version) { location.reload(); return; } // Studio was updated, and this page with it
    here = now;
    lost = false;
    if (own && now.here && now.windows && !practising) sendLinksOut(call);
    if (now.go && now.go.at !== went) { // an AI turned to a page, for the person to see
      if (!practising) setTimeout(() => turnTo(now.go)); // also a window that has only just been opened for it
      went = now.go.at;
    } else went ??= 0;
    if (['projects', 'scripts', 'looks'].includes(ui.page)) projects = await call('/api/projects').catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; });
    if (ui.page === 'podcast') [interview, podcast] = await Promise.all(['/api/interview', '/api/podcast'].map((x) => call(x).catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; })));
    if (ui.page === 'editor') editing = await call('/api/editor').catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; });
    if (ui.page === 'rescue') rescuing = await call('/api/rescue').catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; });
    if (inSettings('plugins')) plugins = await call('/api/plugins');
    if (inSettings('plugins') || inSettings('accounts')) ai = await call('/api/ai').catch((e) => { if (e.needsPin) throw e; return { error: e.message }; });
    if (inSettings('accounts') || ui.behave) connector = behavePages.fresh(connector, await call('/api/connector').catch((e) => { if (e.needsPin) throw e; return { error: e.message }; }));
    other = here.linked ? await call('/api/state?machine=other').catch(quiet) : null;
    if (!here.linked) knew = null; else knew = other.machine || knew || other.last?.machine || null; // the hub knows it too, when this page was only just opened
  } catch (e) {
    if (e.needsPin) { here = null; askPin(); return; }
    if (here && e.lost) lost = true;
    else { here = null; el.innerHTML = `<main class="main"><h1 class="j" style="font-size:38px">GORILLAGEAR Studio</h1><p>${esc(e.message)}</p></main>`; return; }
  }
  ui.way ||= here.here ? 'prompter' : 'remote'; // the prompter's own screen on the machine itself, and what runs it from anywhere else
  hello(call, here);
  if (!practising) opened(here, call);
  lookAround();
  lookBeside();
  showMe.offer(here);
  show();
  if (ui.page === 'projects') projectPages.looked();
  if (LISTS[ui.page] || ui.page === 'projects') (LISTS[ui.page] || scriptPages).looked().catch(() => {}); // the next time says what is wrong
}

// Another machine uses a camera of this one, or would like to (lent.js). Over the script there is a small picture of it too.
window.Lent.start({
  look: () => (here && !practising && !document.hidden ? call('/api/lending') : null),
  answer: (what, id) => call('/api/lending', { do: what, id }),
  picture: (camera) => `/api/lending/${encodeURIComponent(camera)}`,
  shows: () => (!here ? {} : { ask: !recording(machines().find((m) => m.own)), line: false, picture: ui.page === 'prompter' && sectionOpen(ui) }),
  where: () => { const m = !here || here.here ? null : machines().find((x) => x.own); return m ? (isPhone(m) ? `the ${m.label}` : m.name) : ''; },
  theme: () => here?.theme || 'midnight',
  changed: () => show(),
});

// The only thing a device sees before it is in.
const askPin = (problem = '') => door({ el, call, refresh }, problem);

// A machine that didn't answer, with why: off, closed or busy, and who is using it (using.go).
const quiet = (e) => ({ error: e.message, away: e.away, using: e.using, last: e.last });

// Other Studios on this network, for Home: to connect to, on this machine itself, and to switch to, on a phone or tablet.
let found = [], lookedAt = 0;
async function lookAround() {
  if (practising || ui.page !== 'home' || Date.now() - lookedAt < 60e3) return;
  lookedAt = Date.now();
  try { found = (await call('/api/found')).studios; show(); } catch { /* it is only an offer */ }
}

// The machines beside this one, mostly while Home is open. A phone that is put away takes seconds to not answer, so nothing waits for it.
let besideAt = 0, askingThem = false;
async function lookBeside() {
  const all = practising ? [] : here.beside || [];
  for (const id of Object.keys(beside)) if (!all.some((b) => b.id === id)) delete beside[id];
  // Elsewhere once a minute, for a warning when one runs low
  if (askingThem || Date.now() - besideAt < (ui.page === 'home' ? 4000 : 60e3) && all.every((b) => beside[b.id])) return;
  askingThem = true;
  await Promise.all(all.map(async (b) => { beside[b.id] = await call(`/api/state?machine=${encodeURIComponent(b.id)}`).catch(quiet); }));
  askingThem = false; besideAt = Date.now();
  if (all.length) show();
}

// Asks every two seconds while someone is looking, and not at all otherwise.
let timer;
async function watch() {
  clearTimeout(timer);
  if (document.hidden) return;
  await refresh();
  clearTimeout(timer);
  timer = setTimeout(watch, practising ? 500 : 2000);
}
document.addEventListener('visibilitychange', watch);

// Out of sight, a window asks nothing, so it says that it is still there, and when it closes. An AI then uses it and opens no other.
const gone = (is) => { if (here?.here && !practising) fetch('/api/window', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ window: me, own, is }), keepalive: true }).catch(() => {}); };
document.addEventListener('visibilitychange', () => { if (document.hidden) gone('hidden'); });
addEventListener('pagehide', () => gone('closed'));

let noteTimer;
function say(text, undo = null, undoes = 'Undo') {
  clearTimeout(noteTimer);
  ui.note = text;
  ui.undo = undo; // what puts it back, if anything does
  ui.undoes = undoes; // and what its button says
  noteTimer = setTimeout(() => { ui.note = ''; ui.undo = null; show(); }, undo ? 9000 : 5000);
  show();
}

// ---- Working out what to show

const silent = (e) => /isn't answering|hub isn’t/.test(e || '');
const hostOf = (address) => { try { return new URL(address).hostname; } catch { return ''; } };

/** Every machine that runs Studio: this one, the linked one, and those beside it. One that can't be used now is off, with why. */
function machines() {
  const away = ({ error, away: why, using, last }) => ({ apps: [], shoots: [], off: true, error, using, last, asleep: why || (silent(error) ? 'off' : '') });
  const list = [{ ...here.machine, id: 'this', apps: here.apps, shoots: here.shoots, own: true, here: here.here, status: here.status, using: here.using }];
  if (other?.machine) list.push({ ...other.machine, id: 'other', apps: other.apps, shoots: other.shoots, asks: other.asks, status: other.status, using: other.using, at: hostOf(here.settings?.link), looking: other.looking });
  else if (other?.error && knew) list.push({ ...knew, id: 'other', at: hostOf(here.settings?.link), ...away(other) });
  for (const b of practising ? [] : here.beside || []) {
    const now = beside[b.id];
    if (!now) continue; // it was only just connected, or this page was only just opened
    list.push({ ...b, beside: true, at: hostOf(b.address), ...(now.machine ? { ...now.machine, apps: now.apps, shoots: now.shoots, asks: now.asks, status: now.status, using: now.using } : away(now)), id: b.id });
  }
  // Two of one kind go by their names. A phone's name is only its model, so those are counted.
  const seen = {};
  for (const m of list) {
    const type = typeOf(m), alike = list.filter((x) => typeOf(x) === type).length > 1;
    seen[type] = (seen[type] || 0) + 1;
    if (m.called) { m.label = m.called; continue; }
    m.label = !alike ? type : isPhone(m) ? seen[type] > 1 ? `${type} ${seen[type]}` : type : m.name;
    if (alike && !isPhone(m) && m.at && list.some((x) => x !== m && x.name === m.name)) m.label = `${m.name}, ${m.at}`; // two kits with one name
  }
  const place = (m) => ['pi', 'computer'].indexOf(kindOfMachine(m)) + 1 || 3;
  return list.sort((a, b) => place(a) - place(b));
}
const others = (list) => list.filter((m) => !m.own);
/** The two that share their shoots. */
const pair = (list) => list.filter((m) => !m.beside && !m.off);
const pickedOf = (list) => list.find((m) => m.id === ui.picked) || list.find((m) => m.own);

// The same shoot can be on both machines. The copy on the one doing the work
// is the one that is up to date.
function allShoots(list) {
  const found = new Map();
  for (const m of list) {
    for (const s of m.shoots) {
      const id = s.id || s.key;
      const entry = { ...s, on: m };
      const old = found.get(id);
      if (!old || s.machine === m.name && old.machine !== old.on.name) found.set(id, entry);
    }
  }
  return [...found.values()].sort((a, b) => b.started - a.started);
}

const owner = (s, list) => list.find((m) => m.name === (s.machine || '').toLowerCase());
const recording = (m) => m?.apps.some((a) => a.busy.length > 0);

function statusOf(s, list) {
  return (s.status === 'working' || s.status === 'queued') && recording(owner(s, list)) ? 'recording' : s.status;
}

function doing(m) {
  if (recording(m)) return 'rec';
  const mine = m.shoots.filter((s) => (s.machine || '').toLowerCase() === m.name);
  if (mine.some((s) => s.status === 'working')) return 'busy';
  const last = mine[0]?.status;
  if (last === 'stopped' || last === 'cutoff') return 'stop';
  if (last === 'ready' || last === 'check' || last === 'upload') return 'done';
  return m.kind === 'pi' ? 'cards' : 'awake';
}

// ---- Pages

function home(all) {
  const list = pair(all);
  const shoots = allShoots(list);
  const shoot = shoots.find((s) => s.key === ui.shoot) || shoots.find((s) => s.status === 'working') || shoots[0];
  const panel = shoot
    ? shootPanel({ shoot, all: shoots, status: statusOf(shoot, list), owner: owner(shoot, list), canOpen: shoot.on.here && here.folders, canTry: shoot.on.here && !practising, hint: mayHire(here, list) ? hireHint(here, shoot, statusOf(shoot, list)) : '' })
    : emptyPanel(list.some((m) => m.own ? here.looking : m.looking), here.here);
  const near = practising || !here.here ? [] : found.filter((f) => !f.linked && !(here.beside || []).some((b) => b.address === f.address));
  return (practising ? '' : whichStudio(here, found) + lookingAt(here)) + clipsTile(here.status?.clips) + `<div class="home">${panel}${openApps({ machines: all, picked: pickedOf(all), doing, here, found: near, from: practising ? [] : studiosIn(here, all), naming: ui.nameMachine === pickedOf(all).id, opened: ui.condition?.[pickedOf(all).id + (pickedOf(all).off ? ' off' : '')] })}</div>${practising ? '' : devices(here, other, all, ui)}`;
}

function switcher(list) {
  return list.length < 2 ? '' : machineTiles(list, list.includes(pickedOf(list)) ? pickedOf(list) : list.find((m) => m.own), doing);
}

function show() {
  if (!here) return;
  const list = machines();
  const updating = updatingPage(here, lost);
  const section = updating ? null : sectionOf(ui.page);
  const own = list.find((m) => m.own);
  const busy = (app, what) => own.apps.some((x) => x.id === app && x.busy.includes(what));
  const item = (id, name, drawing, live = '', fresh = '') => `<button class="ri${live ? ' live' : ''}" data-do="page" data-to="${id}"${ui.page === id || ['scripts', 'clips'].includes(ui.page) && id === 'projects' || ui.page === 'looks' && id === 'lights' || ui.page === 'rescue' && id === 'settings' ? ' aria-current="page"' : ''}>${drawing}<span>${name}</span>${live || fresh ? `<i${live ? '' : ' class="fresh"'} role="img" aria-label="${esc(live || fresh)}"></i>` : ''}</button>`;
  const parts = Object.fromEntries(SECTIONS.map((s) => [s.id, item(s.id, s.name, icon[s.icon], busy(s.app, 'recording') && s.id !== 'lights' ? 'Recording' : '')]));
  const pages = { home: item('home', 'Home', icon.home), projects: item('projects', 'Projects', icon.projects), podcast: item('podcast', 'Podcast', icon.interview), editor: item('editor', 'Editor', icon.editor), settings: item('settings', 'Settings', icon.settings, '', updateReady(here)) };
  const hire = mayHire(here, pair(list)) ? hireItem(here, ui.page) : '';
  // The room builder is a page of its own, so the way to it goes while anything records or a script runs: leaving this page would close the
  // sections in it. A Pi's own screen has no use for it. It is told when the hire links are off, and then says nothing of hire either.
  const room = here.here && here.machine.kind === 'pi' || pair(list).some((m) => m.apps.some((a) => a.busy.length)) ? ''
    : `<a class="ri" href="/room/${here.hire ? '' : '?hire=0'}" title="Room builder: plan the room, cameras and lights in 3D">${icon.room}<span>3D room</span></a>`;
  const more = ['lights', 'looks', 'podcast', 'sync', 'editor', 'settings', 'rescue', 'hire'];
  const rail = `<nav class="rail nav" aria-label="Studio">${pages.home}${pages.projects}<hr>${parts.prompter}${parts.cameras}${parts.lights}${pages.podcast}${parts.sync}${pages.editor}${room}<hr class="gap">${hire}${addButton('ri')}${pages.settings}</nav>`;
  const low = `<nav class="nav low" aria-label="Studio">${pages.home}${pages.projects}${parts.prompter}${parts.cameras}<button class="ri" data-do="more" aria-expanded="${ui.more}"${more.includes(ui.page) ? ' aria-current="page"' : ''}>${icon.more}<span>More</span>${updateReady(here) ? `<i class="fresh" role="img" aria-label="${esc(updateReady(here))}"></i>` : ''}</button></nav>${ui.more ? `<div class="more nav" id="more">${parts.lights}${pages.podcast}${parts.sync}${pages.editor}${pages.settings}${addButton('ri')}${room}${hire}</div>` : ''}`;
  const on = others(list).filter((m) => !m.off);
  const link = lost ? ['var(--error-text)', 'Hub not answering'] : on.length && !other?.error ? ['var(--ok)', `${on.length > 2 ? `${on.length} machines` : on.map((m) => m.called || (m.kind === 'pi' ? 'Pi' : isPhone(m) ? m.label : m.name)).join(' and ')} connected`] : other ? ['var(--warn)', { busy: 'Other machine busy', closed: 'Studio closed on the other machine' }[other.away] || 'Other machine not answering'] : null;
  el.dataset.ggTheme = here.theme;
  showMe.check();
  const { strip, card } = showMe.html(ui);
  const tools = `${link ? `<span class="m link" title="${esc(link[1])}" style="display:flex;align-items:center;gap:9px;font-size:14px"><span style="width:9px;height:9px;border-radius:50%;background:${link[0]}"></span><span class="link-name">${esc(link[1])}</span></span>` : ''}${showMe.button()}${ui.page === 'home' ? addButton('b p add-home') : ''}${here.here && !here.windows ? '' : `<button class="b q fs" data-do="full" style="width:48px;padding:0">${icon.full}</button>`}`;
  el.classList.toggle('in-section', !!section);
  el.classList.toggle('in-settings', ui.page === 'settings');
  const top = ui.page === 'settings' ? settingsTop(ui) : ui.page === 'clips' ? `<h1 class="j">${CLIPS.name}</h1><button class="b" data-do="clipsback">Back to ${CLIPS_FROM[ui.clipsFrom]}</button>` : `<div class="brand">${logo}<span class="j">Studio</span></div>`;
  const org = projectPages.org;
  org.begin();
  const folders = updating ? '' : org.tree(); // drawn first: the page then says which lines it has
  draw(el, `${rail}${folders}<div class="stage" id="stage"><header class="top" style="flex:none"${section ? ' hidden' : ''}>${top}${statusBar(own.status, others(list))}<div class="tools">${tools}</div></header>
${practising ? '' : window.Lent.strip()}<main class="main" id="${section ? 'section' : ui.page}">${lettingIn(waitingOnes(here, others(list)))}${practising ? '' : troubleStrip(list, joinedNow(here, list), !!section && recording(own)) + copyAsks(here) + (here.here && !inSettings('copy') ? copyStep(here.copy) : '') + (ui.page === 'home' ? copyOffer(here.copy) : '')}${asking(here, other)}${updating || (section ? sectionPage(section, ui, here) : ui.page === 'home' ? updateTile(here, ui) + home(list) : ui.page === 'projects' ? projectsPage({ data: projects, ui, here, linked: other?.machine, org, connector }) : LISTS[ui.page] ? LISTS[ui.page].html() : ui.page === 'rescue' ? rescuePage(rescuing, ui) : ui.page === 'podcast' ? podcastPage({ data: podcast, interview, ui, here }) : ui.page === 'editor' ? editorPage({ data: editing, ui, here, org }) : ui.page === 'clips' ? clipsPage(here) : ui.page === 'hire' ? hirePage() : settingsPage({ here, other, ui, picked: pair(list).includes(pickedOf(list)) ? pickedOf(list) : own, switcher: switcher(pair(list)), beside: list.filter((m) => m.beside), plugins, ai, connector, projects }))}</main><div id="frames"${section ? '' : ' hidden'}></div>
<div class="notes" aria-live="polite">${ui.note ? `<div class="note">${ui.undo ? `<span>${esc(ui.note)}</span><button class="b" data-do="undo">${ui.undoes}</button>` : esc(ui.note)}</div>` : ''}</div>${strip}</div>${low}${updating ? '' : org.over() + (ui.page === 'home' ? deviceMenu(here, ui) : '')}${card}`);
  org.drawn();
  if (!updating) sectionsDrawn(ui, here, { call, show, settings });
  partsDrawn(updating ? null : ui.page === 'clips' ? CLIPS : ui.page === 'settings' && !ui.find.trim() ? entryOf(ui.set) : null, here, { call, show, settings, find: ui.look });
  lookFor();
  podcastDrawn({ data: podcast, interview, ui, call, show, refresh });
  editorDrawn({ ui });
  behavePages.drawn();
  tryKit(document.getElementById('trykit'), ui.tried, call);
  nameFull();
  showMe.drawn(el, ui);
}

// ---- Doing things

// A setting that was found: Studio's own are on the page already. One in a part is looked for by the part.
function lookFor() {
  if (!ui.look) return;
  const words = ui.look.toLowerCase(), line = [...document.querySelectorAll('#setown .set, #setown h2, #setown h3')].find((x) => x.textContent.toLowerCase().includes(words));
  ui.look = '';
  if (!line) return;
  line.classList.add('found');
  setTimeout(() => line.scrollIntoView({ block: 'center' }));
  setTimeout(() => line.classList.remove('found'), 2500);
}

// Asked for by a part: one of its own settings, or another part's.
function settings(id, find = '') {
  toSettings(ui, id);
  Object.assign(ui, { look: find, behave: null });
  show(); refresh(); scrollTo(0, 0);
}

async function openApp(id, mode, view = '') {
  const m = pickedOf(machines());
  const app = m.apps.find((a) => a.id === id);
  // A browser only allows a new tab during the press itself.
  const tab = here.here || practising ? null : window.open('', '_blank');
  if (!practising && !app.running) say(`Starting ${app.name}`);
  try {
    const { url } = await call(`/api/apps/${encodeURIComponent(id)}/open`, { mode, view, machine: m.id });
    if (url && !/^http:\/\//.test(url)) throw new Error('That address wasn’t understood.');
    if (url && tab) { tab.opener = null; tab.location = url; } else if (url) location.assign(url); else tab?.close();
  } catch (e) {
    tab?.close();
    say(e.message);
  }
}

async function save(change, done) {
  try {
    await call('/api/settings', change);
    if (done) say(done);
    await refresh();
    return true;
  } catch (e) {
    say(e.message);
  }
}

async function change(path, send) {
  try { await call(path, send); ui.setPin = false; } catch (e) { say(e.message); }
  await refresh();
}

// Has the person's own AI make the plug-in. Leaving or stopping ends it, so it
// can't carry on costing money.
async function make() {
  const job = { stop: new AbortController(), since: Date.now() };
  Object.assign(ui, { making: job, said: '', problem: null });
  const clock = setInterval(show, 1000);
  show();
  try {
    const t = await call('/api/build/make', { app: ui.forApp, want: ui.want }, job.stop.signal);
    if (t.said) ui.said = t.said;
    else if (t.problem) ui.said = `It made something that doesn’t work: ${t.problem}. Try again, or describe it differently.`;
    else { ui.tried = t; if (inSettings('plugins') && ui.step === 2) ui.step = 3; else say(`${t.plugin.name} is ready to try`); }
  } catch (e) {
    say(job.stop.signal.aborted ? 'Stopped' : e.message);
  }
  clearInterval(clock);
  ui.making = null;
  show();
}

const rescuePages = rescueActions({ ui, call, refresh, show, say, data: () => rescuing, open: () => { if (ui.page !== 'rescue') does.page({ to: 'rescue' }); } });
const projectPages = projectActions({ repair: (shoot) => rescuePages.recording(shoot), ui, call, refresh, show, say, el, data: () => projects, here: () => here, apps: () => here?.apps || [],
  openCameras: (go) => { does.page({ to: 'cameras' }); ui.go = go; show(); },
  openSync: (id) => { does.page({ to: 'sync' }); ui.go = `project:${id}`; show(); },
  openPrompter: () => openPrompter(),
  behaves: (id) => behavePages.does.bhproject({ id }),
  openList: (list, id) => { does.page({ to: list }); LISTS[list].at(id); show(); },
  openScript: (s) => scriptPages.edit(s),
  scripts: () => scriptPages,
  others: () => (ui.page === 'editor' ? editorPages.page() : LISTS[ui.page] && !(ui.script && !ui.kept) && projects && !projects.error ? LISTS[ui.page].page : null) });
const openPrompter = () => { ui.way = here.here ? 'prompter' : 'remote'; return does.page({ to: 'prompter' }); };
/** After a script was put up: on the screens the person wants it on. script: { filename, source }, to copy to a Studio of its own. */
async function showScript(script, title) {
  const rows = practising ? [] : screensOf(here, machines(), !!script), own = rows.find((r) => r.mine);
  if (rows.filter((r) => r.awake).length < 2) return true;
  const to = await askWhere({ rows, title, theme: here.theme, also: here.machine.kind === 'pi' && !here.screen ? `It also goes to the prompter screen on ${nameOf(here.machine)} itself, if that has one.` : '' });
  if (!to) return false;
  if (script && to.on.some((r) => !r.machine)) await call('/api/scripts/read', script);
  ui.way = own && to.on.includes(own) ? 'prompter' : 'remote';
  if (to.on.some((r) => !r.machine)) does.page({ to: 'prompter' }); // it is run from here, if it isn't read here
  const far = to.on.filter((r) => !r.mine);
  if (!far.length && !to.off.some((r) => !r.mine)) return 'done';
  say(far.length ? `Asking ${far.map((r) => r.name).join(' and ')}` : 'One moment');
  const wrong = await showOn(to, call, script);
  say(wrong.length ? wrong.join(' ') : `The script shows on ${to.on.map((r) => r.name).join(' and ')}`);
  return 'done';
}
const openProject = (id) => { does.page({ to: 'projects' }); return does.pjopen({ id }); };
const scriptPages = scriptActions({ ui, call, refresh, show, say, openPrompter, showScript, openProject, projects: () => projects, here: () => here, org: () => projectPages.org, bin: projectPages.bin,
  // Written on a page of its own, which goes back to where it was opened from
  turnTo: () => { if (ui.page === 'scripts') return; const back = projectPages.open() || 'Projects'; does.page({ to: 'scripts' }); ui.back = back; },
  turnBack: () => { if (!ui.back) return false; Object.assign(ui, { page: 'projects', back: '' }); show(); refresh(); scrollTo(0, 0); return true; } });
const lookPages = lookActions({ ui, call, refresh, show, say, openProject, projects: () => projects, org: () => projectPages.org, bin: projectPages.bin });
const LISTS = { scripts: scriptPages, looks: lookPages };

const interviewPages = interviewActions({ ui, call, refresh, show, say, copy, data: () => interview });
const podcastPages = podcastActions({ ui, call, refresh, show, say, data: () => podcast });
const editorPages = editorActions({ ui, call, refresh, show, say, data: () => editing, org: () => projectPages.org });

const behavePages = behaveActions({ ui, call, refresh, show, say, data: () => connector, projects: () => projects });

const does = {
  ...behavePages.does,
  ...interviewPages.does,
  ...podcastPages.does,
  ...editorPages.does,
  ...projectPages.does,
  ...scriptPages.does,
  ...lookPages.does,
  ...rescuePages.does,
  ...updateActions({ ui, call, refresh, say, show }),
  undo: () => { const undo = ui.undo; ui.note = ''; ui.undo = null; return undo?.(); },
  ...partActions(() => show()),
  ...copyActions({ call, say, refresh }),
  entry: (d) => {
    Object.assign(ui, { set: d.to, setOpen: true, find: '', look: d.find || '', step: 0, behave: null });
    if (document.getElementById('find')) document.getElementById('find').value = '';
    show(); refresh(); scrollTo(0, 0);
  },
  usehere: async () => {
    Object.assign(ui, { moving: true, brought: [] });
    show();
    try {
      let said = await call('/api/setup/here', {});
      if (said.ask && confirm(`${said.ask}\n\nUse them here anyway?`)) said = await call('/api/setup/here', { force: true });
      if (!said.ask) { ui.brought = said.notes || []; say('Your cameras and lights are used here now'); }
    } catch (e) { say(e.message); }
    ui.moving = false;
    await refresh();
  },
  allsettings: () => { ui.setOpen = false; show(); scrollTo(0, 0); },
  // Projects is left as it was, with the same one open
  clipsback: () => { if (ui.clipsFrom !== 'projects') return ui.clipsFrom === 'settings' ? does.page({ to: 'settings', at: 'storage' }) : does.page({ to: ui.clipsFrom }); ui.page = 'projects'; show(); refresh(); scrollTo(0, 0); },
  setback: () => does.page({ to: ui.from }),
  letin: async (d) => { try { await call(`/api/ask/${d.id}`, { yes: d.yes === 'true', machine: d.on }); if (d.yes === 'true') say('It’s in'); } catch (e) { say(e.message); } await refresh(); },
  connectto: (d) => does.adddevice({ connect: { address: d.address, name: d.name, kind: d.kind } }),
  takeoff: (d) => { if (confirm(`Take ${d.name} off? Nothing on it is lost.${d.id === 'other' ? ' The two stop sharing projects, settings and cameras.' : ''} Connect it again whenever you like.`)) return change(`/api/machines/${d.id}/remove`, {}); },
  finddevice: () => does.adddevice({ kind: here.machine.kind === 'pi' ? 'computer' : 'pi' }),
  adddevice: ({ connect = null, kind = 'phone' } = {}) => {
    ui.more = false;
    if (practising) return say('This is where you’d add a phone or tablet. Leave the practice first.');
    addDevice({ call, theme: here.theme, here, settings, connect, kind, waiting: () => waitingOnes(here, others(machines())), answer: does.letin, copies: () => copyAsks(here), does, done: () => { lookedAt = 0; return refresh(); }, linked: other?.machine ? { here: nameOf(here.machine), other: nameOf(other.machine) } : null });
    show();
  },
  toapps: () => { toSettings(ui, 'machine'); show(); refresh(); scrollTo(0, 0); },
  toai: () => { toSettings(ui, 'accounts'); ui.keys = true; show(); refresh(); scrollTo(0, 0); },
  keys: () => { ui.keys = !ui.keys; show(); },
  connecting: () => { ui.connecting = !ui.connecting; show(); },
  which: (d) => { ui.which = d.to; show(); },
  how: (d) => { ui.how = d.to; show(); },
  keydone: () => { ui.newKey = null; show(); },
  copytext: async (d) => say(await copy(d.text) ? 'Copied' : 'This browser won’t copy. Select it and copy it yourself'),
  connector: (d) => change('/api/connector/switch', { on: d.on === 'true' }),
  premiere: (d) => change('/api/connector/switch', { premiere: d.on === 'true' }),
  sees: (d) => change('/api/connector/switch', { sees: d.on === 'true' }),
  away: (d) => change('/api/connector/switch', { away: d.on === 'true' }),
  unconnect: (d) => { if (confirm('Remove this connection? Its key stops working straight away.')) return change(`/api/connector/ais/${d.id}/remove`, {}); },
  reply: async (d) => {
    try {
      await call(`/api/requests/${d.id}`, { yes: d.yes === 'true', always: d.always === 'true', machine: d.on });
      say(d.always ? 'Done. It won’t ask again' : d.yes === 'true' ? 'Done' : 'Told it no');
    } catch (e) { say(e.message); }
    await refresh();
  },
  aikind: (d) => { ui.kind = d.to; show(); },
  addai: () => { ui.addAI = !ui.addAI; show(); },
  aidefault: (d) => change('/api/ai/default', { id: d.id }),
  aifirst: (d) => { const id = ui.firstAI; ui.firstAI = null; return change('/api/ai/default', { id, everything: d.all === 'true' }); },
  aitest: async (d) => {
    try {
      ui.models[d.id] = (await call(`/api/ai/providers/${d.id}/test`, {})).models;
      say('It works');
    } catch (e) { say(e.message); }
  },
  airemove: (d) => { if (confirm('Remove this AI and its key from this machine?')) { ui.firstAI = null; return change(`/api/ai/providers/${d.id}/remove`, {}); } },
  soundremove: (d) => { if (confirm('Remove this key from this machine?')) return change(`/api/ai/sound/${d.id}`, { key: '' }); },
  make: () => { make(); },
  stop: () => { ui.making?.stop.abort(); },
  tryadded: async (d) => {
    try {
      const t = await call(`/api/plugins/${d.id}/try`, {});
      if (t.problem) return say(`It won’t start: ${t.problem}.`);
      ui.tried = t; ui.step = 3; show();
    } catch (e) { say(e.message); }
  },
  tryexample: async (d) => {
    try { ui.tried = await call('/api/build/example', { id: d.to }); ui.step = 3; show(); scrollTo(0, 0); } catch (e) { say(e.message); }
  },
  fixadded: async (d) => say(await copy(plugins.plugins.find((p) => p.id === d.id).fix) ? 'Message copied. Give it to your AI' : 'This browser won’t copy. Try another one'),
  ...sectionActions({ ui, call, show, say, openApp }),
  more: () => { ui.more = !ui.more; show(); },
  page: (d) => {
    if (ui.page === 'scripts' && !scriptPages.mayGo()) return;
    if (d.to !== ui.page) { projectPages.org.leave(); scriptPages.leave(); ui.kept = ''; }
    if (LISTS[d.to]) { ui.at[d.to] = null; scriptPages.leave(); ui.kept = ''; }
    Object.assign(ui, { more: false, go: '', step: 0, back: '', behave: null });
    // Its Back goes to where it was opened, and still does after a look at its settings
    if (d.to === 'clips' && ui.page !== 'clips' && !(ui.page === 'settings' && ui.from === 'clips')) ui.clipsFrom = CLIPS_FROM[ui.page] ? ui.page : 'projects';
    if (practising && sectionOf(d.to)) made.opened = d.to;
    if (d.to === 'projects') projectPages.start();
    if (d.to === 'settings') toSettings(ui, d.at); else ui.page = d.to;
    show(); refresh(); scrollTo(0, 0);
  },
  condition: () => {
    const m = pickedOf(machines()), key = m.id + (m.off ? ' off' : '');
    ui.condition = { ...ui.condition, [key]: !(ui.condition?.[key] ?? !!m.off) };
    show();
  },
  heardit: (d) => { heardIt(d.key); show(); },
  machine: (d) => { ui.picked = d.to; ui.nameMachine = null; show(); },
  namemachine: () => { ui.nameMachine = pickedOf(machines()).id; show(); document.getElementById('machname')?.select(); },
  whereto: async () => { try { if (await showScript(null, '') === true) say('No other screen is awake'); } catch (e) { say(e.message); } },
  devmenu: (d) => {
    if (ui.devMenu?.id === d.id) { ui.devMenu = null; show(); return; }
    const b = [...document.querySelectorAll('.dev-dots')].find((x) => x.dataset.id === d.id).getBoundingClientRect();
    ui.devMenu = { id: d.id, right: Math.max(8, innerWidth - b.right), bottom: Math.max(8, Math.min(innerHeight - b.top + 6, innerHeight - 380)) };
    show();
    document.querySelector('#devmenu button')?.focus();
  },
  devshut: () => { ui.devMenu = null; show(); },
  showon: async (d) => {
    const on = here.joined.find((x) => x.ids.includes(d.id));
    ui.devMenu = null;
    say(`Asking ${on.name}`);
    try { await call('/api/devices/show', { ids: on.ids, page: d.page }); say(`${on.name} shows ${{ prompter: 'the prompter', remote: 'the remote', cameras: 'Cameras', home: 'Home' }[d.page]} now`); } catch (e) { say(e.message); }
    await refresh();
  },
  open: (d) => openApp(d.app, d.mode, d.view),
  shoot: (d) => call(`/api/shoots/${d.key}/open`, { what: d.what }).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
  tryagain: (d) => call(`/api/shoots/${d.key}/again`, {}).then(() => { say('Trying again'); refresh(); }).catch((e) => say(e.message)),
  tab: (d) => { ui.tab = d.to; show(); },
  plug: (d) => { ui.plug = d.to; show(); },
  switch: (d) => change(`/api/plugins/${d.id}/switch`, { on: d.on === 'true' }),
  feature: (d) => change(`/api/features/${d.app}/${d.id}/switch`, { on: d.on === 'true' }),
  remove: (d) => { if (confirm('Remove this plug-in from this machine?')) return change(`/api/plugins/${d.id}/remove`, {}); },
  step: (d) => { if (d.to === '2' && !ui.want.trim()) return say('Say what it should do first.'); ui.step = Number(d.to); show(); },
  forapp: (d) => { ui.forApp = d.to; ui.copied = false; show(); },
  brief: async (d) => {
    try {
      const files = d.files === 'true';
      const { brief } = await call('/api/build/brief', { app: ui.forApp, want: ui.want, files });
      const ok = await copy(brief);
      ui.copied = ok && (files ? 'files' : 'chat');
      say(ok ? files ? 'Brief copied. Give it to your agent' : 'Brief copied. Paste it into your AI chat' : 'This browser won’t copy. Try another one');
    } catch (e) { say(e.message); }
  },
  fix: async () => say(await copy(ui.problem.fix) ? 'Message copied. Paste it into your AI chat' : 'This browser won’t copy. Try another one'),
  check: async () => {
    if (!ui.answer.trim()) return say('Paste the answer first.');
    try {
      const t = await call('/api/build/check', { app: ui.forApp, answer: ui.answer });
      ui.problem = t.problem ? t : null;
      if (!t.problem) { ui.tried = t; ui.step = 3; }
      show();
    } catch (e) { say(e.message); }
  },
  replay: () => { ui.plays++; show(); },
  add: async () => {
    try {
      await call('/api/build/add', { try: ui.tried.try });
      Object.assign(ui, { plug: ui.tried.plugin.id, tab: 'added', step: 0, want: '', answer: '', copied: false });
      say(`${ui.tried.plugin.name} is on`);
      ui.tried = null;
      await refresh();
    } catch (e) { say(e.message); }
  },
  theme: (d) => save({ theme: d.to }),
  hire: () => { const on = !here.hire; return save({ hire: on }).then((ok) => { if (ok && !on && ui.page === 'home') say('Hire links are off. They’re in Settings, This machine.', () => save({ hire: true })); }); },
  forget: (d) => save({ remove_shoots: d.path }, 'Taken off the list. The folder itself is still there'),
  pinon: () => { if (here.settings.pin.pin) return change('/api/pin', { on: !here.settings.pin.on }); ui.setPin = true; show(); },
  pinoff: () => change('/api/pin', { on: false }),
  newpin: () => { ui.setPin = true; show(); },
  alldevices: () => { ui.devices = !ui.devices; ui.naming = null; show(); },
  namedevice: (d) => { ui.devMenu = null; ui.naming = d.id; show(); document.getElementById('devname')?.select(); },
  signout: (d) => { ui.devMenu = null; show(); if (!here.signed_in || confirm(`Sign ${d.name} out? It then needs an Allow or the PIN to come back.`)) return change('/api/devices/remove', { ids: d.ids.split(' ') }); },
  signoutold: () => {
    const old = oldOnes(here, other);
    if (!here.signed_in || confirm(`Sign out ${old.length} devices that haven’t been here for a day or more? Any you still use then needs an Allow or the PIN to come back.\n\n${old.map((d) => d.name).join(', ')}`)) return change('/api/devices/remove', { ids: old.flatMap((d) => d.ids) });
  },
  net: () => save({ open_to_network: !here.open_to_network }),
  ...showMe.does(ui, () => show()),
  full: () => {
    // Opened full screen, or with F11, it is the window that is: asking for a size brings it back, as nothing else here can.
    if (windowIsFull()) { const [w, h] = lastSize(); resizeTo(w, h); setTimeout(() => { stuck = windowIsFull(); nameFull(); }, 1500); return; }
    (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => say('This browser can’t do full screen here.'));
  },
};

const fullKey = () => { if (!(stuck && windowIsFull())) does.full(); };
altEnter(fullKey);
addEventListener('message', (e) => { // the same keys in one of the parts (in-studio.js). The press there counts for this page too
  if (e.data?.type !== 'studio-full') return;
  const frame = [...document.querySelectorAll('iframe[name=studio]')].find((f) => f.contentWindow === e.source);
  if (frame && new URL(frame.src).origin === e.origin) fullKey();
});

// The button's name follows what the window is, and it goes where there is no way out (a kiosk).
let stuck = false;
function nameFull() {
  const on = !!document.fullscreenElement || windowIsFull(), name = on ? 'Exit full screen' : 'Full screen';
  for (const b of document.querySelectorAll('[data-do=full]')) {
    b.title = `${name} (Alt+Enter)`;
    b.setAttribute('aria-label', name);
    b.hidden = stuck && windowIsFull();
  }
}
document.addEventListener('fullscreenchange', nameFull);
matchMedia('(display-mode: fullscreen)').addEventListener('change', nameFull);
const windowIsFull = () => !document.fullscreenElement && matchMedia('(display-mode: fullscreen)').matches;
const keptSize = () => (localStorage.getItem('window') || '').split('x').map(Number);
function lastSize() {
  const [w, h] = keptSize();
  return [w >= 400 ? w : Math.round(screen.availWidth * 0.8), h >= 300 ? h : Math.round(screen.availHeight * 0.8)];
}
addEventListener('resize', () => setTimeout(() => {
  if (!document.fullscreenElement && matchMedia('(display-mode: standalone)').matches) localStorage.setItem('window', `${outerWidth}x${outerHeight}`);
}, 500));
// A browser keeps a window's size only when it is closed by hand, not when the hub opens it afresh.
addEventListener('load', () => {
  const [w, h] = keptSize();
  if (matchMedia('(display-mode: standalone)').matches && !/Android/.test(navigator.userAgent) && navigator.standalone === undefined
    && w >= 400 && h >= 300 && Math.abs(w - outerWidth) + Math.abs(h - outerHeight) > 40) resizeTo(w, h);
});

async function connect(form) {
  try {
    ui.newKey = await call('/api/connector/ais', { name: form.elements.connect.value.trim(), can: form.elements.cando.value });
    ui.connecting = false;
    ui.how = AIS[ui.which][1][0][0];
    await refresh();
  } catch (e) { say(e.message); }
}

async function addAI(form) {
  if (ui.adding) return;
  const field = (id) => form.elements[id]?.value.trim() || '';
  const none = !ai.providers.length;
  ui.adding = true;
  show();
  try {
    await call('/api/ai/providers', { kind: ui.kind, name: field('ainame'), url: field('aiurl') || (ui.kind === 'local' ? form.elements.aiurl.placeholder : ''), key: field('aikey') });
    form.reset();
    ui.addAI = false;
    say('It works, and it’s saved');
    await refresh();
    if (none) ui.firstAI = ai.providers[0]?.id;
  } catch (e) { say(e.message); }
  ui.adding = false;
  show();
}

// One press at a time. Another button pressed meanwhile gets its turn, unless
// that takes so long that it would come as a surprise. A double press counts once.
let pressed = null, waiting = null, since = 0;
// A press in a menu down the side leaves the page of how Claude behaves
el.addEventListener('click', (e) => { if (e.target.closest('.tree button:not([data-org=turn],[data-org=folder],[data-org=fresh],[data-org=dots]), .set-list button')) ui.behave = null; }, true);
el.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-do]');
  if (!b) return;
  const d = { ...b.dataset }, what = JSON.stringify(d); // the page may have changed by then
  if (ui.busy) {
    if (what !== pressed) waiting = { d, what, at: Date.now() };
    if (Date.now() - since > 1000) say('Still doing the last thing you pressed. One moment'); // never nothing at all
    return;
  }
  ui.busy = true;
  try {
    for (let next = { d, what }; next; next = waiting && Date.now() - waiting.at < 3000 ? waiting : null) {
      waiting = null;
      pressed = next.what;
      since = Date.now();
      await does[next.d.do](next.d);
    }
  } finally { ui.busy = false; waiting = null; }
});
el.addEventListener('change', (e) => {
  const { value, dataset: d } = e.target;
  projectPages.changed(e.target);
  podcastPages.changed(e.target);
  editorPages.changed(e.target);
  behavePages.changed(e.target);
  if (e.target.id === 'pickshoot') { ui.shoot = value; show(); }
  if (e.target.id === 'premiere') save({ premiere: Number(value) });
  if (e.target.id === 'soundeditor') save({ sound_editor: value });
  if (d.can) change(`/api/connector/ais/${d.can}/can`, { can: value });
  if (d.feature) change(`/api/ai/features/${d.feature}`, { uses: value });
  if (d.model) change(`/api/ai/providers/${d.model}/models`, { [d.which]: value });
});
// The list of models is only fetched when someone goes to change one.
el.addEventListener('focusin', async ({ target: { dataset: d } }) => {
  if (!d.model || ui.models[d.model]) return;
  try { ui.models[d.model] = (await call(`/api/ai/providers/${d.model}/test`, {})).models; show(); } catch (e) { say(e.message); }
});
el.addEventListener('input', (e) => { projectPages.sliding(e.target); editorPages.typing(e.target); behavePages.typing(e.target); scriptPages.typing(e.target); if (e.target.id === 'find') { ui.find = e.target.value; show(); } if (e.target.dataset.keep) { ui[e.target.dataset.keep] = e.target.value; ui.copied = false; } });
el.addEventListener('load', (e) => { if (e.target.id === 'tryframe' && ui.tried) play(e.target, ui.tried.play); }, true);
el.addEventListener('error', (e) => { if (e.target.dataset?.film) rescuePages.dark(e.target.dataset.film); }, true);
el.addEventListener('submit', (e) => {
  e.preventDefault();
  const id = e.target.dataset.ask;
  if (id === 'ai') { addAI(e.target); return; }
  if (id === 'connect') { connect(e.target); return; }
  if (rescuePages.sent(id, e.target) || projectPages.sent(id, e.target) || interviewPages.sent(id, e.target) || podcastPages.sent(id) || editorPages.sent(id, e.target)) return;
  const value = e.target.elements[id].value.trim();
  if (id === 'pin') {
    call('/api/login', { pin: value, ...sent() }).then(refresh, (err) => { e.target.reset(); askPin(err.message); });
    return;
  }
  if (id.startsWith('sound-') && value) change(`/api/ai/sound/${id.slice(6)}`, { key: value, region: e.target.elements[`region-${id.slice(6)}`]?.value || '' });
  if (id === 'devname') { ui.naming = null; if (value) change('/api/devices/name', { ids: e.target.dataset.ids.split(' '), name: value }); else show(); }
  if (id === 'machname') {
    const at = e.target.dataset.id;
    call(`/api/machines/${encodeURIComponent(at)}/name`, { name: value }).then(() => { ui.nameMachine = null; if (at !== 'this') return new Promise((ok) => setTimeout(ok, 100)); }, (err) => say(err.message)).then(refresh);
  }
  if (id === 'newpin') change('/api/pin', { pin: value, on: true });
  if (id === 'linkpin') save({ link: here.settings.link, link_pin: value }, 'Linked');
  if (id === 'projectsplace') { if (value) save({ projects: value }, 'New projects will be kept there').then((ok) => { if (ok) e.target.reset(); }); };
  if (id === 'shoots') { if (value) save({ add_shoots: value }, 'Added').then((ok) => { if (ok) e.target.reset(); }); };
  if (id === 'link') save({ link: value }, value ? 'Linked' : 'Unlinked');
});

watch();
