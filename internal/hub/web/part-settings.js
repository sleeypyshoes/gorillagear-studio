// A part's own settings, shown inside Studio's Settings. Each part draws its own, in a frame that is as tall as they are, so that
// they look like the rest of the page. What Studio and a part say to each other is in README.md, "One Settings".
import { linksOut } from './links.js';
import { esc } from './page.js';
import { practising } from './practice.js';

const NAMES = { piprompter: 'Prompter', multicam: 'Cameras', anysync: 'Sync' };
const TALLEST = 20000, PATIENCE = 12000; // an older version of a part never answers
const frames = new Map(); // app -> { el, url, state: 'starting' | 'open' | 'stopped' | 'old', why, height, loaded }
let wanted = [], entry = '', find = '', told = '', redraw = () => {}, goTo = () => {};

/** Every setting the parts have said they have, for the search. Remembered, so that it works before a part is open. */
export function partSettings() {
  return Object.keys(NAMES).flatMap((app) => {
    try { return JSON.parse(localStorage.getItem(`settings.${app}`) || '[]').map((s) => ({ ...s, app })); } catch { return []; }
  });
}

const canShow = (app, here) => {
  const a = here.apps.find((x) => x.id === app);
  return a?.installed && a.framed && (here.here || app !== 'anysync' && !a.here_only);
};

/** Which parts have settings in an entry, on this machine. */
export const partsOf = (e, here) => (e.parts || []).filter((p) => (!p.pi || here.machine.kind === 'pi') && (!p.running || here.apps.find((a) => a.id === p.app)?.running)).map((p) => p.app);

/** What is said in place of a part's settings that aren't there. */
export function partsSay(e, here) {
  if (practising) return e.parts && !e.all ? '<p class="m">In real use, its settings are here. The practice has nothing behind it.</p>' : '';
  return partsOf(e, here).map((app) => {
    const a = here.apps.find((x) => x.id === app), f = frames.get(app), name = NAMES[app];
    const line = (text, button = '') => `<section class="panel part-say" role="status"><p>${text}</p>${button}</section>`;
    const open = `<button class="b" data-do="page" data-to="${{ piprompter: 'prompter', multicam: 'cameras', anysync: 'sync' }[app]}">Open ${name}</button>`;
    if (!a?.installed) return e.all ? '' : line(`${name} isn’t on this machine.`);
    if (!canShow(app, here)) return line(a.framed ? `${name}’s settings are changed on the machine itself.` : `${name} needs an update before its settings can show here.`);
    if (f?.state === 'stopped') return line(esc(f.why || `${name} stopped.`), `<button class="b" data-do="partagain" data-app="${app}">Try again</button>`);
    if (f?.state === 'old') return line(`${name} needs an update before its settings can show here. Until then they are inside ${name}.`, open);
    return f?.height === undefined ? line(`Getting ${name}’s settings`) : '';
  }).join('');
}

async function open(app, call) {
  const f = { state: 'starting' };
  frames.set(app, f);
  try {
    const { url } = await call(`/api/apps/${app}/section`, { view: app === 'piprompter' ? 'remote' : '' });
    if (frames.get(app) !== f) return; // left in the meantime
    if (!/^http:\/\//.test(url)) throw new Error('That address wasn’t understood.');
    const box = document.getElementById('setframes');
    if (!box) { frames.delete(app); return; }
    f.url = url;
    f.state = 'open';
    f.el = Object.assign(document.createElement('iframe'), { name: 'studio', title: `${NAMES[app]} settings`, allow: 'clipboard-write; microphone' });
    f.el.dataset.app = app;
    f.el.addEventListener('load', () => {
      f.loaded = true;
      tell(true);
      setTimeout(() => { if (frames.get(app) === f && f.height === undefined) { f.state = 'old'; f.el.remove(); redraw(); } }, PATIENCE);
    });
    f.el.src = `${url}${url.includes('?') ? '&' : '?'}settings=${encodeURIComponent(entry)}`;
    box.append(f.el);
  } catch (e) { f.state = 'stopped'; f.why = e.message; }
  redraw();
}

const post = (f, message) => { if (f.loaded && f.state === 'open') f.el.contentWindow?.postMessage(message, new URL(f.url).origin); };

function tell(again) {
  const now = JSON.stringify([entry, find, wanted]);
  if (!again && now === told) return;
  told = now;
  for (const [app, f] of frames) post(f, wanted.includes(app) ? { type: 'studio', shown: true, settings: entry, find, links: linksOut() } : { type: 'studio', shown: false });
  seen();
}

/** Which of a frame can be seen, so that what a part lays over its page (a question, a message) is where the person is looking. */
let waiting = false;
function seen() {
  if (waiting || !frames.size) return;
  waiting = true;
  requestAnimationFrame(() => {
    waiting = false;
    for (const [app, f] of frames) {
      if (!f.el || !wanted.includes(app)) continue;
      const r = f.el.getBoundingClientRect(), top = Math.max(0, -r.top);
      post(f, { type: 'studio-view', top, height: Math.max(0, Math.min(innerHeight, r.bottom) - Math.max(0, r.top)) });
    }
  });
}
addEventListener('scroll', seen, { passive: true });
addEventListener('resize', seen);

addEventListener('message', (e) => {
  if (e.data?.type !== 'studio-settings' && e.data?.type !== 'studio-open') return;
  const [app, f] = [...frames].find(([, x]) => x.el && x.el.contentWindow === e.source) || [];
  if (!f || new URL(f.url).origin !== e.origin) return;
  if (e.data.type === 'studio-open') { goTo(String(e.data.settings || ''), String(e.data.find || '')); return; }
  const height = Math.round(Number(e.data.height));
  if (height >= 0 && height <= TALLEST && height !== f.height) {
    const first = f.height === undefined;
    f.height = height;
    f.el.style.height = `${height}px`;
    if (first) redraw();
    seen();
  }
  const at = Number(e.data.at); // where the setting that was looked for is, or the form that a press there opened
  if (at >= 0 && wanted.includes(app)) { scrollTo({ top: f.el.getBoundingClientRect().top + scrollY + at - innerHeight / 3 }); find = ''; }
  if (Array.isArray(e.data.has)) {
    const text = (x, most) => String(x ?? '').slice(0, most);
    localStorage.setItem(`settings.${app}`, JSON.stringify(e.data.has.slice(0, 300).map((s) => ({ entry: text(s?.entry, 20), name: text(s?.name, 80), words: text(s?.words, 300) }))));
  }
});

/** After every drawing of the page. e is the entry that is open, if one is. */
export function partsDrawn(e, here, { call, show, settings, find: looked }) {
  redraw = show;
  goTo = settings;
  const box = document.getElementById('setframes');
  for (const [app, f] of frames) if (!box || f.el && !f.el.isConnected && f.state === 'open') frames.delete(app); // Settings was left, and its frames with it
  if (!box || !e || practising) { told = ''; return; }
  if (looked) find = looked;
  entry = e.id;
  wanted = partsOf(e, here).filter((app) => canShow(app, here));
  for (const app of wanted) if (!frames.has(app)) open(app, call);
  for (const [app, f] of frames) if (f.el) { f.el.hidden = !wanted.includes(app); // one with no height yet stays: hidden, it couldn't measure itself
    f.el.style.order = wanted.indexOf(app); }
  tell(false);
}

export const partActions = (show) => ({ partagain: (d) => { frames.get(d.app)?.el?.remove(); frames.delete(d.app); show(); } });
