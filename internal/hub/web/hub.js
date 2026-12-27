import { aiPage } from './ai.js';
import { icon, logo, px } from './art.js';
import { AIS, asking, connectPage } from './connect.js';
import { tryKit } from './kit.js';
import { hireHint, hireItem, hirePage, hireRows, mayHire } from './hire.js';
import { interviewActions, interviewPage } from './interview.js';
import { openApps } from './open-apps.js';
import { draw, esc, visit } from './page.js';
import { copy, play, pluginsPage } from './plugins.js';
import { answer, made, practising } from './practice.js';
import { projectActions, projectsPage } from './projects.js';
import { SECTIONS, appSection, sectionActions, sectionOf, sectionPage, sectionsDrawn } from './sections.js';
import { emptyPanel, shootPanel } from './shoot.js';
import { showMe } from './show-me.js';
import { statusBar } from './status.js';
import { updateActions, updateRow, updateTile, updatingPage } from './update.js';

const el = document.getElementById('hub');
const ui = { page: 'home', picked: null, shoot: null, note: '', busy: false,
  tab: 'added', plug: null, step: 0, want: '', forApp: 'multicam', copied: false, answer: '', problem: null, tried: null, plays: 0, setPin: false, way: localStorage.getItem('way') || '', more: false,
  set: 'machine', kind: 'claude', addAI: false, adding: false, firstAI: null, models: {}, making: null, said: '',
  newKey: null, which: 'claude', how: 'desktop', connecting: false, keys: false };
let plugins = null;
let projects = null; // the running orders on this machine
let interview = null; // the one there is now, if any
let ai = null; // the AIs, without their keys
let connector = null; // the AIs that may use the suite, without their keys
let here = null; // the hub that served this page
let other = null; // the linked machine, or { error }
let lost = false;

// ---- Talking to the hub

async function call(path, send, signal) {
  if (practising) return answer(path, send);
  let res;
  try {
    res = await fetch(path, send && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(send), signal });
  } catch {
    throw Object.assign(new Error('The hub isn’t answering.'), { lost: true });
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw Object.assign(new Error(data.error || 'Something went wrong. Try again.'), { needsPin: data.needs_pin });
  return data;
}

async function refresh() {
  try {
    const now = await call('/api/state');
    if (here && here.version !== now.version) { location.reload(); return; } // Studio was updated, and this page with it
    here = now;
    lost = false;
    if (ui.page === 'projects') projects = await call('/api/projects').catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; });
    if (ui.page === 'interview') interview = await call('/api/interview').catch((e) => { if (e.needsPin || e.lost) throw e; return { error: e.message }; });
    if (ui.page === 'plugins') plugins = await call('/api/plugins');
    if (ui.page === 'plugins' || ui.page === 'settings') ai = await call('/api/ai').catch((e) => { if (e.needsPin) throw e; return { error: e.message }; });
    if (ui.page === 'settings' && ui.set === 'ai') connector = await call('/api/connector').catch((e) => { if (e.needsPin) throw e; return { error: e.message }; });
    other = here.linked ? await call('/api/state?machine=other').catch((e) => ({ error: e.message })) : null;
  } catch (e) {
    if (e.needsPin) { here = null; askPin(); return; }
    if (here && e.lost) lost = true;
    else { here = null; el.innerHTML = `<main class="main"><h1 class="j" style="font-size:38px">GORILLAGEAR Studio</h1><p>${esc(e.message)}</p></main>`; return; }
  }
  ui.way ||= here.here ? 'prompter' : 'remote'; // the prompter's own screen on the machine itself, and what runs it from anywhere else
  showMe.offer(here);
  show();
  if (ui.page === 'projects') projectPages.looked();
}

