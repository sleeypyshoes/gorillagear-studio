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
const fresh = () => ({
  since: Date.now(), opened: '', looked: '',
  theme: themes.includes(asked) ? asked : 'midnight', premiere: 0, open: false,
  folders: [{ path: 'Practice shoots', there: true }],
  pin: { on: false, chosen: true, pin: '', devices: [] },
  features: [feature('piprompter', 'PiPrompter', 'captions', 'Live captions'), feature('multicam', 'Multicam', 'switching', 'Live switching'), feature('multicam', 'Multicam', 'monitoring', 'Monitoring tools')],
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

const state = () => ({ machine: { name: 'your-computer', kind: 'computer' }, here: true, linked: false, looking: true, version: 'practice',
  apps: [{ ...app('piprompter', 'PiPrompter', 'A teleprompter that follows your voice'), remote: '/remote' }, app('multicam', 'Multicam', 'See, record and switch all your cameras'), app('anysync', 'AnySync', 'Lines up your footage and sound')],
  shoots: [shoot()], status, theme: made.theme, premiere: made.premiere, open_to_network: made.open, settings: { link: '', folders: made.folders, pin: made.pin } });

function settings(change) {
  if ('theme' in change) made.theme = change.theme;
  if ('premiere' in change) made.premiere = change.premiere;
  if ('open_to_network' in change) made.open = change.open_to_network;
  if ('add_shoots' in change || 'link' in change) refuse();
  if ('remove_shoots' in change) made.folders = made.folders.filter((f) => f.path !== change.remove_shoots);
  return {};
}

/** Answers what the page would have asked the hub. Anything not listed is refused. */
export async function answer(path, send) {
  const [, , what, id, act] = path.split('/');
  if (path === '/api/state') return state();
  if (path === '/api/plugins') return { features: made.features.map((f) => ({ ...f })), plugins: made.plugins.map((p) => ({ ...p })) };
  if (path === '/api/ai') return { error: 'This is where you’d add your own AI. Leave the practice first.' };
  if (path === '/api/connector') return { error: 'This is where you’d connect the AI you already use. Leave the practice first.' };
  if (path === '/api/settings') return settings(send);
  if (what === 'apps' && act === 'open') { made.opened = id; return {}; }
  if (what === 'shoots' && act === 'open') { made.looked = send.what; return {}; }
  if (what === 'plugins' && act === 'switch') { made.plugins.find((p) => p.id === id).on = send.on; return {}; }
  if (what === 'plugins' && act === 'remove') { made.plugins = made.plugins.filter((p) => p.id !== id); return {}; }
  if (what === 'features' && path.endsWith('/switch')) { made.features.find((f) => f.app === id && f.id === act).on = send.on; return {}; }
  return refuse();
}
