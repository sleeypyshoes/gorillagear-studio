// The way to Premiere, with the real program that talks to it and a stand-in for Premiere itself. It proves the plumbing and the question, not that Premiere does as it is told.
//   node internal/hub/premiere.test.mjs <the hub, built> <premiere-pro-mcp, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync, statSync, symlinkSync, writeFileSync, utimesSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { basename, dirname, join, resolve } from 'node:path';
import { gunzipSync, gzipSync } from 'node:zlib';
import vm from 'node:vm';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, server, pictures = join(tmpdir(), 'premiere')] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-premiere-')), port = 8392, home = `http://127.0.0.1:${port}/`;
const elsewhere = mkdtempSync(join(tmpdir(), 'footage-')); // Studio's own folder is no place for footage
const temp = join(dir, 'tmp'), own = join(dir, 'home');
mkdirSync(temp); mkdirSync(own, { mode: 0o700 }); chmodSync(temp, 0o700); mkdirSync(pictures, { recursive: true });
// Two templates in a folder of the test's own, told to the program by standing in for Node.js: one made in After Effects, whose words Premiere can write, and one made in Premiere, whose words have to go in its file
const part = join(dir, 'premiere'), designs = join(dir, 'designs', 'Lower Thirds');
mkdirSync(part); mkdirSync(designs, { recursive: true });
for (const name of ['dist', 'node_modules', 'package.json']) symlinkSync(resolve(server, name), join(part, name));
writeFileSync(join(part, 'node'), `#!/bin/sh\nPREMIERE_STOCK_MOGRT_DIRS='${join(dir, 'designs')}' exec '${process.execPath}' "$@"\n`, { mode: 0o755 });
const { writeZip, readPremiereTitleText } = await import(resolve(server, 'dist/tools/mogrt-bake.js'));
const words = (...list) => Buffer.from(JSON.stringify({ capsuleID: 'one', clientControls: list.map(([label, example]) => ({ type: 6, uiName: { strDB: [{ localeString: 'en_US', str: label }] }, value: { strDB: [{ localeString: 'en_US', str: example }] } })) }));
const zipped = (files) => writeZip(Object.entries(files).map(([name, data]) => ({ name, data: Buffer.from(data) })));
const layer = (said) => { const body = Buffer.from(JSON.stringify({ mTextParam: { mStyleSheet: { mText: said } } }), 'utf16le'), head = Buffer.alloc(8); head.writeUInt32LE(body.length); return `<StartKeyframeValue Encoding="base64" BinaryHash="x">${Buffer.concat([head, body]).toString('base64')}</StartKeyframeValue>`; };
writeFileSync(join(designs, 'Bike Specs.mogrt'), zipped({ 'definition.json': words(['Bike', 'BIKE NAME'], ['Weight', '00 kg']), 'project.aegraphic': 'x' }));
writeFileSync(join(designs, 'Basic Lower Third.mogrt'), zipped({ 'definition.json': words(['TextLayer', 'Name'], ['TextLayer', 'Role']), 'project.prgraphic': zipped({ 'a.prproj': gzipSync(`<a>${layer('Name')}${layer('Role')}</a>`) }) }));
const file = join(dir, 'Lucy.prproj');
writeFileSync(file, 'a project');

// A shoot filmed with PiPrompter: what was said, in its own recording and in a camera's clip
const shoot = join(dir, 'Shoot'), session = join(shoot, 'Misc', 'Session');
mkdirSync(session, { recursive: true });
writeFileSync(join(shoot, 'shoot.json'), '{}');
writeFileSync(join(session, 'sound files.json'), JSON.stringify({ 'run_1.wav': { raw: 'Lucy - Sound 1 Original.wav' } }));
const line = (at, text, more) => JSON.stringify({ master: 'audio_1/run_1.wav', masterAt: at, audioLead: 0, words: text.split(' ').map((w, i) => [w, i * 500, i * 500 + 400]), ...more });
writeFileSync(join(session, 'lines_1.jsonl'), [line(10, 'Hello this is wrong', { rating: 'bad' }), line(20, 'Hello this is right', { rating: 'good' }), line(60, 'And this is the end')].join('\n'));
const wide = join(shoot, 'Footage', 'Wide', 'C0001.MP4'), sound = join(shoot, 'Audio', 'Lucy - Sound 1 Original.wav');

// PiPrompter, as far as listening to a file goes: it hears two words, and counts how often it was asked. With HEARS=<python with autocue> and SPEECH=<a recording> it is the real one
const loose = process.env.SPEECH || join(dir, 'voice.wav'), broken_file = join(dir, 'broken.wav');
if (!process.env.SPEECH) writeFileSync(loose, 'a voice');
writeFileSync(broken_file, 'not a voice');
const ears = join(dir, 'ears.mjs'), asked = join(dir, 'asked.txt');
writeFileSync(ears, `import { appendFileSync } from 'node:fs';
const [flag, what, file] = process.argv.slice(2), say = (v) => console.log(JSON.stringify(v));
appendFileSync(${JSON.stringify(asked)}, [flag, what, file].join(' ') + '\\n');
if (file.endsWith('broken.wav')) { say({ error: 'it has no sound' }); process.exit(1); }
say({ seconds: 60 }); say({ words: [['hello', 1, 1.4, 1], ['there', 1.4, 2, 0.5]] }); say({ at: 10 }); say({ words: [['goodbye', 30, 31, 1]] }); say({ done: true });`);
mkdirSync(join(dir, 'apps'));
const install = (more) => writeFileSync(join(dir, 'apps', 'piprompter.json'), JSON.stringify({ suite: 1, id: 'piprompter', name: 'PiPrompter', kind: 'app', version: '9.0.0', api: 1, runs_on: ['pi', 'windows', 'mac'], launch: process.env.HEARS ? [process.env.HEARS] : [process.execPath, ears], ...more }));
install({ provides: ['an older shape'] });

