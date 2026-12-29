// The practice of Show me how. The page is the real one, but everything it would ask the hub is answered here,
// from a made-up shoot in this page's memory. Nothing is sent to the hub, so nothing real can change.
const asked = new URLSearchParams(location.search).get('practice');
export const practising = asked !== null;
const themes = ['midnight', 'purple', 'dark', 'blue', 'light'];
export const practiceAddress = (theme) => `/?practice=${encodeURIComponent(theme)}`;

const MINUTE = 60e3;
const LENGTH = 9000; // how long the rest of the made-up edit takes
const refuse = () => { throw new Error('Not in the practice. Leave it first.'); };

const feature = (app, app_name, id, name) => ({ app, app_name, id, name, on: true });
const app = (id, name, what) => ({ id, name, what, version: '', installed: true, running: true, available: true, has_page: true, fullscreen: true, busy: [] });
// A made-up video, part filmed, with one recording that could be sorted.
const DAY = 1440 * MINUTE;
const dayOf = (ts) => { const d = new Date(ts); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
const recorded = (id, name, ago, takes) => ({ id, key: id, name, started: Date.now() - ago * DAY, day: dayOf(Date.now() - ago * DAY), takes, cameras: 3, status: 'ready', has_edit: true, here: true });
const part = (id, name, kind, recordings = [], day = '') => ({ id, name, kind, day, recordings });
const practiceProjects = () => ({
  folders: [],
  projects: [{ id: 'practice', name: 'Bike review', at: 0, parts: [part('a', 'Intro', 'camera', [recorded('r1', 'Intro', 3, 2)]), part('b', 'First ride', 'freestyle', [], dayOf(Date.now() - DAY)), part('c', 'Verdict', 'camera')] }],
  loose: [{ ...recorded('r2', 'Untitled', 1, 4), older: false, guess: { project: 'practice', part: 'b', why: 'day' } }],
});

const fresh = () => ({
  since: Date.now(), opened: '', looked: '',
  theme: themes.includes(asked) ? asked : 'midnight', premiere: 0, sound: '', open: false,
  folders: [{ path: 'Practice shoots', there: true }],
  pin: { on: false, chosen: true, pin: '' },
  features: [feature('piprompter', 'PiPrompter', 'captions', 'Live captions'), feature('multicam', 'Multicam', 'switching', 'Live switching'), feature('multicam', 'Multicam', 'monitoring', 'Monitoring tools')],
  projects: practiceProjects(), filming: null, ids: 1,
  plugins: [{ id: 'practice.clock', name: 'Take clock', what: 'A big clock with how long this take has been running', type: 'panel', for: ['multicam'], uses: {}, wants: ['Know when a take starts and stops'], on: false }],
});
export let made = fresh();
export const startAgain = () => { made = fresh(); };
/** How far the made-up edit has got, from 0 to 1. */
export const finished = () => Math.min(1, (Date.now() - made.since) / LENGTH);

function shoot() {
  const start = made.since - 48 * MINUTE, part = finished(), done = part === 1;
  const take = (id, from, to, order) => ({ id, start: start + from * MINUTE, end: start + to * MINUTE, cameras: ['wide', 'close', 'top'],
    cuts: order.map((camera, i) => ({ camera, at: start + (from + (to - from) * i / order.length) * MINUTE })) });
  const step = (step, state, progress) => ({ step, state, ...(progress === undefined ? {} : { progress }) });
  return { key: 'practice', id: 'practice', name: 'Practice shoot', started: start, status: done ? 'ready' : 'working', machine: 'your-computer', changed: made.since, updated: true, moving: true, has_edit: done,
    steps: [step('ingest', 'done'), step('clean', 'done'), step('conform', 'done'), ...(done ? [step('sync', 'done'), step('deliver', 'done')] : [step('sync', 'running', 0.3 + 0.7 * part), step('deliver', 'waiting')])],
    notes: [], devices: [['wide', 'camera', 'Wide'], ['close', 'camera', 'Close'], ['top', 'camera', 'Top'], ['mic', 'recorder', 'Mic']].map(([id, kind, name]) => ({ id, kind, name })),
    takes: [take('1', 0, 7, ['wide', 'close', 'top', 'wide']), take('2', 9, 12, ['close', 'wide']), take('3', 15, 21, ['wide', 'top', 'close'])] };
}

// One battery and a full signal, so the top of the page looks as it does on a Pi.
const status = { batteries: [{ name: 'V-lock', percent: 82, charging: false, minutes_left: 390 }], wifi: { connected: true, band: '5', signal: 88, bars: 4 }, space: { free: 412e9, total: 1000e9 } };

const state = () => ({ machine: { name: 'your-computer', kind: 'computer' }, here: true, windows: true, folders: true, linked: false, looking: true, version: 'practice',
  apps: [{ ...app('piprompter', 'PiPrompter', 'A teleprompter that follows your voice'), remote: '/remote' }, app('multicam', 'Multicam', 'See, record and switch all your cameras'), app('anysync', 'AnySync', 'Lines up your footage and sound')],
  shoots: [shoot()], status, theme: made.theme, premiere: made.premiere, editors: { sound: made.sound || 'premiere', chosen: made.sound, here: [], all: [['audition', 'Adobe Audition'], ['reaper', 'REAPER'], ['premiere', 'Premiere Pro'], ['resolve', 'DaVinci Resolve']].map(([id, name]) => ({ id, name, steps: '' })) }, open_to_network: made.open, settings: { link: '', folders: made.folders, pin: made.pin } });

function settings(change) {
  if ('theme' in change) made.theme = change.theme;
  if ('premiere' in change) made.premiere = change.premiere;
  if ('sound_editor' in change) made.sound = change.sound_editor;
  if ('open_to_network' in change) made.open = change.open_to_network;
  if ('add_shoots' in change || 'link' in change) refuse();
  if ('remove_shoots' in change) made.folders = made.folders.filter((f) => f.path !== change.remove_shoots);
  return {};
}

// The running order, as the hub keeps it, but in memory.
function runningOrder(path, send) {
  const [, , , id, , at, act] = path.split('/'), { projects, loose } = made.projects;
  const out = (recs) => loose.unshift(...recs.map((r) => ({ ...r, older: false, guess: null })));
  if (path === '/api/projects') {
    if (!send) return structuredClone({ ...made.projects, filming: made.filming, today: dayOf(Date.now()) });
    projects.unshift({ id: `p${made.ids}`, name: send.name, in: send.in || '', at: first(send.in || ''), parts: [] });
    return { id: `p${made.ids++}` };
  }
  if (path.endsWith('/ready')) return {};
  const p = projects.find((x) => x.id === id), i = p.parts.findIndex((x) => x.id === at);
  if (path.endsWith('/parts')) { p.parts.push(part(`n${made.ids}`, send.name, send.kind || 'camera')); return { id: `n${made.ids++}` }; }
  if (at === undefined && path.includes('/edit')) {
    if (path.endsWith('/show')) return {};
    const all = p.parts.flatMap((x) => x.recordings);
    all.forEach((r) => { r.new = false; });
    p.edit = { at: Date.now(), folder: 'Practice shoots', file: `${p.name}.xml` };
    return { gaps: p.parts.filter((x) => !x.recordings.length).map((x) => x.name), without: [], left: [], making: [], missing: 0 };
  }
  if (at === undefined) {
    if (path.endsWith('/remove')) { out(p.parts.flatMap((x) => x.recordings)); projects.splice(projects.indexOf(p), 1); } else p.name = send.name;
  } else if (act === 'remove') { out(p.parts[i].recordings); p.parts.splice(i, 1); } else {
    const { to = i, ...change } = send, [x] = p.parts.splice(i, 1);
    p.parts.splice(to, 0, Object.assign(x, change));
  }
  return {};
}

// Scripts, as the prompter would keep them.
const scriptsNow = () => (made.scripts ||= [['Intro', '# Intro\n\nThis bike cost more than my first car.'], ['Verdict', 'Would I buy it again? Yes. Here is why.']].map(([title, text], at) => ({ title, filename: `${title}.md`, source: 'saved', text, project: '', folder: '', at, edited: Date.now() - at * 864e5 })));
function scripts(path, send) {
  const [at, query] = path.split('?'), ask = new URLSearchParams(query), all = scriptsNow(), s = all.find((x) => x.filename === (send?.filename || ask.get('filename'))), act = at.split('/')[3];
  if (act === 'find') return { found: all.map((x) => ({ filename: x.filename, source: x.source, line: x.text.split('\n').find((l) => l.toLowerCase().includes(ask.get('q').toLowerCase())) })).filter((x) => x.line) };
  if (act === 'words') return { text: s.text };
  if (act === 'read') return {};
  if (act === 'back') { s.text = made.before; return {}; }
  if (act === 'change') { const before = send.text ? 'before' : ''; if (send.text) { made.before = s.text; s.text = send.text; } if (send.name) Object.assign(s, { title: send.name, filename: `${send.name}.md` }); return { ...s, before }; }
  if (act) return refuse();
  if (send) { const it = { title: send.name, filename: `${send.name}.md`, source: 'saved', text: send.text, project: send.project, folder: send.folder, at: -1, edited: Date.now() }; all.unshift(it); return it; }
  return { scripts: all.map(({ text, ...x }) => ({ ...x, words: text.replace(/#/g, '').split(/\s+/).filter(Boolean).length })) };
}
// Looks, as Multicam would.
const looksNow = () => (made.looks ||= [['Warm evening', 3200], ['Daylight', 5600]].map(([name, kelvin], at) => ({ id: name, name, kelvin, lights: 3, project: '', folder: '', at })));
function looks(path, send) {
  const [, , , id, act] = path.split('/'), all = looksNow(), l = all.find((x) => x.id === decodeURIComponent(id || ''));
  if (act === 'use') return {};
  if (l) { if (send.name) l.name = send.name; return send.again ? { undo: 'before' } : {}; }
  if (!send) return { looks: all.map((x) => ({ ...x })) };
  const it = { id: `l${made.ids++}`, name: send.name, kelvin: 4400, lights: 3, project: send.to.kind === 'project' ? send.to.id : '', folder: send.to.kind === 'folder' ? send.to.id : '', at: -made.ids };
  all.push(it);
  return { id: it.id };
}
function moveLooks(what, items, to, before) {
  const all = looksNow(), its = items.map((x) => { const l = all.find((y) => y.id === x.id); if (what === 'move') return l; const it = { ...l, id: `l${made.ids++}`, name: `${l.name} (2)` }; all.push(it); return it; });
  its.forEach((l) => { l.project = to.kind === 'project' ? to.id : ''; l.folder = to.kind === 'folder' ? to.id : ''; });
  const rest = all.filter((l) => !its.includes(l)).sort((a, b) => a.at - b.at), i = rest.findIndex((l) => l.id === before);
  rest.splice(i < 0 ? rest.length : i, 0, ...its);
  rest.forEach((l, k) => { l.at = k; });
  return { made: its.map((l) => ({ kind: 'look', id: l.id })) };
}
function moveScripts(what, items, to, before) {
  const all = scriptsNow(), name = (id) => id.replace('saved/', ''), its = items.map((x) => { const s = all.find((y) => y.filename === name(x.id)); if (what === 'move') return s; const it = { ...s, title: `${s.title} copy`, filename: `${s.title} copy.md` }; all.push(it); return it; });
  its.forEach((s) => { s.project = to.kind === 'project' ? to.id : ''; s.folder = to.kind === 'folder' ? to.id : ''; });
  const rest = all.filter((s) => !its.includes(s)).sort((a, b) => a.at - b.at), i = rest.findIndex((s) => s.filename === name(before));
  rest.splice(i < 0 ? rest.length : i, 0, ...its);
  rest.forEach((s, k) => { s.at = k; });
  return { made: its.map((s) => ({ kind: 'script', id: `saved/${s.filename}` })) };
}

// Folders, and moving and copying between them.
const beside = (to) => [...made.projects.folders, ...made.projects.projects].filter((x) => (x.in || '') === to).sort((a, b) => a.at - b.at);
const first = (to) => Math.min(0, ...beside(to).map((x) => x.at)) - 1;
const listsOf = (key) => { // the recordings of a part, or with '' those in none
  if (!key) return made.projects.loose;
  return made.projects.projects.flatMap((p) => p.parts).find((x) => x.id === key)?.recordings || refuse();
};
function organise(path, send) {
  const { folders, projects } = made.projects, [, , what, id, act] = path.split('/'), f = folders.find((x) => x.id === id);
  const its = (x) => [...projects.filter((p) => p.in === x), ...folders.filter((y) => y.in === x).flatMap((y) => its(y.id))];
  if (path === '/api/folders') { folders.push({ id: `f${made.ids}`, name: send.name, for: send.for, in: send.in || '', at: first(send.in || '') }); return { id: `f${made.ids++}` }; }
  if (what === 'folders' && act === 'about') return { name: f.name, projects: its(id).length, recordings: its(id).flatMap((p) => p.parts).flatMap((x) => x.recordings).length, scripts: [] };
  if (what === 'folders' && act === 'bin') {
    if (send.do === 'restore') { made.gone.get(id)(); return {}; }
    const gone = its(id), was = [...folders];
    gone.forEach((p) => bin({ do: send.do, kind: 'project', id: p.id }));
    for (let more = [id]; more.length;) { const next = folders.filter((x) => more.includes(x.in)).map((x) => x.id); made.projects.folders = folders.filter((x) => !more.includes(x.id)); folders.splice(0, folders.length, ...made.projects.folders); more = next; }
    made.projects.folders = folders;
    (made.gone ||= new Map()).set(id, () => { made.projects.folders = was; gone.forEach((p) => bin({ do: 'restore', kind: 'project', id: p.id })); });
    return { projects: gone.map((p) => p.id) };
  }
  if (what === 'folders') { f.name = send.name; return {}; }
  const { items, to, before } = send, put = [];
  if (items[0].kind === 'script') return moveScripts(what, items, to, before);
  if (items[0].kind === 'look') return moveLooks(what, items, to, before);
  for (const x of items) {
    if (x.kind === 'recording') {
      const from = x.from === undefined ? listsOf('') : listsOf(x.from), all = [made.projects.loose, ...projects.flatMap((p) => p.parts.map((y) => y.recordings))], r = (from.some((y) => y.id === x.id) ? from : all.find((l) => l.some((y) => y.id === x.id))).find((y) => y.id === x.id);
      if (what === 'move') from.splice(from.indexOf(r), 1);
      if (to.kind === 'project' && to.id) refuse();
      if (!all.some((l) => l !== listsOf(to.id) && l.includes(r)) || to.id) listsOf(to.id).push(r);
      put.push({ kind: x.kind, id: x.id, from: to.id });
    } else if (x.kind === 'part') {
      const p = projects.find((y) => y.parts.some((z) => z.id === x.id)), i = p.parts.findIndex((z) => z.id === x.id), home = projects.find((y) => y.id === to.id);
      const it = what === 'move' ? p.parts.splice(i, 1)[0] : { ...p.parts[i], id: `n${made.ids++}`, name: `${p.parts[i].name} copy`, recordings: [] }, j = home.parts.findIndex((z) => z.id === before);
      home.parts.splice(j < 0 ? home.parts.length : j, 0, it);
      put.push({ kind: x.kind, id: it.id });
    } else {
      let it = [...folders, ...projects].find((y) => y.id === x.id);
      if (what === 'copy') {
        if (x.kind === 'folder') refuse();
        it = { ...structuredClone(it), id: `p${made.ids++}`, name: `${it.name} copy` };
        it.parts.forEach((y) => { y.id = `n${made.ids++}`; });
        projects.push(it);
      }
      const all = beside(to.id).filter((y) => y !== it), j = all.findIndex((y) => y.id === before);
      all.splice(j < 0 ? all.length : j, 0, it);
      it.in = to.id;
      all.forEach((y, k) => { y.at = k; });
      put.push({ kind: x.kind, id: it.id });
    }
  }
  return { made: put };
}
function place(id, { project, part: to }) {
  const { projects, loose } = made.projects, homes = [loose, ...projects.flatMap((p) => p.parts.map((x) => x.recordings))];
  const from = homes.find((x) => x.some((r) => r.id === id)), [r] = from.splice(from.findIndex((x) => x.id === id), 1);
  const home = projects.find((p) => p.id === project);
  if (to) home.parts.find((x) => x.id === to).recordings.push({ ...r, new: !!home.edit });
  else loose.push({ guess: null, ...r, older: false });
  return {};
}


// The Archive and the recycle bin: what is in them remembers how to go back.
function bin(send) {
  const { projects, loose } = made.projects, kept = made.kept ||= [];
  const key = (x) => `${x.kind}/${x.id}`, sizes = (recs) => ({ recordings: recs.length, here: recs.length, seconds: recs.length * 240, bytes: recs.length * 3e9, only: 0 });
  if (!send) return { items: kept.map(({ back, ...k }) => k), free: 212e9, total: 512e9, not: [] };
  if (send.do === 'empty') { const n = kept.filter((k) => k.state === 'deleted').length; made.kept = kept.filter((k) => k.state !== 'deleted'); return { deleted: n, freed: 0, left: [], not: [] }; }
  const at = kept.findIndex((k) => key(k) === key(send));
  if (at < 0 && send.do === 'forever') return {};
  if (send.do === 'restore' || send.do === 'forever') { const [k] = kept.splice(at, 1); if (send.do === 'restore') k.back(); return { deleted: 1, freed: 0, left: [], not: [] }; }
  if (at >= 0) { if (send.do) kept[at].state = 'deleted'; return kept[at]; }
  if (send.kind === 'script') {
    const all = scriptsNow(), s = all.find((x) => x.filename === send.id);
    made.scripts = all.filter((x) => x !== s);
    kept.unshift({ kind: 'script', app: 'piprompter', id: send.id, name: s.title, state: send.do === 'delete' ? 'deleted' : 'archived', at: Date.now(), recordings: 0, here: 0, seconds: 0, bytes: 0, only: 0, back: () => scriptsNow().push(s) });
    return { back: { kind: 'script', app: 'piprompter', id: send.id } };
  }
  if (send.kind === 'look') {
    const l = looksNow().find((x) => x.id === send.id), said = { kind: 'look', app: 'multicam', id: send.id };
    made.looks = made.looks.filter((x) => x !== l);
    kept.unshift({ ...said, name: l.name, state: send.do === 'delete' ? 'deleted' : 'archived', at: Date.now(), recordings: 0, here: 0, seconds: 0, bytes: 0, only: 0, back: () => looksNow().push(l) });
    return { back: said };
  }
  const homes = send.kind === 'project' ? [projects] : send.kind === 'part' ? projects.map((p) => p.parts) : [loose, ...projects.flatMap((p) => p.parts.map((x) => x.recordings))];
  const home = homes.find((h) => h.some((x) => x.id === send.id)), i = home.findIndex((x) => x.id === send.id), it = home[i];
  const recs = send.kind === 'project' ? it.parts.flatMap((x) => x.recordings) : send.kind === 'part' ? it.recordings : [it];
  if (!send.do) return { name: it.name, scripts: [], ...sizes(recs) };
  home.splice(i, 1);
  kept.unshift({ kind: send.kind, app: '', id: send.id, name: it.name, state: send.do === 'delete' ? 'deleted' : 'archived', at: Date.now(), ...sizes(recs), back: () => home.splice(i, 0, it) });
  return { back: { kind: send.kind, app: '', id: send.id } };
}

/** Answers what the page would have asked the hub. Anything not listed is refused. */
export async function answer(path, send) {
  const [, , what, id, act] = path.split('/');
  if (path.split('?')[0] === '/api/state') return state();
  if (what === 'projects') return runningOrder(path, send);
  if (what === 'bin') return bin(send);
  if (path === '/api/filming') { made.filming = send.part ? send : null; return {}; }
  if (what === 'scripts') return scripts(path, send);
  if (what === 'looks') return looks(path, send);
  if (path === '/api/scenes') return { scenes: ['Desk', 'Bike stand'].map((name) => ({ id: name, name, project: 'Bike review', picture: '', saved: 0 })), looks: looksNow().map(({ id: l, name }) => ({ id: l, name, project: '' })) };
  if (['folders', 'move', 'copy'].includes(what)) return organise(path, send);
  if (what === 'recordings') return act === 'play' ? {} : act === 'films' ? { films: [] } : place(id, send);
  if (what === 'play') return {};
  if (path === '/api/plugins') return { features: made.features.map((f) => ({ ...f })), plugins: made.plugins.map((p) => ({ ...p })), examples: [] };
  if (path === '/api/ai') return { error: 'This is where you’d add your own AI. Leave the practice first.' };
  if (path === '/api/connector') return { error: 'This is where you’d connect the AI you already use. Leave the practice first.' };
  if (path === '/api/interview' || path === '/api/podcast') return { error: 'This is where you’d record a podcast, or invite a guest by a link. Leave the practice first.' };
  if (path === '/api/editor') return { error: 'This is where you’d follow an edit in Premiere, and get its posts ready. Leave the practice first.' };
  if (path === '/api/settings') return settings(send);
  if (what === 'apps' && act === 'open') { made.opened = id; return {}; }
  if (what === 'shoots' && act === 'open') { made.looked = send.what; return {}; }
  if (what === 'plugins' && act === 'switch') { made.plugins.find((p) => p.id === id).on = send.on; return {}; }
  if (what === 'plugins' && act === 'remove') { made.plugins = made.plugins.filter((p) => p.id !== id); return {}; }
  if (what === 'features' && path.endsWith('/switch')) { made.features.find((f) => f.app === id && f.id === act).on = send.on; return {}; }
  return refuse();
}