// The only thing a device sees before it signs in.
function askPin(problem = '') {
  if (document.getElementById('pin') && !problem) return;
  draw(el, `<main class="main" id="signin" style="align-items:center;justify-content:center"><form data-ask="pin" class="panel" style="padding:32px;display:flex;flex-direction:column;gap:20px;width:100%;max-width:380px"><div class="brand">${logo}<span class="j">Studio</span></div><label for="pin"><span class="j" style="font-size:32px">Enter the PIN.</span><br><span class="m">It’s in the hub’s Settings, on the machine itself.</span></label><input class="field" id="pin" inputmode="numeric" autocomplete="off" maxlength="8" style="font-size:24px;letter-spacing:.2em"><p role="alert" style="color:var(--error-text);min-height:1.45em">${esc(problem)}</p><button class="b p">Go in</button></form></main>`);
  document.getElementById('pin').focus();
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

let noteTimer;
function say(text, undo = null) {
  clearTimeout(noteTimer);
  ui.note = text;
  ui.undo = undo; // what puts it back, if anything does
  noteTimer = setTimeout(() => { ui.note = ''; ui.undo = null; show(); }, undo ? 9000 : 5000);
  show();
}

// ---- Working out what to show

const group = (kind) => (kind === 'pi' ? 'pi' : 'computer');

function machines() {
  const list = [{ ...here.machine, apps: here.apps, shoots: here.shoots, here: here.here, own: true, status: here.status, canFull: here.here }];
  if (other?.machine) list.push({ ...other.machine, apps: other.apps, shoots: other.shoots, linked: true, status: other.status, canFull: here.here });
  const alike = list.length > 1 && group(list[0].kind) === group(list[1].kind);
  for (const m of list) m.label = alike ? m.name : m.kind === 'pi' ? 'Raspberry Pi' : 'Computer';
  return list.sort((a, b) => (b.kind === 'pi') - (a.kind === 'pi'));
}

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

function home(list) {
  const shoots = allShoots(list);
  const shoot = shoots.find((s) => s.key === ui.shoot) || shoots.find((s) => s.status === 'working') || shoots[0];
  const panel = shoot
    ? shootPanel({ shoot, all: shoots, status: statusOf(shoot, list), owner: owner(shoot, list), canOpen: shoot.on.here && here.folders, hint: mayHire(here, list) ? hireHint(here, shoot, statusOf(shoot, list)) : '' })
    : emptyPanel(list.some((m) => m.own ? here.looking : other.looking), here.here);
  const m = list[ui.picked];
  return `<div class="home">${panel}${openApps({ machines: list, picked: ui.picked, doing, here })}</div>`;
}

function switcher(list) {
  if (list.length < 2) return '';
  return `<div class="seg two-up" role="group" aria-label="Machine"><span class="thumb" style="transform:translateX(${ui.picked * 100}%)" aria-hidden="true"></span>${list.map((m, i) => `<button data-do="machine" data-to="${i}" aria-pressed="${i === ui.picked}">${icon[group(m.kind)]}<span>${esc(m.label)}</span></button>`).join('')}</div>`;
}

const heading = (title, text, side = '') => `<div style="display:flex;flex-wrap:wrap;align-items:flex-end;justify-content:space-between;gap:14px"><div class="titled">${px('settings', 4)}<div style="display:flex;flex-direction:column;gap:6px"><h1 class="j" style="font-size:38px">${title}</h1><p class="m">${text}</p></div></div>${side}</div>`;

const web = (url) => (/^https:\/\//.test(url || '') ? url : '');

// What is on each machine. Opening them is on Home, and only there.
function apps(list) {
  const m = list[ui.picked];
  const place = m.kind === 'pi' ? 'the Pi' : 'this computer';
  const rows = m.apps.map((a) => {
    const meta = a.installed ? [a.version, a.busy.includes('recording') ? 'Recording' : a.busy.includes('prompting') ? 'Prompting' : a.running ? 'Open' : ''].filter(Boolean).join(' · ') || 'Installed'
      : a.available ? `Not on ${m.here || m.kind === 'pi' ? place : 'that computer'} yet` : `Not out for ${m.kind === 'pi' ? 'the Pi' : m.kind === 'mac' ? 'Mac' : m.kind === 'windows' ? 'Windows' : 'this system'} yet`;
    return row(esc(a.name), esc(a.what || ''), `<span class="m">${esc(meta)}</span>${!a.installed && web(a.repo) ? `<a class="b" href="${esc(web(a.repo))}" target="_blank" rel="noopener noreferrer">See it on GitHub</a>` : ''}`);
  }).join('');
  return `${switcher(list) && `<div>${switcher(list)}</div>`}<div class="panel" style="padding:7px 0">${rows}</div><p class="m" style="font-size:14px">Open them from Home. Each works on its own, and they link up when they’re together.</p>`;
}

const row = (title, text, control) => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600">${title}</p><p class="m" style="font-size:14px">${text}</p></div>${control}</div>`;
const ask = (id, label, value, hint, button) => `<form class="ask" data-ask="${id}"><input class="field" id="${id}" aria-label="${label}" value="${esc(value)}" placeholder="${hint}" autocomplete="off" spellcheck="false"><button class="b">${button}</button></form>`;

function pinRows(p) {
  const asking = ui.setPin || p.broken;
  const text = p.broken ? 'Its file is missing or damaged, so no other device can get in. Set a PIN to put that right.'
    : !p.chosen ? 'Choose whether other devices need one to use this machine.'
      : p.on ? `It’s ${esc(p.pin)}. Each device enters it once. Your apps still use their own PINs for now.` : 'Worth it on Wi-Fi you share, or on a machine you hire out.';
  const control = asking ? ask('newpin', 'New PIN', '', '4 to 8 numbers', 'Set')
    : !p.chosen ? '<div style="display:flex;gap:8px"><button class="b" data-do="pinoff">No PIN</button><button class="b" data-do="newpin">Set a PIN</button></div>'
      : `<div style="display:flex;gap:8px">${p.on ? '<button class="b q" data-do="newpin">Change it</button>' : ''}<button class="sw" data-do="pinon" aria-pressed="${p.on}" aria-label="PIN"><span class="track"></span><span class="swt">${p.on ? 'On' : 'Off'}</span></button></div>`;
  const devices = p.on ? p.devices.map((d) => row(esc(d.name), `Last used ${new Date(d.seen).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}`, `<button class="b q" data-do="signout" data-id="${esc(d.id)}">Sign it out</button>`)).join('') : '';
  return row('PIN', text, control) + devices;
}

// The year in Premiere's name. The list runs to next year, and keeps a later
// one that is already saved.
function premiere() {
  const last = Math.max(new Date().getFullYear() + 1, here.premiere);
  const years = Array.from({ length: last - 2020 + 1 }, (_, i) => last - i);
  return `<select class="field pick-one" id="premiere" aria-label="Which Premiere do you edit with?"><option value="0"${here.premiere ? '' : ' selected'}>Not sure</option>${years.map((y) => `<option value="${y}"${y === here.premiere ? ' selected' : ''}>${y}</option>`).join('')}</select>`;
}

function settings(list) {
  const tab = (id, name) => `<button class="b" data-do="settab" data-to="${id}" aria-pressed="${ui.set === id}">${name}</button>`;
  const tabs = `<div class="seg" style="align-self:flex-start" role="group" aria-label="Show">${tab('machine', 'This machine')}${tab('apps', 'Apps')}${tab('ai', 'AI')}${tab('about', 'About')}</div>`;
  if (ui.set === 'ai') return heading('Settings', 'AI is optional. Everything works by hand without it.') + tabs + connectPage(connector, ui)
    + `<div style="display:flex;flex-direction:column;gap:10px;align-items:flex-start;margin-top:10px"><h2 style="font-size:21px">Jobs that run on their own</h2><p class="m" style="max-width:720px">Some features work with no chat open, such as tidying your takes while the machine finishes a shoot. They need a key for an AI, or a local one. Most people can leave this.</p><button class="b" data-do="keys" aria-expanded="${ui.keys}">${ui.keys ? 'Hide it' : 'Set up keys and local AI'}</button></div>`
    + (!ui.keys ? '' : ai?.error ? `<p>${esc(ai.error)}</p>` : aiPage(ai, ui));
  if (ui.set === 'apps') return heading('Settings', 'What’s on each machine, and which version.') + tabs + apps(list);
  if (ui.set === 'about') return heading('Settings', 'What Studio is, and who makes it.') + tabs + `<div class="panel" style="padding:7px 0">${row(`GORILLAGEAR Studio ${esc(here.version)}`, 'Free and open source. Made by GORILLAGEAR, built with Claude.', '<a class="b" href="https://github.com/sleeypyshoes/gorillagear-studio" target="_blank" rel="noopener">See it on GitHub</a>')}${hireRows(here, row)}</div>`;
  const s = here.settings;
  const themes = ['midnight', 'purple', 'dark', 'blue', 'light'];
  const machine = s ? s.folders.map((f) => row(esc(f.path), f.there ? 'Your shoots are kept here.' : 'Not there right now. Is the drive plugged in?', `<button class="b q" data-do="forget" data-path="${esc(f.path)}">Take off the list</button>`)).join('')
    + row(s.folders.length ? 'Another shoots folder' : 'Shoots', 'A folder your shoots are kept in.', ask('shoots', 'Shoots folder', '', here.machine.kind === 'windows' ? 'D:\\Shoots' : '~/Videos/Shoots', 'Add'))
    + row('Use from other devices', `Open the hub in a browser on your phone, tablet or laptop, at ${esc(here.machine.name)}.local:${esc(location.port || 80)}`, `<button class="sw" data-do="net" aria-pressed="${here.open_to_network}" aria-label="Use from other devices"><span class="track"></span><span class="swt">${here.open_to_network ? 'On' : 'Off'}</span></button>`)
    + pinRows(s.pin)
    + row(here.machine.kind === 'pi' ? 'Your computer' : 'Your Raspberry Pi', other?.error ? esc(other.error) : other ? `Linked to ${esc(other.machine.name)}.` : 'Link it to see both machines here.', ask('link', 'Address of the other machine', s.link?.replace('http://', ''), here.machine.kind === 'pi' ? '192.168.1.20' : 'autocue.local', 'Link'))
    + (other?.error?.includes('wants its PIN') ? row('The other machine’s PIN', 'You’ll find it in Settings there.', ask('linkpin', 'The other machine’s PIN', '', 'PIN', 'Sign in')) : '') : '';
  return heading('Settings', s ? 'For Studio on this machine.' : 'Folders and connections are set on the machine itself.') + tabs + `<div class="panel" style="padding:7px 0">${updateRow(here, row)}${machine}${row('Which Premiere do you edit with?', 'On the computer you edit on. Your edits are then made to open in it.', premiere())}${row('Colours', 'The same in every app that follows them.', `<div class="seg" role="group" aria-label="Colours">${themes.map((t) => `<button class="b" data-do="theme" data-to="${t}" aria-pressed="${here.theme === t}">${t[0].toUpperCase() + t.slice(1)}</button>`).join('')}</div>`)}</div>`;
}

function show() {
  if (!here) return;
  const list = machines();
  if (ui.picked === null || ui.picked >= list.length) ui.picked = list.findIndex((m) => m.own);
  const updating = updatingPage(here, lost);
  const section = updating ? null : sectionOf(ui.page);
  const own = list.find((m) => m.own);
  const busy = (app, what) => own.apps.some((x) => x.id === app && x.busy.includes(what));
  const item = (id, name, drawing, live = '') => `<button class="ri${live ? ' live' : ''}" data-do="page" data-to="${id}"${ui.page === id ? ' aria-current="page"' : ''}>${drawing}<span>${name}</span>${live ? `<i role="img" aria-label="${live}"></i>` : ''}</button>`;
  const parts = Object.fromEntries(SECTIONS.map((s) => [s.id, item(s.id, s.name, icon[s.icon], busy(s.app, 'recording') && s.id !== 'lights' ? 'Recording' : '')]));
  const pages = { home: item('home', 'Home', icon.home), projects: item('projects', 'Projects', icon.projects), interview: item('interview', 'Interview', icon.interview), plugins: item('plugins', 'Plug-ins', icon.plugins), settings: item('settings', 'Settings', icon.settings) };
  const hire = mayHire(here, list) ? hireItem(here, ui.page) : '';
  const more = ['projects', 'interview', 'lights', 'plugins', 'settings', 'hire'];
  const rail = `<nav class="rail nav" aria-label="Studio">${pages.home}${pages.projects}${pages.interview}<hr>${Object.values(parts).join('')}<hr class="gap">${hire}${pages.plugins}${pages.settings}</nav>`;
  const low = `<nav class="nav low" aria-label="Studio">${pages.home}${parts.prompter}${parts.cameras}${parts.sync}<button class="ri" data-do="more" aria-expanded="${ui.more}"${more.includes(ui.page) ? ' aria-current="page"' : ''}>${icon.more}<span>More</span></button></nav>${ui.more ? `<div class="more nav" id="more">${pages.projects}${pages.interview}${parts.lights}${pages.plugins}${pages.settings}${hire}</div>` : ''}`;
  const link = lost ? ['var(--error-text)', 'Hub not answering'] : other?.machine ? ['var(--ok)', `${other.machine.kind === 'pi' ? 'Pi' : other.machine.name} connected`] : other ? ['var(--warn)', 'Other machine not answering'] : null;
  el.dataset.ggTheme = here.theme;
  showMe.check();
  const { strip, card } = showMe.html(ui);
  const tools = `${link ? `<span class="m link" title="${esc(link[1])}" style="display:flex;align-items:center;gap:9px;font-size:14px"><span style="width:9px;height:9px;border-radius:50%;background:${link[0]}"></span><span class="link-name">${esc(link[1])}</span></span>` : ''}${showMe.button()}${here.here && !here.windows ? '' : `<button class="b q fs" data-do="full" style="width:48px;padding:0">${icon.full}</button>`}`;
  el.classList.toggle('in-section', !!section);
  draw(el, `${rail}<div class="stage" id="stage"><header class="top" style="flex:none"${section ? ' hidden' : ''}><div class="brand">${logo}<span class="j">Studio</span></div>${statusBar(list[0].status)}<div class="tools">${tools}</div></header>
<main class="main" id="${section ? 'section' : ui.page}">${asking(here, other)}${updating || (section ? sectionPage(section, ui, here) : ui.page === 'home' ? updateTile(here, ui) + home(list) : ui.page === 'projects' ? projectsPage({ data: projects, ui, here, linked: other?.machine }) : ui.page === 'interview' ? interviewPage({ data: interview, ui, here }) : ui.page === 'plugins' ? pluginsPage(plugins, ui, ai, here.here) : ui.page === 'hire' ? hirePage() : settings(list))}</main><div id="frames"${section ? '' : ' hidden'}></div>
<div class="notes" aria-live="polite">${ui.note ? `<div class="note">${ui.undo ? `<span>${esc(ui.note)}</span><button class="b" data-do="undo">Undo</button>` : esc(ui.note)}</div>` : ''}</div>${strip}</div>${low}${card}`);
  if (!updating) sectionsDrawn(ui, here, { call, show });
  tryKit(document.getElementById('trykit'), ui.tried, call);
  nameFull();
  showMe.drawn(el, ui);
}

// ---- Doing things

async function openApp(id, mode, view = '') {
  const m = machines()[ui.picked];
  const app = m.apps.find((a) => a.id === id);
  // A browser only allows a new tab during the press itself.
  const tab = here.here || practising ? null : window.open('', '_blank');
  if (!practising && !app.running) say(`Starting ${app.name}`);
  try {
    const { url } = await call(`/api/apps/${encodeURIComponent(id)}/open`, { mode, view, machine: m.own ? 'this' : 'other' });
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
    else { ui.tried = t; if (ui.page === 'plugins' && ui.step === 2) ui.step = 3; else say(`${t.plugin.name} is ready to try`); }
  } catch (e) {
    say(job.stop.signal.aborted ? 'Stopped' : e.message);
  }
  clearInterval(clock);
  ui.making = null;
  show();
}

const projectPages = projectActions({ ui, call, refresh, show, say, data: () => projects, apps: () => here?.apps || [],
  openCameras: (go) => { does.page({ to: 'cameras' }); ui.go = go; show(); },
  openPrompter: () => { ui.way = here.here ? 'prompter' : 'remote'; return does.page({ to: 'prompter' }); } });

const interviewPages = interviewActions({ ui, call, refresh, show, say, copy, data: () => interview });

const does = {
  ...interviewPages.does,
  ...projectPages.does,
  ...updateActions({ ui, call, refresh, say, show }),
  undo: () => { const undo = ui.undo; ui.note = ''; ui.undo = null; return undo?.(); },
  settab: (d) => { ui.set = d.to; show(); refresh(); },
  toapps: () => { ui.page = 'settings'; ui.set = 'apps'; show(); scrollTo(0, 0); },
  toai: () => { ui.page = 'settings'; ui.set = 'ai'; ui.keys = true; show(); refresh(); scrollTo(0, 0); },
  keys: () => { ui.keys = !ui.keys; show(); },
  connecting: () => { ui.connecting = !ui.connecting; show(); },
  which: (d) => { ui.which = d.to; show(); },
  how: (d) => { ui.how = d.to; show(); },
  keydone: () => { ui.newKey = null; show(); },
  copytext: async (d) => say(await copy(d.text) ? 'Copied' : 'This browser won’t copy. Select it and copy it yourself'),
  connector: (d) => change('/api/connector/switch', { on: d.on === 'true' }),
  premiere: (d) => change('/api/connector/switch', { premiere: d.on === 'true' }),
  away: (d) => change('/api/connector/switch', { away: d.on === 'true' }),
  unconnect: (d) => { if (confirm('Remove this connection? Its key stops working straight away.')) return change(`/api/connector/ais/${d.id}/remove`, {}); },
  reply: async (d) => {
    try {
      await call(`/api/requests/${d.id}`, { yes: d.yes === 'true', machine: d.on });
      say(d.yes === 'true' ? 'Done' : 'Told it no');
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
  page: (d) => { ui.more = false; ui.go = ''; if (practising && sectionOf(d.to)) made.opened = d.to; if (d.to === 'projects') projectPages.start(); ui.page = d.to; ui.step = 0; show(); refresh(); scrollTo(0, 0); },
  machine: (d) => { ui.picked = Number(d.to); show(); },
  open: (d) => openApp(d.app, d.mode, d.view),
  shoot: (d) => call(`/api/shoots/${d.key}/open`, { what: d.what }).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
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
  hire: () => { const on = !here.hire; return save({ hire: on }).then((ok) => { if (ok && !on && ui.page === 'home') say('Hire links are off. They’re in Settings, About.', () => save({ hire: true })); }); },
  forget: (d) => save({ remove_shoots: d.path }, 'Taken off the list. The folder itself is still there'),
  pinon: () => { if (here.settings.pin.pin) return change('/api/pin', { on: !here.settings.pin.on }); ui.setPin = true; show(); },
  pinoff: () => change('/api/pin', { on: false }),
  newpin: () => { ui.setPin = true; show(); },
  signout: (d) => change(`/api/devices/${d.id}/remove`, {}),
  net: () => save({ open_to_network: !here.open_to_network }),
  ...showMe.does(ui, () => show()),
  full: () => {
    // Opened full screen, or with F11, it is the window that is: asking for a size brings it back, as nothing else here can.
    if (windowIsFull()) { const [w, h] = lastSize(); resizeTo(w, h); setTimeout(() => { stuck = windowIsFull(); nameFull(); }, 1500); return; }
    (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => say('This browser can’t do full screen here.'));
  },
};

// The button's name follows what the window is, and it goes where there is no way out (a kiosk).
let stuck = false;
function nameFull() {
  const on = !!document.fullscreenElement || windowIsFull(), name = on ? 'Exit full screen' : 'Full screen';
  for (const b of document.querySelectorAll('[data-do=full]')) {
    b.title = name;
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
let pressed = null, waiting = null;
el.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-do]');
  if (!b) return;
  const d = { ...b.dataset }, what = JSON.stringify(d); // the page may have changed by then
  if (ui.busy) { if (what !== pressed) waiting = { d, what, at: Date.now() }; return; }
  ui.busy = true;
  try {
    for (let next = { d, what }; next; next = waiting && Date.now() - waiting.at < 3000 ? waiting : null) {
      waiting = null;
      pressed = next.what;
      await does[next.d.do](next.d);
    }
  } finally { ui.busy = false; waiting = null; }
});
el.addEventListener('change', (e) => {
  const { value, dataset: d } = e.target;
  projectPages.changed(e.target);
  if (e.target.id === 'pickshoot') { ui.shoot = value; show(); }
  if (e.target.id === 'premiere') save({ premiere: Number(value) });
  if (d.can) change(`/api/connector/ais/${d.can}/can`, { can: value });
  if (d.feature) change(`/api/ai/features/${d.feature}`, { uses: value });
  if (d.model) change(`/api/ai/providers/${d.model}/models`, { [d.which]: value });
});
// The list of models is only fetched when someone goes to change one.
el.addEventListener('focusin', async ({ target: { dataset: d } }) => {
  if (!d.model || ui.models[d.model]) return;
  try { ui.models[d.model] = (await call(`/api/ai/providers/${d.model}/test`, {})).models; show(); } catch (e) { say(e.message); }
});
el.addEventListener('input', (e) => { if (e.target.dataset.keep) { ui[e.target.dataset.keep] = e.target.value; ui.copied = false; } });
el.addEventListener('load', (e) => { if (e.target.id === 'tryframe' && ui.tried) play(e.target, ui.tried.play); }, true);
el.addEventListener('submit', (e) => {
  e.preventDefault();
  const id = e.target.dataset.ask;
  if (id === 'ai') { addAI(e.target); return; }
  if (id === 'connect') { connect(e.target); return; }
  if (projectPages.sent(id, e.target) || interviewPages.sent(id, e.target)) return;
  const value = e.target.elements[id].value.trim();
  if (id === 'pin') {
    call('/api/login', { pin: value }).then(refresh, (err) => { e.target.reset(); askPin(err.message); });
    return;
  }
  if (id.startsWith('sound-') && value) change(`/api/ai/sound/${id.slice(6)}`, { key: value, region: e.target.elements[`region-${id.slice(6)}`]?.value || '' });
  if (id === 'newpin') change('/api/pin', { pin: value, on: true });
  if (id === 'linkpin') save({ link: here.settings.link, link_pin: value }, 'Linked');
  if (id === 'shoots') { if (value) save({ add_shoots: value }, 'Added').then((ok) => { if (ok) e.target.reset(); }); };
  if (id === 'link') save({ link: value }, value ? 'Linked' : 'Unlinked');
});

watch();