// Premiere, as far as these few questions go
const TICKS = 254016000000, FRAME = TICKS / 25;
let ids = 0;
const time = (t) => ({ ticks: String(Math.round(t)), seconds: t / TICKS });
const list = (from, count) => new Proxy({}, { get: (_, k) => (k === count ? from().length : from()[k]), has: (_, k) => k in from() });
const clip = (track, path, start, end, inside) => {
  const c = { nodeId: `n${++ids}`, name: path.split('/').pop(), a: start, b: end, inside, path, level: 0.177827941, mediaType: 'x',
    get start() { return time(c.a); }, set start(t) { c.a = Number(t.ticks ?? t); }, get end() { return time(c.b); }, set end(t) { c.b = Number(t.ticks ?? t); }, get duration() { return time(c.b - c.a); }, get inPoint() { return time(c.inside); }, set inPoint(t) { c.inside = Number(t.ticks ?? t); }, get outPoint() { return time(c.inside + c.b - c.a); }, set outPoint(t) {},
    getSpeed: () => 1, isSpeedReversed: () => 0, isAdjustmentLayer: () => false, isSelected: () => false, setSelected() {}, mates: null, getLinkedItems: () => (c.mates ? list(() => c.mates, 'numItems') : null), disabled: false,
    projectItem: { nodeId: `p-${path}`, name: path, getMediaPath: () => path, isOffline: () => false },
    remove() { track.all.splice(track.all.indexOf(c), 1); }, move(by) { c.a += Number(by.ticks); c.b += Number(by.ticks); } };
  const volume = { displayName: 'Volume', matchName: 'Internal Volume Stereo', properties: { numItems: 1, 0: { displayName: 'Level', isTimeVarying: () => false, getValue: () => c.level, setValue: (v) => { c.level = v; return true; } } } };
  c.components = { numItems: 1, 0: volume };
  return c;
};
const mgt = (c) => { c.words ??= ['BIKE NAME', '00 kg'].map((said) => JSON.stringify({ textEditValue: said })); return { properties: { numItems: 2, ...c.words.map((_, i) => ({ displayName: `t${i}`, getValue: () => c.words[i], setValue: (v) => { c.words[i] = v; } })) } }; };
const track = (name) => { const t = { name, all: [], changes: [], overwriteClip(item, at) { const from = Number(at.ticks), c = clip(t, item.getMediaPath(), from, from + item.b - item.a, item.a); c.projectItem = item; c.level = 0.177827941; for (const o of [...t.all]) { if (o.a >= c.a && o.b <= c.b) t.all.splice(t.all.indexOf(o), 1); else if (o.a < c.a && o.b > c.a) o.b = c.a; } t.all.push(c); }, muted: false, isMuted: () => t.muted, setMute: (m) => { t.muted = !!m; }, isLocked: () => false, isTargeted: () => true }; t.clips = list(() => t.all, 'numItems'); t.transitions = list(() => t.changes, 'numItems'); return t; };
// A file or a folder in the project's own list
const item = (id, path) => { const film_file = /\.mp4$/i.test(path), frame = (t) => (film_file ? Math.floor(t / FRAME + 1e-6) * FRAME : t), i = { nodeId: id, name: basename(path), type: 1, a: 0, b: 60 * TICKS, isOffline: () => false, getMediaPath: () => path, getInPoint: (kind) => time(kind === 1 && !film_file ? 0 : i.a), getOutPoint: (kind) => time(kind === 1 && !film_file ? 0 : i.b), setInPoint(s) { if (s * TICKS >= i.b) throw new Error('after the end'); i.a = frame(s * TICKS); }, setOutPoint(s) { if (s * TICKS <= i.a) throw new Error('before the start'); i.b = frame(s * TICKS); } }; return i; };
const folder = (id, name) => { const all = []; return { nodeId: id, name, type: 2, all, children: list(() => all, 'numItems') }; };
const main = { numSequences: 0 }, sequences = main;
const captions = [];
let made_so_far = 0;
const add = (name, from, sequences = main) => {
  const s = { name, sequenceID: `id-${made_so_far++}`, zeroPoint: '0', timebase: String(FRAME), frameSizeHorizontal: 1920, frameSizeVertical: 1080, markers: { numMarkers: 0, getFirstMarker: () => null },
    v: [1, 2, 3].map((n) => track(`V${n}`)), s: [1, 2].map((n) => track(`A${n}`)),
    importMGT(p, at, v) { const c = clip(s.v[v], p, Number(at), Number(at) + 10 * TICKS, 0); if (p.includes('Bike')) c.getMGTComponent = () => mgt(c); s.v[v].all.push(c); return c; },
    get end() { return String(Math.max(0, ...[...s.v, ...s.s].flatMap((t) => t.all.map((c) => c.b)))); },
    settings: { videoDisplayFormat: 101, videoFrameRate: time(FRAME), videoFrameWidth: 1920, videoFrameHeight: 1080 }, projectItem: { nodeId: `seq-${sequences.numSequences}-${name}`, name, type: 1 }, getSettings: () => ({ ...s.settings }), setSettings(to) { s.settings = to; s.frameSizeHorizontal = to.videoFrameWidth; s.frameSizeVertical = to.videoFrameHeight; return true; },
    autoReframeSequence(w, h, preset, called) { const n = add(called, s); n.setSettings({ ...n.settings, videoFrameWidth: Math.floor(1080 * w / h) }); return n; }, exportAsFinalCutProXML(to) { writeFileSync(to, `<xmeml>${s.name}</xmeml>`); return true; }, insertAudioTrackAt(at, n) { for (; n--;) s.s.splice(at, 0, track('new')); }, insertVideoTrackAt(at, n) { for (; n--;) s.v.splice(at, 0, track('new')); }, linkSelection() {}, overwriteClip(i, at, v, a) { const both = [s.v[v], s.s[a]]; for (const t of both) t.overwriteClip(i, { ticks: at }); const mates = both.map((t) => t.all.at(-1)); for (const m of mates) m.mates = mates; },
    getCaptionTracks: () => captions.filter(([id]) => id === s.sequenceID), createCaptionTrack(item) { captions.push([s.sequenceID, readFileSync(item.getMediaPath(), 'utf8')]); return true; }, clone: () => { add(`${s.name} Copy`, s); return true; } };
  s.videoTracks = list(() => s.v, 'numTracks'); s.audioTracks = list(() => s.s, 'numTracks');
  for (const kind of ['v', 's']) from?.[kind].forEach((t, i) => t.all.forEach((c) => s[kind][i].all.push(clip(s[kind][i], c.path, c.a, c.b, c.inside))));
  sequences[sequences.numSequences++] = s;
  return s;
};
const bin = [], first = add('Main edit');
const film = (s) => { s.v[0].all.push(clip(s.v[0], wide, 0, 90 * TICKS, 0)); s.s[0].all.push(clip(s.s[0], wide, 0, 90 * TICKS, 0)); s.s[1].all.push(clip(s.s[1], sound, 5 * TICKS, 85 * TICKS, 0)); };
film(first); film(add('Main edit')); // two can share a name
const app = { version: '27.0.0', enableQE() {}, project: { name: 'Lucy.prproj', path: file, documentID: 'd', sequences, activeSequence: first,
  openSequence(id) { this.activeSequence = Object.values(sequences).find((s) => s.sequenceID === id); return true; },
  rootItem: { children: list(() => bin, 'numItems'), createBin(name) { bin.push(folder(`b${bin.length}`, name)); return bin.at(-1); } },
  deleteSequence(s) { const all = Array.from({ length: sequences.numSequences }, (_, i) => sequences[i]).filter((x) => x !== s); for (let i = 0; i < sequences.numSequences; i++) delete sequences[i]; all.forEach((x, i) => { sequences[i] = x; }); sequences.numSequences = all.length; return true; }, importFiles(files, _, into) { const all = into?.all || bin; for (const p of files) all.push(item(`i${++ids}`, p)); return true; } } };
// Another project, opened from its file. An XML brings in a timeline for the whole video, with a part's own inside it
app.projects = { numProjects: 1, 0: app.project };
app.openDocument = (p) => {
  const inside = { numSequences: 0 }, items = [], xml = gunzipSync(readFileSync(p)).toString(), project = { name: basename(p), path: p, documentID: p, sequences: inside, activeSequence: null, saved: 0, xml, rootItem: { children: list(() => items, 'numItems'), createBin(name) { items.push(folder(`b${++ids}`, name)); return items.at(-1); } }, items,
    openSequence(id) { project.activeSequence = Object.values(inside).find((s) => s.sequenceID === id); app.project = project; return true; },
    save() { project.saved++; writeFileSync(p, gzipSync(`${xml}<!-- ${project.saved} -->`)); },
    importFiles(files, _, into) {
      const [x] = files;
      if (into?.all || !/xml$/.test(x)) { for (const f of files) (into?.all || items).push(item(`i${++ids}`, f)); return true; }
      const part_ = add('1. Warm evening', null, inside), whole = add(basename(x, '.xml'), null, inside);
      film(part_);
      for (const t of [whole.v[0], whole.s[0]]) { const c = clip(t, '', 0, 90 * TICKS, 0); c.name = part_.name; c.projectItem = part_.projectItem; t.all.push(c); }
      return true;
    } };
  app.projects[app.projects.numProjects++] = project;
  app.project = project;
  return true;
};
// Adobe Media Encoder: a job says how it is getting on when the test says so
const jobs = [], heard_by = {};
app.encoder = { ENCODE_ENTIRE: 0, ENCODE_IN_TO_OUT: 1, ENCODE_WORKAREA: 2, launchEncoder: () => true, isRunning: () => true, startBatch: () => true, bind: (what, f) => { heard_by[what] = f; }, setEmbeddedXMPEnabled() {}, setSidecarXMPEnabled() {},
  encodeSequence(s, to, preset) { jobs.push({ id: `job-${jobs.length + 1}`, name: s.name, to, preset }); return jobs.at(-1).id; } };
const razor = (t, all) => ({ get numItems() { return t.all.length; }, getItemAt: (i) => ({ type: 'Clip', name: t.all[i].name, start: time(t.all[i].a), end: time(t.all[i].b), moveToTrack(v, a) { const [c] = t.all.splice(i, 1), to = all[all.indexOf(t) + v + a]; c.nodeId = `n${++ids}`; c.remove = () => to.all.splice(to.all.indexOf(c), 1); to.all.push(c); }, addTransition(what, start, code) {
  const [h, m, sec, f] = code.split(':').map(Number), long = ((h * 3600 + m * 60 + sec) * 25 + f) * FRAME, c = t.all[i], edge = start ? c.a : c.b;
  const shared = t.all.some((o) => o !== c && (start ? o.b : o.a) === edge), from = shared ? edge - Math.floor(long / FRAME / 2) * FRAME : start ? edge : edge - long;
  t.changes.push({ name: what.name, start: time(from), end: time(from + long), nodeId: `t${++ids}` });
} }), isSyncLocked: () => true, isLocked: () => false, razor(code) {
  const [h, m, sec, f] = code.split(/[:;]/).map(Number), at = ((h * 3600 + m * 60 + sec) * 25 + f) * FRAME;
  for (const c of [...t.all]) if (c.a < at && c.b > at) { t.all.splice(t.all.indexOf(c) + 1, 0, clip(t, c.path, at, c.b, c.inside + at - c.a)); c.b = at; }
} });
// Premiere's quick way to a still: it adds the ending itself
const stills = [];
let photo;
const named = (...names) => (name) => (names.includes(name) ? { name } : null);
const qe = { project: { undoStackIndex: () => 1, getVideoTransitionByName: named('Cross Dissolve', 'Dip to Black', 'Dip to White'), getAudioTransitionByName: named('Constant Power'), getActiveSequence: () => ({ name: app.project.activeSequence.name, exportFrameJPEG(code, to) { stills.push([app.project.activeSequence.sequenceID, code]); writeFileSync(`${to}.jpg`, photo); return true; }, getVideoTrackAt: (i) => razor(app.project.activeSequence.v[i], app.project.activeSequence.v), getAudioTrackAt: (i) => razor(app.project.activeSequence.s[i], app.project.activeSequence.s),
  removeVideoTrack: (i) => app.project.activeSequence.v.splice(i, 1), removeAudioTrack: (i) => app.project.activeSequence.s.splice(i, 1) }) } };
const $ = { os: 'test', evalFile: (f) => vm.runInContext(readFileSync(f.fsName || f, 'utf8'), engine) };
class OnDisk {
  static get myDocuments() { return new OnDisk(join(dir, 'documents')); }
  constructor(p) { this.fsName = p.replace('C:\\Program Files\\Adobe', join(dir, 'adobe')); }
  get displayName() { return this.name; }
  get exists() { return existsSync(this.fsName); }
  get length() { return this.exists ? statSync(this.fsName).size : 0; }
  get name() { return basename(this.fsName); }
  get parent() { return new OnDisk(dirname(this.fsName)); }
  getFiles(only) { return readdirSync(this.fsName).map((n) => new (statSync(join(this.fsName, n)).isDirectory() ? AFolder : OnDisk)(join(this.fsName, n))).filter(only || (() => true)); }
  remove() { rmSync(this.fsName); return true; }
  rename(n) { renameSync(this.fsName, join(dirname(this.fsName), n)); return true; }
}
class AFolder extends OnDisk {}
const presets = join(dir, 'adobe', 'Adobe Media Encoder 2027', 'MediaIO', 'systempresets');
for (const [folder, name] of [['4E49434B_48323634', 'Match Source - Adaptive Low Bitrate'], ['4E49434B_48323634', 'Match Source - Adaptive High Bitrate'], ['3F3F3F3F_4D6F6F56', 'Match Source - H264 High']]) { mkdirSync(join(presets, folder), { recursive: true }); writeFileSync(join(presets, folder, `${name}.epr`), '<PremiereData Version="3"/>'); }
const engine = vm.createContext({ app, qe, $, Sequence: { CAPTION_FORMAT_SUBTITLE: 1 }, Time: function Time() { this.ticks = '0'; }, File: OnDisk, Folder: AFolder });
$.global = vm.runInContext('this', engine);
const ran = [];
let broken = false, closed = false; // Premiere isn't running
let stuck = null; // what waits for a message on its screen to be closed
// Studio's own panel, as Premiere runs it: once in its window and once without
const real = createRequire(import.meta.url), panels = {};
for (const kind of ['panel', 'quiet']) {
  const state = { setAttribute: (_, v) => { panels[kind] = v; } };
  const world = vm.createContext({ document: { getElementById: () => state }, setInterval: (f, t) => { const i = setInterval(() => { if (!closed) f(); }, t); i.unref(); return i; }, clearInterval, setTimeout,
    require: (name) => (name === 'os' ? { ...real('os'), homedir: () => own } : real(name)) });
  world.window = world;
  world.__adobe_cep__ = { getExtensionId: () => `uk.gorillagear.studio.premiere.${kind}`, evalScript(script, back) {
    if (stuck) { stuck.push(() => this.evalScript(script, back)); return; }
    ran.push(script);
    if (broken && /\.setMute\(/.test(script)) { broken = false; back(JSON.stringify({ success: false, error: 'it stopped half way' })); return; }
    let said;
    try { said = vm.runInContext(script, engine); } catch (e) { said = `EvalScript error. ${e}`; console.error(String(e)); }
    setTimeout(() => back(said), 5);
  } };
  for (const f of ['bridge-directory-security.cjs', 'panel.js']) vm.runInContext(readFileSync(new URL(`../../premiere-panel/${f}`, import.meta.url), 'utf8'), world);
}
assert.deepEqual(panels, { panel: 'ready', quiet: 'ready' });

// A double click on a file
const clicked = join(dir, 'clicked.txt');
mkdirSync(join(dir, 'bin'));
writeFileSync(join(dir, 'bin', 'xdg-open'), `#!/bin/sh\necho "$1" >> '${clicked}'\n`, { mode: 0o755 });

// Every file is a minute long, to the program that measures them
writeFileSync(join(dir, 'bin', 'ffprobe'), `#!/bin/sh\necho '{"streams":[{"codec_type":"video","duration_ts":60000,"time_base":"1/1000"}]}'\n`, { mode: 0o755 });

const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: ['ignore', 'ignore', 'inherit'], env: { ...process.env, DISPLAY: ':none', PATH: `${join(dir, 'bin')}:${process.env.PATH}`, HOME: own, USERPROFILE: own, TMPDIR: temp, TEMP: temp, TMP: temp, POSTHOG_API_KEY: 'never', PREMIERE_MCP_CAPABILITIES: 'unsafe-script' } });
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  for (let i = 0; ; i++) {
    try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); }
  }
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  const post = async (path, data, key) => (await fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', ...(key && { Authorization: `Bearer ${key}` }) }, body: JSON.stringify(data) })).json();
  const { key } = await post('api/connector/ais', { name: 'Claude', can: 'do' });
  const { key: looker } = await post('api/connector/ais', { name: 'Looker', can: 'look' });
  const names = async (k = key) => (await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/list' }, k)).result.tools.map((t) => t.name).filter((n) => n.startsWith('premiere_'));
  const call = async (tool, args = {}, k = key) => { const { result, error } = await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: tool, arguments: args } }, k); assert.ok(!error, error?.message); const t = result.content[0].text; return result.isError ? { refused: t } : JSON.parse(t); };

  assert.deepEqual(await names(), [], 'off until it is switched on');
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await page.click('.set-list [data-to=accounts]');
  await page.click('[data-do=premiere][data-on=true]');
  await page.waitForSelector('[data-do=premiere][aria-pressed=true]');
  await page.screenshot({ path: join(pictures, '1-switch.png') });
  assert.deepEqual(await names(), ['premiere_project', 'premiere_timeline', 'premiere_words', 'premiere_templates', 'premiere_clips', 'premiere_files', 'premiere_copy_timeline', 'premiere_open_edit', 'premiere_open_sync', 'premiere_show_timeline', 'premiere_listen', 'premiere_cut', 'premiere_title', 'premiere_template', 'premiere_look', 'premiere_add_sounds', 'premiere_transition', 'premiere_sound', 'premiere_subtitles', 'premiere_carry_on', 'premiere_change', 'premiere_add_files', 'premiere_save', 'premiere_short', 'premiere_xml']);
  assert.deepEqual(await names(looker), ['premiere_project', 'premiere_timeline', 'premiere_words', 'premiere_templates', 'premiere_clips', 'premiere_files'], 'one that may only look');

  const before = await call('premiere_project');
  assert.equal(before.file, file, JSON.stringify(before));
  assert.deepEqual(before.timelines.map((t) => [t.timeline, t.name, t.seconds, t.on_screen, t.yours_to_edit]), [['id-0', 'Main edit', 90, true, false], ['id-1', 'Main edit', 90, false, false]]);
  const look = await call('premiere_timeline', { timeline: 'id-1' });
  assert.equal(look.id, 'id-1', JSON.stringify(look));

  await page.getByRole('button', { name: 'Home', exact: true }).click();
  const press = async (request, yes) => { await page.click(`#ask-${request} [data-yes=${yes}]`, { timeout: 15000 }); await page.waitForSelector(`#ask-${request}`, { state: 'detached' }); return call('check_request', { request }); };
  assert.ok((await call('premiere_copy_timeline', { timeline: 'Main edit' })).refused, 'a name is not enough');
  let { request } = await call('premiere_copy_timeline', { timeline: 'id-1' });
  await page.waitForSelector(`#ask-${request}`, { timeout: 15000 });
  await page.screenshot({ path: join(pictures, '2-question.png') });
  assert.equal(sequences.numSequences, 2, 'nothing until the yes');
  assert.equal((await press(request, false)).state, 'the person said no');
  assert.equal(sequences.numSequences, 2, 'nor after a no');

  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-1' }));
  sequences[1].name = 'Something else';
  assert.equal((await press(request, true)).state, "it didn't work", 'the timeline changed since');
  assert.equal(sequences.numSequences, 2);

  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-1' }));
  const made = await press(request, true);
  assert.equal(made.state, 'done', JSON.stringify(made));
  assert.equal(made.result.timeline, 'id-2');
  assert.equal(readFileSync(made.result.backup, 'utf8'), 'a project');
  assert.deepEqual((await call('premiere_project')).timelines.map((t) => t.yours_to_edit), [false, false, true]);
  assert.deepEqual((await call('premiere_project', {}, looker)).timelines.map((t) => t.yours_to_edit), [false, false, false], "another AI's copy");

  // Putting the edit together, on that copy
  const now = () => sequences[2], shape = (s) => [...s.v, ...s.s].map((t) => t.all.map((c) => [c.a / TICKS, c.b / TICKS, c.inside / TICKS]));
  const others = JSON.stringify([shape(sequences[0]), shape(sequences[1])]);
  const heard = await call('premiere_words', { timeline: 'id-2' });
  assert.deepEqual(heard.lines.map((l) => [l.start, l.text, l.marked]), [[15, 'Hello this is wrong', 'bad'], [25, 'Hello this is right', 'good'], [65, 'And this is the end', undefined]], JSON.stringify(heard));
  const pieces = [{ start: 24.8, end: 27.2 }, { start: 64.8, end: 67.8 }];
  assert.match((await call('premiere_cut', { timeline: 'id-1', length: 90, what: 'keep', pieces })).refused, /copy you made/);
  assert.match((await call('premiere_cut', { timeline: 'id-2', length: 80, what: 'keep', pieces })).refused, /out of date/);
  const cut = await call('premiere_cut', { timeline: 'id-2', length: 90, what: 'keep', pieces });
  assert.equal(cut.seconds_now, 5.4, JSON.stringify(cut));
  assert.deepEqual(shape(now()), [[[0, 2.4, 24.8], [2.4, 5.4, 64.8]], [], [], [[0, 2.4, 24.8], [2.4, 5.4, 64.8]], [[0, 2.4, 19.8], [2.4, 5.4, 59.8]]], 'in sync on every track, with no gaps');
  assert.match((await call('premiere_cut', { timeline: 'id-2', length: 90, what: 'keep', pieces })).refused, /out of date/, 'the same again');

  const quiet = await call('premiere_sound', { timeline: 'id-2', track: 0, db: -12, heard: false });
  assert.equal(quiet.clips, 2, JSON.stringify(quiet));
  assert.ok(now().s[0].muted && now().s[0].all.every((c) => Math.abs(20 * Math.log10(c.level) + 15 + 12) < 0.01));
  assert.ok(!now().s[1].muted && !sequences[0].s[0].muted);

  const subs = await call('premiere_subtitles', { timeline: 'id-2' });
  assert.equal(subs.subtitles, 2, JSON.stringify(subs));
  assert.ok(captions.length === 1 && !subs.check);
  assert.equal(captions[0][0], 'id-2');
  assert.match(captions[0][1], /00:00:00,200 --> 00:00:0[\d,]+\s+Hello this is right\s+2\s+00:00:02,600 --> [\d:,]+\s+And this is the end/);
  assert.match((await call('premiere_subtitles', { timeline: 'id-2' })).refused, /already added/);

  // Graphics, from the templates on this computer. Each goes on a track with nothing after it, as it comes in longer than asked
  assert.deepEqual((await call('premiere_templates', { find: 'specs' })).templates, [{ template: 'Bike Specs', group: 'Lower Thirds', lines: [{ label: 'Bike', example: 'BIKE NAME' }, { label: 'Weight', example: '00 kg' }] }]);
  assert.equal((await call('premiere_templates')).found, 2);
  const copied = [...Array(sequences.numSequences).keys()].map((n) => sequences[n]).find((s) => s.sequenceID === 'id-2');
  const graphic = await call('premiere_template', { timeline: 'id-2', template: 'bike specs', lines: ['Specialized "Tarmac"', '6.8 kg'], at: 1.6, seconds: 1 });
  assert.ok(!graphic.check && graphic.seconds === 1, JSON.stringify(graphic));
  const put = copied.v[graphic.video_track].all.find((c) => c.path.includes('Bike'));
  assert.deepEqual([put.words.map((w) => JSON.parse(w).textEditValue), put.start.seconds, put.end.seconds], [['Specialized "Tarmac"', '6.8 kg'], 1.6, 2.6]);
  assert.match((await call('premiere_template', { timeline: 'id-2', template: 'Bike Specs', lines: ['Tarmac'], at: 3 })).check, /example words are still in 1 .*00 kg/);
  assert.match((await call('premiere_template', { timeline: 'id-2', template: 'Bike Specs', lines: ['a', 'b', 'c'], at: 3 })).refused, /room for 2/);
  assert.match((await call('premiere_template', { timeline: 'id-2', template: 'Nothing', lines: ['a'], at: 3 })).refused, /no template of that name/);
  assert.match((await call('premiere_template', { timeline: 'id-0', template: 'Bike Specs', lines: ['a', 'b'], at: 1 })).refused, /copy/);
  const named = await call('premiere_title', { timeline: 'id-2', text: 'Lucy', second: 'Cyclist', design: 'name', at: 0.2 });
  assert.ok(!named.refused && !named.check && named.video_track === graphic.video_track + 1, JSON.stringify(named));
  assert.deepEqual(readPremiereTitleText(copied.v[named.video_track].all[0].path), ['Lucy', 'Cyclist']);
  assert.ok((await call('premiere_title', { timeline: 'id-2', text: 'Lucy', at: 1 })).refused, 'a design that is not here');
  assert.equal(JSON.stringify([shape(sequences[0]), shape(sequences[1])]), others, "the person's own timelines");

  // Seeing it: a 4K picture comes back smaller, and nothing is left on the disk
  photo = Buffer.from((await page.evaluate(() => { const c = document.createElement('canvas'); c.width = 3840; c.height = 2160; const g = c.getContext('2d'); g.fillStyle = '#0a0'; g.fillRect(0, 0, 3840, 2160); return c.toDataURL('image/jpeg'); })).split(',')[1], 'base64');
  const see = async (args, k = key) => (await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'premiere_look', arguments: args } }, k)).result;
  const shown = await see({ timeline: 'id-2', at: [1.6, 2] });
  assert.ok(!shown.isError, shown.content[0].text);
  assert.deepEqual(shown.content.map((c) => c.type), ['text', 'text', 'image', 'text', 'image']);
  assert.equal(shown.content[1].text, 'At 1.60 seconds');
  const sent = Buffer.from(shown.content[2].data, 'base64');
  const frame = sent.indexOf(Buffer.from([0xff, 0xc0])); // where a JPEG says its size
  assert.deepEqual([sent.readUInt16BE(frame + 7), sent.readUInt16BE(frame + 5)], [1280, 720]);
  assert.deepEqual(stills, [['id-2', '00:00:01:15'], ['id-2', '00:00:02:00']], 'the right timeline at the right frame');
  assert.deepEqual(readdirSync(join(dir, 'premiere stills')), []);
  assert.match((await see({ timeline: 'id-0', at: [1] })).content[0].text, /copy you made/, "never the person's own timeline");
  assert.match((await see({ timeline: 'id-2', at: [500] })).content[0].text, /inside it/);
  assert.match((await see({ timeline: 'id-2', at: [1, 1, 1, 1, 1, 1, 1] })).content[0].text, /between 1 and 6/);
  assert.equal(stills.length, 2);

  // A change that fails half way locks editing until the person says otherwise
  assert.match((await call('premiere_carry_on')).refused, /isn't locked/);
  broken = true;
  assert.match((await call('premiere_sound', { timeline: 'id-2', track: 1, heard: false })).refused, /half way/);
  assert.match((await call('premiere_sound', { timeline: 'id-2', track: 1, db: -3 })).refused, /premiere_carry_on/);
  ({ request } = await call('premiere_carry_on'));
  await page.waitForSelector(`#ask-${request}`, { timeout: 15000 });
  await page.screenshot({ path: join(pictures, '3-carry-on.png') });
  assert.equal((await press(request, false)).state, 'the person said no');
  assert.match((await call('premiere_sound', { timeline: 'id-2', track: 1, db: -3 })).refused, /premiere_carry_on/, 'still locked after a no');
  ({ request } = await call('premiere_carry_on'));
  assert.equal((await press(request, true)).state, 'done');
  assert.equal((await call('premiere_sound', { timeline: 'id-2', track: 1, db: -3 })).clips, 2);

  // Many cuts go in more than one lot, from the end
  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-0' }));
  const second = (await press(request, true)).result.timeline;
  const many = Array.from({ length: 70 }, (_, i) => ({ start: i + 0.4, end: i + 0.8 }));
  const lots = await call('premiere_cut', { timeline: second, length: 90, what: 'remove', pieces: many });
  assert.equal(lots.seconds_now, 62, JSON.stringify(lots));
  for (const t of [sequences[3].v[0], sequences[3].s[0]]) { assert.equal(t.all.length, 71); assert.ok(t.all.every((c, i) => !i || Math.abs(t.all[i - 1].b - c.a) < 1)); }
  assert.equal((await call('premiere_subtitles', { timeline: second, lines: [{ start: 1, end: 5, text: 'Subtitle one' }, { start: 18, end: 28, text: 'Subtitle four' }] })).subtitles, 2);
  assert.match(captions[1][1], /00:00:01,000 --> 00:00:05,000\s+Subtitle one\s+2\s+00:00:18,000 --> 00:00:28,000\s+Subtitle four/, 'as they were given');
  app.project.path = join(dir, 'Other.prproj');
  assert.deepEqual((await call('premiere_project')).timelines.map((t) => t.yours_to_edit), [false, false, false, false], 'another project');

  app.project.path = file;

  // Footage with no notes: PiPrompter listens to it, once
  const strange = add('Strange');
  strange.s[0].all.push(clip(strange.s[0], loose, 10 * TICKS, 70 * TICKS, 0));
  strange.s[1].all.push(clip(strange.s[1], broken_file, 0, 10 * TICKS, 0));
  const other = strange.sequenceID;
  assert.match((await call('premiere_words', { timeline: other })).refused, /premiere_listen/);
  assert.match((await call('premiere_listen', { timeline: other, track: 0 })).refused, /too old/, 'an older PiPrompter would open its window');
  install({ provides: { 'hear.file': 1 } });
  await new Promise((ok) => setTimeout(ok, 1100)); // Studio looks for apps once a second
  assert.equal((await call('premiere_listen', { timeline: other, track: 0 })).state, 'done');
  const made_out = await call('premiere_words', { timeline: other });
  if (process.env.HEARS) console.log(JSON.stringify(made_out));
  else {
    assert.deepEqual(made_out.lines, [{ start: 11, end: 12, text: 'hello there', heard: true }, { start: 40, end: 41, text: 'goodbye', heard: true }]);
    assert.equal((await call('premiere_listen', { timeline: other, track: 0 })).state, 'done');
    assert.equal(readFileSync(asked, 'utf8'), `-m autocue.hear ${loose}\n`, 'listened to once');
    assert.deepEqual((await call('premiere_listen', { timeline: other, track: 1 })).not_heard, [{ file: 'broken.wav', problem: 'it has no sound' }]);
  }
  assert.match((await call('premiere_listen', { timeline: other, track: 2 })).refused, /no sound files/);
  assert.equal((await call('premiere_listen', { timeline: 'id-0', track: 1 })).state, 'done', 'what PiPrompter filmed needs no listening');

  // ---- The Editor page has followed all of it
  const back = first.sequenceID;
  await page.getByRole('button', { name: 'Editor', exact: true }).click();
  await page.waitForSelector('#ed-log');
  const log = async () => page.locator('#ed-log .did').allInnerTexts().then((l) => l.map((t) => t.split('\n').filter(Boolean)[0]));
  assert.equal(await page.locator('#ed-log .did').count(), 5, 'the newest few');
  await page.click('[data-do=edlog]');
  await page.waitForSelector('[data-do=edlog][aria-expanded=true]');
  assert.match(await page.locator('#ed-log .did span:last-child').first().innerText(), /^\d\d:\d\d$/);
  let done_so_far = await log();
  for (const line of ['Made a copy of “Something else” to work on', 'Cut: 1:30 became 0:05', '“Specialized "Tarmac"” at 0:02', 'Subtitles, 2 lines', 'It couldn’t change the sound of a copy in Premiere']) assert.ok(done_so_far.includes(line), `${line} in ${JSON.stringify(done_so_far)}`);
  assert.match(await page.innerText('#ed-now h2'), /Claude is/);
  await page.waitForSelector('.lanes .ln');
  await page.screenshot({ path: join(pictures, '4-editor.png') });

  // Three shorts out of the last copy, each a tall timeline of its own, and nothing left over
  const count = sequences.numSequences, whole = JSON.stringify(shape(app.project.sequences[3]));
  assert.match((await call('premiere_short', { timeline: second, name: 'Too long', length: 1, pieces: [{ start: 0, end: 5 }] })).refused, /out of date/);
  assert.match((await call('premiere_short', { timeline: 'id-0', name: 'Not theirs', length: 90, pieces: [{ start: 0, end: 5 }] })).refused, /copy you made/);
  const shortOne = await call('premiere_short', { timeline: second, name: 'The brakes', length: 62, pieces: [{ start: 10, end: 22 }, { start: 30, end: 38 }] });
  assert.ok(!shortOne.refused, shortOne.refused);
  assert.deepEqual([shortOne.seconds, shortOne.width, shortOne.height, shortOne.left_over], [20, 1080, 1920, undefined], JSON.stringify(shortOne));
  assert.equal(sequences.numSequences, count + 1, 'the wide copy on the way to it is gone');
  const tall = sequences[count];
  assert.deepEqual([tall.name, tall.frameSizeHorizontal, tall.frameSizeVertical], ['The brakes', 1080, 1920]);
  assert.equal(JSON.stringify(shape(sequences[3])), whole, 'the copy it came from is as it was');
  const shortTwo = await call('premiere_short', { timeline: second, name: 'The climb', length: 62, pieces: [{ start: 40, end: 55 }] });

  const status = await call('editor_status');
  assert.deepEqual(status.videos.map((v) => [v.kind, v.name, v.approved]), [['long', 'Main edit Copy', false], ['short', 'The brakes', false], ['short', 'The climb', false]], JSON.stringify(status));
  const [film_, brakes, climb] = status.videos;
  assert.ok((await call('editor_post', { video: brakes.video, title: 'x'.repeat(101), description: '', hashtags: '' })).refused);
  for (const [v, title] of [[film_, 'Is this the best winter bike?'], [brakes, 'These brakes are loud'], [climb, 'Up the hill in one go']]) {
    const said = await call('editor_post', { video: v.video, title, description: `About ${v.name}.`, hashtags: '#cycling #bikes', places: v.kind === 'long' ? ['YouTube'] : ['YouTube', 'TikTok'] });
    assert.equal(said.approved, false, JSON.stringify(said));
  }
  await call('editor_progress', { ready: true });
  await page.waitForFunction(() => document.querySelector('#ed-now h2').textContent === 'The edit is ready to watch');
  await page.screenshot({ path: join(pictures, '5-ready.png') });

  // Taking over: nothing of the AI's gets in until Carry on, and then only once it has looked
  await call('editor_progress', { step: 'sound', state: 'now' });
  await page.click('[data-do=edpause]');
  await page.waitForSelector('[data-do=edresume]');
  assert.match((await call('premiere_sound', { timeline: second, track: 1, db: -6 })).refused, /taken over/);
  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-0' }));
  await page.click(`#ask-${request} [data-yes=true]`);
  assert.match((await call('check_request', { request })).why, /taken over/);
  await page.screenshot({ path: join(pictures, '6-taken-over.png') });
  const longOne = [...Array(sequences.numSequences).keys()].map((n) => sequences[n]).find((s) => s.sequenceID === second);
  for (const t of [...longOne.v, ...longOne.s]) while (t.all.length && t.all.at(-1).b > 50 * TICKS) t.all.pop(); // the person's own cut
  await page.click('[data-do=edresume]');
  await page.waitForSelector('[data-do=edpause]');
  let again; // Studio has its own look first
  do { await new Promise((ok) => setTimeout(ok, 300)); again = (await call('premiere_sound', { timeline: second, track: 1, db: -6 })).refused; } while (/still busy/.test(again));
  assert.match(again, /Read it again/);
  await call('premiere_timeline', { timeline: second });
  assert.equal((await call('premiere_sound', { timeline: second, track: 1, db: -6 })).db, -6);

  // The videos
  await page.click('.ed-tabs [data-to=videos]');
  await page.waitForSelector('.sh img');
  await page.screenshot({ path: join(pictures, '7-videos.png') });
  tall.v[0].all.pop(); tall.s[0].all.pop(); // the person trims a short
  for (const t of [...tall.v, ...tall.s]) while (t.all.length && t.all.at(-1).b > 12.5 * TICKS) t.all.pop();
  await page.click('[data-do=edlook]');
  await page.waitForFunction(() => /“The brakes” is .* shorter now/.test(document.querySelector('.note')?.textContent || ''), null, { timeout: 15000 });
  await page.click(`#v-${brakes.video} [data-do=edxml]`);
  const finished = join(dir, 'Finished');
  await page.waitForFunction(() => /Finished folder/.test(document.querySelector('.note')?.textContent || ''), null, { timeout: 15000 });
  assert.equal(readFileSync(join(finished, 'The brakes.xml'), 'utf8'), '<xmeml>The brakes</xmeml>');

  // The posts: the person changes one, approves two, and only those are made
  await page.click(`#v-${brakes.video} [data-do=edpost]`);
  const field = (what, v) => `#ed-${what}-${v.video}`;
  assert.equal(await page.inputValue(field('title', brakes)), 'These brakes are loud');
  await page.fill(field('title', brakes), 'Why are these brakes so loud?');
  await page.screenshot({ path: join(pictures, '8-posts.png') });
  await page.click('#ed-post [data-do=edapprove]');
  await page.waitForFunction(() => /Here’s the next one/.test(document.querySelector('.note')?.textContent || ''));
  assert.match((await call('editor_post', { video: brakes.video, title: 'Mine now', description: '', hashtags: '' })).refused, /themself/);
  let now_ = (await call('editor_status')).videos;
  assert.deepEqual(now_.map((v) => [v.title, v.approved]), [['Is this the best winter bike?', false], ['Why are these brakes so loud?', true], ['Up the hill in one go', false]]);
  await page.waitForSelector(field('title', film_));
  await page.click('#ed-post [data-do=edapprove]');
  await page.waitForSelector(field('title', climb));
  await page.waitForFunction(() => /2 of 3 approved/.test(document.querySelector('#ed-next h2').textContent));
  await page.click('[data-do=edmake]');
  await page.waitForSelector('.outs');
  const until = async (what) => { for (let i = 0; !what(); i++) { assert.ok(i < 200, String(what)); await new Promise((ok) => setTimeout(ok, 100)); } };
  await until(() => jobs.length === 1);
  assert.equal(basename(jobs[0].to), 'Is this the best winter bike.mp4');
  assert.match(jobs[0].preset, /Match Source - Adaptive High Bitrate\.epr$/);
  heard_by.onEncoderJobProgress(jobs[0].id, 0.4);
  await page.waitForFunction(() => /making it, 40%/.test(document.querySelector('.outs').textContent), null, { timeout: 15000 });
  await page.screenshot({ path: join(pictures, '9-making.png') });
  writeFileSync(jobs[0].to, 'a video'); heard_by.onEncoderJobComplete(jobs[0].id, jobs[0].to);
  await until(() => jobs.length === 2);
  heard_by.onEncoderJobError(jobs[1].id, 'the disk is full');
  await page.waitForFunction(() => /didn’t make it/.test(document.querySelector('.outs').textContent), null, { timeout: 15000 });
  await page.click('.pj-back'); await page.click('[data-do=edmake]');
  await until(() => jobs.length === 3);
  assert.equal(basename(jobs[2].to), 'Why are these brakes so loud.mp4');
  writeFileSync(jobs[2].to, 'a video'); heard_by.onEncoderJobComplete(jobs[2].id, jobs[2].to);
  await page.waitForFunction(() => document.querySelector('h1.j')?.textContent === 'Ready to upload', null, { timeout: 15000 });
  // To Postiz as drafts, for somebody who uses it: a stand-in with two YouTube channels and no TikTok
  const drafts = [];
  let uploads = 0;
  const postiz = createServer((q, a) => {
    const say = (what, status = 200) => { a.writeHead(status, { 'Content-Type': 'application/json' }); a.end(JSON.stringify(what)); };
    const parts = [];
    q.on('data', (x) => parts.push(x)).on('end', () => {
      if (q.headers.authorization !== 'its-key') return say({ msg: 'Invalid API key' }, 401);
      if (q.url === '/public/v1/integrations') return say([{ id: 'yt1', name: 'Bikes', identifier: 'youtube' }, { id: 'yt2', name: 'Second channel', identifier: 'youtube' }]);
      if (q.url === '/public/v1/upload') { assert.match(Buffer.concat(parts).toString(), /a video/); return say({ id: `m${++uploads}`, path: `https://uploads/${uploads}.mp4` }); }
      if (q.url === '/public/v1/posts') { drafts.push(JSON.parse(Buffer.concat(parts))); return say([{ postId: '1' }]); }
      say({}, 404);
    });
  });
  await new Promise((ok) => postiz.listen(port + 1, '127.0.0.1', ok));
  await page.click('[data-do=edpostiz]');
  await page.fill('#ed-pkey', 'wrong');
  await page.fill('#ed-purl', `http://127.0.0.1:${port + 1}`);
  await page.click('#ed-postiz .p');
  await page.waitForFunction(() => /doesn’t accept that key/.test(document.querySelector('.note')?.textContent || ''));
  await page.screenshot({ path: join(pictures, '12-postiz-connect.png') });
  await page.fill('#ed-pkey', 'its-key');
  await page.click('#ed-postiz .p');
  await page.waitForSelector('#ed-ch-YouTube', { timeout: 15000 });
  assert.match(await page.innerText('#ed-postiz'), /TikTok isn’t connected in Postiz/);
  assert.ok(!(await (await page.request.get(`http://127.0.0.1:${port}/api/editor`)).text()).includes('its-key'), 'the page never gets the key');
  await page.click('[data-do=edsend]');
  await page.waitForFunction(() => /Choose which first/.test(document.querySelector('.note')?.textContent || ''));
  assert.equal(uploads, 0);
  await page.selectOption('#ed-ch-YouTube', 'yt2');
  await page.waitForTimeout(500);
  await page.locator('#ed-postiz').scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(pictures, '13-postiz.png') });
  await page.click('[data-do=edsend]');
  await page.waitForFunction(() => document.querySelector('.outs').textContent.split('A draft in Postiz, for YouTube').length === 3, null, { timeout: 15000 });
  assert.deepEqual(drafts.map((d) => [d.type, d.posts.map((x) => [x.integration.id, x.settings.title, x.settings.type])]), [['draft', [['yt2', 'Is this the best winter bike?', 'private']]], ['draft', [['yt2', 'Why are these brakes so loud?', 'private']]]]);
  assert.equal(await page.locator('[data-do=edsend]').count(), 0, 'nothing is sent twice');
  await page.evaluate(() => scrollTo(0, 0));
  await page.screenshot({ path: join(pictures, '14-postiz-sent.png') });
  postiz.close();

  await page.click(`#o-${brakes.video} [data-do=edposted]`);
  await page.waitForFunction(() => /Posted, \d/.test(document.querySelector('.outs').textContent));
  await page.screenshot({ path: join(pictures, '10-out.png') });
  assert.equal(jobs.length, 3, 'the one that was not approved is left alone');

  // A change to a video takes its approval back, and says its file is an old one
  assert.ok(!(await call('premiere_sound', { timeline: second, track: 1, db: -3 })).refused);
  assert.equal((await call('editor_status')).videos[0].approved, false);
  await page.waitForFunction(() => /changed since this was made/.test(document.querySelector('.outs').textContent));
  assert.equal(first.sequenceID, back);

  // On a phone, and on a small screen: nothing wider than the screen
  for (const [w, h, called] of [[390, 844, 'phone'], [1024, 600, 'small']]) {
    await page.setViewportSize({ width: w, height: h });
    await page.click('.pj-back');
    for (const tab of ['edit', 'videos', 'posts']) {
      await page.click(`.ed-tabs [data-to=${tab}]`);
      await page.waitForTimeout(150);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${called} ${tab}`);
      await page.screenshot({ path: join(pictures, `11-${called}-${tab}.png`) });
    }
    await page.click('[data-do=edtab][data-to=out]');
    await page.screenshot({ path: join(pictures, `11-${called}-out.png`) });
  }

  // Opening a project's edit: with Premiere closed, by hand. Studio makes the Premiere project, opens it as a double click does, and brings the edit in
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.click('.pj-back');
  await page.click('[data-do=edother]');
  const shot_folder = join(dir, 'Projects', 'The Last Shot'), book = join(dir, 'running-orders.json');
  mkdirSync(shot_folder, { recursive: true });
  writeFileSync(join(shot_folder, 'The Last Shot.xml'), '<xmeml/>');
  await post('api/projects', { action: 'start', name: 'The Last Shot' });
  const kept = JSON.parse(readFileSync(book, 'utf8')), mine = kept.projects.find((p) => p.name === 'The Last Shot');
  mine.edit = { at: Date.now() - 1000, folder: shot_folder, file: 'The Last Shot.xml', recordings: [] };
  writeFileSync(join(dir, 'shoots.json'), JSON.stringify({ folders: [dirname(shot_folder)] }));
  writeFileSync(join(shot_folder, 'project.json'), JSON.stringify({ format: 'project', version: 1, id: mine.id, name: mine.name }));
  writeFileSync(book, JSON.stringify(kept));
  const lucy = app.project;
  closed = true;
  await new Promise((ok) => setTimeout(ok, 5500));
  await page.selectOption('#ed-project', mine.id);
  await page.click('[data-do=edhelper][data-to=""]');
  await page.click('[data-do=edstart]');
  await page.waitForSelector('[data-do=edpremiere]');
  await page.screenshot({ path: join(pictures, '15-open-in-premiere.png') });
  await page.click('[data-do=edpremiere]');
  await page.waitForFunction(() => /Opening Premiere/.test(document.querySelector('.ed-open')?.textContent || ''));
  await page.screenshot({ path: join(pictures, '16-opening.png') });
  const its = join(shot_folder, 'Premiere', 'The Last Shot.prproj'); // each editor has a folder of its own in the project's
  await until(() => existsSync(clicked));
  assert.equal(readFileSync(clicked, 'utf8').trim(), its);
  app.openDocument(its); closed = false;
  assert.match(app.project.xml, /<PremiereData/);
  assert.ok(app.project.xml.includes(its) && !app.project.xml.includes('{{'));
  await page.waitForSelector('.lanes .ln', { timeout: 30000 });
  await page.waitForSelector('[data-do=edpremiere]');
  assert.deepEqual([app.project.sequences.numSequences, app.project.activeSequence.name, app.project.saved], [2, 'The Last Shot', 1]);
  await page.screenshot({ path: join(pictures, '17-opened.png') });

  // An AI is told which it is: closed, or open with a message in the way
  closed = true;
  await new Promise((ok) => setTimeout(ok, 5500));
  assert.match((await call('premiere_project')).refused, /^Premiere is closed\. premiere_open_edit starts it/);
  assert.match((await call('open_app', { app: 'premiere' })).refused, /open_edit with in set to premiere/);
  // Footage that is no Studio project, as AnySync left it: an empty Premiere project, and the timelines beside it
  const day = join(elsewhere, 'Swipe Right', 'Day 1'), day_xml = join(day, 'SYNCS', 'XML', 'Swipe Right Day 1.xml'), day_file = join(day, 'Premiere', 'Swipe Right Day 1.prproj'), studio_own = app.project;
  for (const at of [join(day, 'FX30'), dirname(day_xml), dirname(day_file)]) mkdirSync(at, { recursive: true });
  writeFileSync(join(day, 'FX30', 'C0001.MP4'), 'a film');
  const timelines_ = (...names) => `<?xml version="1.0"?><xmeml version="4"><project><children>${names.map((n) => `<sequence><name>${n}</name><duration>2250</duration><rate><timebase>25</timebase><ntsc>FALSE</ntsc></rate></sequence>`).join('')}</children></project></xmeml>`;
  writeFileSync(day_xml, timelines_('1. Warm evening', 'Swipe Right Day 1'));
  writeFileSync(day_file, gzipSync('<PremiereData Version="3"/>'));
  const openSync = async (args) => { const r = await call('premiere_open_sync', args); assert.ok(r.request, JSON.stringify(r)); return press(r.request, true); };
  const before_day = readFileSync(clicked, 'utf8').trim().split('\n').length;
  const opening_ = openSync({ shoot: day });
  await until(() => readFileSync(clicked, 'utf8').trim().split('\n').length > before_day);
  assert.equal(readFileSync(clicked, 'utf8').trim().split('\n').at(-1), day_file, 'as a double click');
  app.openDocument(day_file); closed = false;
  const day_ = await opening_, day_project = app.project;
  assert.deepEqual([day_.state, day_.result?.state, day_.result?.brought_in, day_.result?.new_project, day_.result?.saved], ['done', 'done', true, false, true], JSON.stringify(day_));
  assert.deepEqual([day_project.sequences.numSequences, day_project.activeSequence.name, day_project.saved], [2, 'Swipe Right Day 1', 1]);
  assert.match((await call('premiere_sound', { timeline: day_.result.on_screen, track: 0, db: -6 })).refused, /copy you made/, "they are the person's");
  // Once more, with another project in front: it is there, so nothing comes in twice. By its file too
  app.project = studio_own;
  for (const shoot of [day, day_file, day_xml]) {
    const r = (await openSync({ shoot })).result;
    assert.deepEqual([r.brought_in, app.project === day_project, day_project.sequences.numSequences], [false, true, 2], JSON.stringify(r));
  }
  // Synced again since: the person's own timelines stay, and the new ones come only when asked for
  writeFileSync(day_xml, timelines_('1. Warm evening', 'Swipe Right Day 1', 'Slow Motion'));
  const other_ = (await openSync({ shoot: day })).result;
  assert.match(other_.next, /not the ones from the newest sync/);
  assert.equal(day_project.sequences.numSequences, 2);
  const both_ = (await openSync({ shoot: day, again: true })).result;
  assert.deepEqual([both_.brought_in, day_project.sequences.numSequences, day_project.saved, existsSync(both_.backup)], [true, 4, 1, true], JSON.stringify(both_));
  app.project = studio_own; closed = true;
  await new Promise((ok) => setTimeout(ok, 5500));
  closed = false;
  await new Promise((ok) => setTimeout(ok, 1500));

  // Again, with another project in front: nothing is brought in twice
  const its_own = app.project;
  app.project = lucy; its_own.activeSequence = its_own.sequences[0];
  await page.click('[data-do=edpremiere]');
  await until(() => app.project === its_own && its_own.activeSequence.name === 'The Last Shot');
  await page.waitForSelector('[data-do=edpremiere]');
  assert.equal(its_own.sequences.numSequences, 2);
  // The buttons beside a video, with a message in the way in Premiere: each says so, and the rest of the page still works
  await page.click('.ed-tabs [data-to=videos]');
  its_own.activeSequence = its_own.sequences[0];
  await page.click('[data-do=edopen]');
  await page.waitForFunction(() => /It’s on the screen in Premiere/.test(document.querySelector('.pj-bar')?.textContent || ''));
  assert.equal(its_own.activeSequence.name, 'The Last Shot');
  stuck = [];
  await page.click('[data-do=edxml]');
  await page.waitForFunction(() => /Saving the XML/.test(document.querySelector('.pj-bar')?.textContent || ''));
  await page.screenshot({ path: join(pictures, '19-waiting.png') });
  await page.click('[data-do=edpost]');
  await page.waitForSelector('#ed-post', { timeout: 1000 });
  await page.click('.ed-tabs [data-to=videos]');
  await page.click('[data-do=edopen]');
  await page.waitForFunction(() => /something is being changed in Premiere right now/i.test(document.querySelector('.note')?.textContent || ''));
  await page.waitForFunction(() => /Look for a message waiting on its screen/.test(document.querySelector('.pj-bar')?.textContent || ''), null, { timeout: 40000 });
  await page.screenshot({ path: join(pictures, '20-no-answer.png') });
  const late = stuck; stuck = null; late.forEach((go) => go());
  await page.click('[data-do=edopen]');
  await page.waitForFunction(() => /It’s on the screen in Premiere/.test(document.querySelector('.pj-bar')?.textContent || ''));
  await page.click('.ed-tabs [data-to=edit]');
  // A newer edit is offered, not brought in by itself
  mine.edit.at = Date.now() + 1000;
  writeFileSync(book, JSON.stringify({ ...JSON.parse(readFileSync(book, 'utf8')), projects: kept.projects }));
  await page.waitForSelector('[data-do=edpremiere][data-on=true]');
  await page.screenshot({ path: join(pictures, '18-newer.png') });

  // An AI: what the person brought in isn't its to change. A project that isn't this one's is asked about
  app.project = lucy;
  assert.match((await call('premiere_open_edit', { project: mine.id, into: 'open' })).refused, /“Lucy.prproj”, which isn't part of “The Last Shot”/);
  const yes = async (args) => { const { request: r } = await call('premiere_open_edit', args); assert.ok(r); const said = await press(r, true); assert.equal(said.state, 'done', JSON.stringify(said)); return said.result; };
  const newest = await yes({ project: mine.id });
  assert.deepEqual([newest.state, newest.new_project, newest.timelines.map((t) => [t.name, t.whole_video])], ['done', false, [['1. Warm evening', false], ['The Last Shot', true]]], JSON.stringify(newest));
  assert.equal(its_own.sequences.numSequences, 4, 'the newer one');
  assert.ok(existsSync(newest.backup));
  // Its subtitles came with it: on the part, where they show through in the whole video
  const titled = (id) => captions.filter(([on]) => on === id);
  assert.deepEqual(newest.timelines.map((t) => titled(t.timeline).length), [1, 0], JSON.stringify([captions, newest.subtitles]));
  assert.match(titled(newest.timelines[0].timeline)[0][1], /right/);
  assert.match(newest.subtitles, /^\d+ are on already/);
  assert.equal(readdirSync(join(shot_folder, 'Studio\'s own files', 'Subtitles')).length, 2, 'and with the one the person brought in');
  assert.match((await call('premiere_subtitles', { timeline: newest.timelines[1].timeline })).refused, /already added/);
  const same = await yes({ project: mine.id });
  assert.equal(its_own.sequences.numSequences, 4, 'which is there now');
  assert.deepEqual(same.timelines.map((t) => t.timeline), newest.timelines.map((t) => t.timeline));
  assert.equal((await call('premiere_show_timeline', { timeline: newest.timelines[0].timeline })).name, '1. Warm evening');
  assert.equal(its_own.activeSequence.sequenceID, newest.timelines[0].timeline);
  assert.match((await call('premiere_show_timeline', { timeline: 'id-0' })).refused, /no timeline with that id/);

  // Sounds, on tracks of their own, and transitions
  const all_of = newest.timelines[1].timeline, on = Object.values(its_own.sequences).find((s) => s.sequenceID === all_of);
  const [wind] = (await call('find_sounds', { words: 'wind' })).stock, [boom] = (await call('find_sounds', { words: 'thunder' })).stock;
  assert.ok(wind && boom);
  const added = await call('premiere_add_sounds', { timeline: all_of, sounds: [{ sound: boom.id, at: 20, seconds: 1, from: 0.2, db: -8 }, { sound: wind.id, at: 0, seconds: 30, loop: true, db: -22, fade_in: 1 }, { sound: boom.id, at: 50, db: -8 }] });
  assert.equal(added.check, undefined, JSON.stringify(added));
  assert.deepEqual([added.added.map((s) => [s.at, s.track]), on.s[0].all.length], [[[0, 1], [20, 2], [50, 1]], 1], 'the voices are left alone');
  assert.ok(Math.abs(added.added[0].until - 30) < 0.1);
  assert.deepEqual(its_own.items.filter((i) => i.name === 'Sounds').map((i) => i.all.map((f) => dirname(f.getMediaPath()))), [[join(shot_folder, 'Sounds'), join(shot_folder, 'Sounds')]]);
  const loud = (c) => Math.round(20 * Math.log10(c.level / 0.177827941)), [short_] = on.s[2].all;
  assert.deepEqual([loud(short_), Math.round(short_.inside / TICKS * 10), loud(on.s[1].all[0])], [-8, 2, -22]);
  assert.deepEqual([on.s[1].changes.length, on.s[2].changes.length], [2, 1], 'one comes up and is cut off, one is only cut off');
  const again_ = await call('premiere_add_sounds', { timeline: all_of, sounds: [{ sound: boom.id, at: 70, seconds: 0.5 }] });
  assert.equal(its_own.items.find((i) => i.name === 'Sounds').all.length, 2, 'brought in once');
  assert.deepEqual([(await call('premiere_sound', { timeline: all_of, clip: again_.added[0].clips[0], db: -12, fade_in: 0.2 })).fade_in, on.s[1].all.map(loud).at(-1)], [0.2, -12]);
  assert.match((await call('premiere_add_sounds', { timeline: all_of, sounds: [{ sound: 'nothing', at: 1 }] })).refused, /no sound with the id/i);
  assert.match((await call('premiere_add_sounds', { timeline: all_of, sounds: [{ sound: boom.id, at: 5000 }] })).refused, /after the end/);
  on.v[0].all[0].b = 40 * TICKS; on.v[0].all.push(clip(on.v[0], wide, 40 * TICKS, 90 * TICKS, 0));
  assert.deepEqual(await call('premiere_transition', { timeline: all_of, at: 40.1, kind: 'black' }), { at: 40, kind: 'black', seconds: 0.6, timeline: all_of });
  assert.equal(on.v[0].changes[0].name, 'Dip to Black');
  assert.match((await call('premiere_transition', { timeline: all_of, at: 40, kind: 'white' })).refused, /already covers/);
  assert.match((await call('premiere_transition', { timeline: all_of, at: 60, kind: 'white' })).refused, /no cut there/);

  // Single clips: files are brought in, placed, moved, levelled and removed, and the project is saved
  const extra = join(dir, 'extra.mp4'), tune = join(dir, 'tune.wav');
  writeFileSync(extra, 'a film'); writeFileSync(tune, 'a tune');
  assert.match((await call('premiere_add_files', { timeline: all_of, files: [join(dir, 'none.mp4')] })).refused, /no file at/);
  assert.match((await call('premiere_add_files', { timeline: all_of, files: [its] })).refused, /isn't a video/);
  assert.match((await call('premiere_add_files', { timeline: all_of, files: ['//other/share/a.mp4'] })).refused, /on this computer/);
  const brought_ = await call('premiere_add_files', { timeline: all_of, files: [extra, tune], folder: 'B-roll' });
  assert.deepEqual(brought_.items?.map((i) => i.name), ['extra.mp4', 'tune.wav'], JSON.stringify(brought_));
  assert.equal((await call('premiere_add_files', { timeline: all_of, files: [extra], folder: 'B-roll' })).were_there, 1);
  assert.deepEqual((await call('premiere_files', { folder: 'B-roll', find: 'tune' })).items.map((i) => i.item), [brought_.items[1].item]);
  const [broll, tune_] = brought_.items.map((i) => i.item), source = its_own.items.find((i) => i.name === 'B-roll').all[0];
  source.a = 3 * TICKS; source.b = 8 * TICKS; // the person's own marks on it
  // A sound begins a quarter of a frame in, as a film's frame is only sure to be the right one from there
  const heard_ = () => shape({ v: [], s: on.s })[3].map(([a, z, from]) => [a, z, Math.round(from * 10) / 10]);
  const was_ = shape(on), change = (...changes) => call('premiere_change', { timeline: all_of, changes });
  assert.match((await change({ do: 'place', item: broll, track: 'V2', at: 10, seconds: 2 }, { do: 'place', item: broll, track: 'V1', at: 10, seconds: 2 })).refused, /^Change 2, place: .* is on V1 there.*Nothing was changed/);
  assert.deepEqual(shape(on), was_, 'the first of the two neither');
  const placed_ = await change({ do: 'place', item: broll, track: 'V2', at: 10, from: 20, seconds: 2 }, { do: 'place', item: broll, track: 'V3', sound_track: 'A4', at: 30, seconds: 4 }, { do: 'place', item: tune_, sound_track: 'A4', at: 60, from: 5, seconds: 3 }, { do: 'name', track: 'A4', name: 'Effects' });
  assert.equal(placed_.done, 4, JSON.stringify(placed_));
  assert.deepEqual(placed_.new_ids.map((n) => n.clips.length), [1, 2, 1], 'only the halves that were asked for');
  assert.deepEqual([shape(on)[1], shape(on)[2], on.s[3].name], [[[10, 12, 20]], [[30, 34, 0]], 'Effects']);
  assert.deepEqual(heard_(), [[30, 34, 0], [60, 63, 5]]);
  assert.deepEqual([source.a / TICKS, source.b / TICKS].map(Math.round), [3, 8], 'the marks are as they were');
  const seen_ = (n) => call('premiere_clips', { timeline: all_of, tracks: n });
  const pair = (await seen_(['V3', 'A4'])).tracks;
  assert.deepEqual(pair.map((t) => [t.track, t.name, t.clips.map((c) => [c.start, Math.round(c.from * 10) / 10])]), [['V3', 'V3', [[30, 0]]], ['A4', 'Effects', [[30, 0], [60, 5]]]]);
  assert.deepEqual(pair[0].clips[0].linked, [pair[1].clips[0].clip]);
  // A graphic keeps its words on another track; a pair moves together; the ids of a moved one still work in the same list
  const card = await call('premiere_template', { timeline: all_of, template: 'Bike Specs', lines: ['Tarmac', '7 kg'], at: 70, seconds: 2 });
  assert.match(card.track, /^V\d$/, JSON.stringify(card));
  const [{ clips: [card_] }] = (await seen_([card.track])).tracks.map((t) => ({ clips: t.clips.filter((c) => c.start === 70) }));
  const moved = await change({ do: 'move', clip: pair[0].clips[0].clip, at: 40 }, { do: 'move', clip: card_.clip, track: `V${on.v.length + 1}`, at: 50 }, { do: 'switch', clip: card_.clip, on: false }, { do: 'level', clip: pair[1].clips[1].clip, db: -9 });
  assert.equal(moved.done, 4, JSON.stringify(moved));
  const top = on.v.at(-1).all[0];
  assert.deepEqual([top.a / TICKS, top.b / TICKS, top.disabled, top.words.map((w) => JSON.parse(w).textEditValue)], [50, 52, true, ['Tarmac', '7 kg']]);
  assert.deepEqual(moved.new_ids, [{ change: 2, clip: card_.clip, now: top.nodeId }]);
  assert.deepEqual([shape(on)[2][0], heard_()], [[40, 44, 0], [[40, 44, 0], [60, 63, 5]]]);
  const after_ = (await seen_(['A4'])).tracks[0].clips;
  assert.deepEqual(after_.map((c) => c.db), [0, -9]);
  assert.match((await change({ do: 'move', clip: again_.added[0].clips[0], at: 80 })).refused, /fade or a transition/);
  assert.equal((await change({ do: 'remove', clip: after_[0].clip }, { do: 'remove', clip: after_[1].clip })).done, 2);
  assert.deepEqual([shape(on)[2], on.s[3].all.length, shape(on)[0]], [[], 0, was_[0]], 'its picture went with it, and the gap stayed');
  assert.match((await call('premiere_change', { timeline: 'id-0', changes: [{ do: 'name', track: 'V1', name: 'x' }] })).refused, /copy you made/);
  assert.match((await change({ do: 'place', item: broll, track: 'V2', at: 20, from: -1, seconds: 2 })).refused, /less than 0/);
  // Trimmed at either side, the picture alone too, which is how a hole is filled; and the empty tracks go
  const [long_, last_] = (await change({ do: 'place', item: broll, track: 'V2', sound_track: 'A4', at: 100, from: 10, seconds: 5 }, { do: 'place', item: broll, track: 'V2', at: 107, from: 30, seconds: 5 })).new_ids.map((n) => n.clips);
  assert.deepEqual((await seen_(['V2'])).black.at(-1), [105, 107]);
  const cut_ = await change({ do: 'trim', clip: long_[0], at: 102 }, { do: 'trim', clip: long_[0], end: 107, alone: true });
  assert.equal(cut_.done, 2, JSON.stringify(cut_));
  assert.deepEqual([shape(on)[1].slice(-2), heard_()], [[[102, 107, 12], [107, 112, 30]], [[102, 105, 12]]]);
  assert.equal((await seen_(['V2'])).black.at(-1)[1], 102, 'the hole is filled');
  assert.match((await change({ do: 'trim', clip: long_[0], end: 108 })).refused, /is on V2 there/);
  assert.match((await change({ do: 'trim', clip: last_[0], end: 160 })).refused, /change 1, trim/, 'past the end of its source');
  assert.equal((await change({ do: 'level', clip: long_[1], db: -3 })).done, 1, 'and nothing is locked by that');
  const full = [on.v, on.s].map((k) => k.filter((t) => t.all.length).length), before_ = [on.v.length, on.s.length];
  assert.equal((await change({ do: 'tidy' }, { do: 'name', track: 'V1', name: 'Main' })).done, 2);
  assert.deepEqual([[on.v.length, on.s.length], on.v[0].name], [full, 'Main']);
  assert.notDeepEqual(before_, full, 'there were some');
  const saves = its_own.saved, { request: to_save } = await call('premiere_save');
  assert.equal(its_own.saved, saves, 'not before the yes');
  const saved_ = await press(to_save, true);
  assert.deepEqual([saved_.state, its_own.saved, saved_.result.saved], ['done', saves + 1, its], JSON.stringify(saved_));
  assert.ok(existsSync(saved_.result.backup));

  // open_edit opens it in Premiere too, for a yes, with the project's own Premiere project in front
  const { request: asks } = await call('open_edit', { project: mine.id, in: 'premiere' });
  assert.ok(asks);
  const opened = await press(asks, true);
  assert.equal(opened.state, 'done', JSON.stringify(opened));
  assert.equal(opened.result.file, its);
  assert.equal(app.project, its_own);
  // One shoot's own Premiere project, opened from Home as AnySync made it: its timelines get their subtitles, and it isn't saved
  const single = join(shoot, 'Premiere', 'Shoot.prproj');
  mkdirSync(dirname(single), { recursive: true }); mkdirSync(join(shoot, 'XML'), { recursive: true });
  writeFileSync(join(shoot, 'XML', 'Shoot multicam.xml'), '<xmeml/>');
  writeFileSync(single, gzipSync('<PremiereData><Sequence ObjectUID="1"/></PremiereData>'));
  writeFileSync(join(dir, 'shoots.json'), JSON.stringify({ folders: [dirname(shot_folder), dir] }));
  writeFileSync(join(shoot, 'shoot.json'), JSON.stringify({ format: 'shoot', version: 1, name: 'Shoot', started: { ts: Date.now() }, takes: [], devices: [] }));
  let its_key;
  for (let i = 0; !its_key; i++) { assert.ok(i < 100, 'the shoot never showed'); its_key = (await (await fetch(`${home}api/state`)).json()).shoots.find((x) => x.has_edit && x.name === 'Shoot')?.key; await new Promise((ok) => setTimeout(ok, 200)); }
  const press_open = () => fetch(`${home}api/shoots/${its_key}/open`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ what: 'edit' }) });
  closed = true;
  await new Promise((ok) => setTimeout(ok, 5500));
  assert.equal((await press_open()).status, 200);
  await until(() => readFileSync(clicked, 'utf8').trim().endsWith(single));
  app.openDocument(single);
  film(add('Shoot - Auto cut', null, app.project.sequences)); film(add('Shoot - Everything in sync', null, app.project.sequences));
  app.project.activeSequence = app.project.sequences[0];
  const alone = app.project, had = captions.length;
  closed = false;
  await until(() => captions.length === had + 2);
  await until(() => alone.activeSequence === alone.sequences[0]);
  assert.deepEqual(captions.slice(had).map(([id]) => id).sort(), [alone.sequences[0].sequenceID, alone.sequences[1].sequenceID].sort());
  assert.equal(alone.saved, 0);
  // Once it has been saved over it is the person's, and is only opened
  utimesSync(single, new Date(), new Date(Date.now() + 600000));
  await new Promise((ok) => setTimeout(ok, 1000));
  assert.equal((await press_open()).status, 200);
  await new Promise((ok) => setTimeout(ok, 4000));
  assert.equal(captions.length, had + 2);

  await post('api/connector/switch', { premiere: false });
  assert.deepEqual(await names(), []);
  assert.deepEqual(errors, []);
  console.log(`All right. ${ran.length} scripts reached the stand-in. Pictures: ${pictures}`);
} finally {
  service.kill();
  await browser.close();
  rmSync(dir, { recursive: true, force: true });
  rmSync(elsewhere, { recursive: true, force: true });
}
