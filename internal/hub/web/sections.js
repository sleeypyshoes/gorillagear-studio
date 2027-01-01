// The parts of the suite as sections of this page. Each is still a program of its own, with its own page on its own port, shown
// here in a frame: one that stops takes nothing else with it. The frames stay where they are when another section is looked at.
import { icon, px } from './art.js';
import { lightsBar } from './looks.js';
import { linksOut } from './links.js';
import { esc, visit } from './page.js';
import { practising } from './practice.js';

export const SECTIONS = [
  { id: 'prompter', name: 'Prompter', app: 'piprompter', icon: 'piprompter' },
  { id: 'cameras', name: 'Cameras', app: 'multicam', icon: 'multicam' },
  { id: 'lights', name: 'Room', app: 'multicam', icon: 'light', go: 'lights' },
  { id: 'sync', name: 'Sync', app: 'anysync', icon: 'anysync' },
];
const PICTURE = { prompter: 'prompter', cameras: 'cameras', lights: 'lights', sync: 'sync' };
export const sectionOf = (page) => SECTIONS.find((s) => s.id === page);
export const appSection = (app) => SECTIONS.find((s) => s.app === app)?.id;

const TRIES = 2; // times a part that stopped is started again by itself
const frames = new Map(); // name -> { el, url, state: 'starting' | 'open' | 'stopped', why, tries }
const ALLOW = 'autoplay; clipboard-write; fullscreen; gamepad; screen-wake-lock; window-management';

/** With a second screen on Windows the controller is the presenter's, for the prompter there. The prompter's own pages see to that
 * themselves, and need window-management for it: without that a page in a frame isn't told of the second screen. */
const twoScreens = () => /Windows/.test(navigator.userAgent) && window.screen.isExtended === true;
const padsFor = (app) => (app === 'multicam' && twoScreens() ? ALLOW.replace(' gamepad;', '') : ALLOW);

/** Which frame a section shows. The prompter has two: its own screen, and the remote that runs it. */
const frameName = (s, ui) => (s.app === 'piprompter' ? `piprompter-${ui.way}` : s.app);

/** Whether the script goes to the other screen, where there are two: it does until this one is picked, and the last pick is kept. */
const onOther = () => localStorage.getItem('script-screen') !== 'this';

/** Which screen that is. The prompter counts the main one as 1. Its corner is at 0, but for a taskbar or a Dock. */
function scriptScreen() {
  const near = (n) => n >= 0 && n < 200, mine = near(window.screen.availLeft ?? 0) && near(window.screen.availTop ?? 0) ? 1 : 2;
  return twoScreens() && onOther() ? 3 - mine : mine;
}

/** Whether the section on the page is there to be seen. */
export const sectionOpen = (ui) => { const f = frames.get(frameName(sectionOf(ui.page), ui)); return !!f && f.state === 'open' && !!f.loaded; };

function tellFrame(f, message) {
  if (f?.el && f.state === 'open') f.el.contentWindow?.postMessage({ type: 'studio', ...message }, new URL(f.url).origin);
}

/** What the section's part of the page says until its frame is there, and the prompter's own bar. */
export function sectionPage(s, ui, here) {
  const a = here.apps.find((x) => x.id === s.app), f = frames.get(frameName(s, ui));
  const say = (title, text, buttons = '', mark = px(PICTURE[s.id], 6)) => `<section class="sec-say" role="status">${mark}<h1 class="j">${title}</h1><p class="m">${text}</p><div class="opts">${buttons}</div></section>`;
  const again = '<button class="b p" data-do="secagain">Try again</button>';
  const own = here.windows ? `<button class="b" data-do="secown" data-app="${s.app}">Open it in its own window</button>` : '';
  let body = '';
  if (practising) body = say(`${s.name} opens here.`, 'In real use, that is. The practice has nothing behind it.');
  else if (!a?.installed) body = say(`${s.name} isn’t on this machine.`, here.here ? 'Run the Studio installer again and tick it.' : 'It is added on the machine itself.');
  else if (!a.framed) body = say(`${s.name} needs an update.`, 'This version only opens in its own window.', own);
  else if (f?.state === 'stopped') body = say(`${s.name} stopped.`, esc(f.why || 'The rest of Studio carries on.'), again + own);
  else if (f?.state !== 'open') body = say(`Opening ${s.name}`, 'The first time takes a few seconds.', '', s.id === 'lights' ? undefined : px(PICTURE[s.id], 6, true));
  if (s.id === 'lights') return lightsBar('lights') + body;
  if (s.app !== 'piprompter' || !a?.installed) return body;
  const way = (id, name) => `<button data-do="way" data-to="${id}" aria-pressed="${ui.way === id}">${name}</button>`;
  const other = here.windows && twoScreens() ? `<button class="b" data-do="script" data-swap="1">${onOther() ? 'On this screen' : 'On the other screen'}</button>` : '';
  const screen = here.here ? `<button class="b" data-do="script">${icon.full}<span>Script full screen</span></button>${other}` : '';
  const where = `<button class="b" data-do="whereto">${icon.tablet || icon.full}<span>Choose screens</span></button>`;
  return `<div class="sec-bar"><div class="seg two-up" role="group" aria-label="Which one"><span class="thumb" style="transform:translateX(${ui.way === 'remote' ? 100 : 0}%)" aria-hidden="true"></span>${way('prompter', 'Prompter')}${way('remote', 'Remote')}</div><div class="opts">${where}${screen}</div></div>${body}`;
}

async function open(name, s, ui, { call, show }) {
  const f = frames.get(name) || { tries: 0 };
  Object.assign(f, { state: 'starting', why: '', loaded: false });
  frames.set(name, f);
  try {
    const { url } = await call(`/api/apps/${s.app}/section`, { view: s.app === 'piprompter' ? ui.way : '' });
    if (!/^http:\/\//.test(url)) throw new Error('That address wasn’t understood.');
    f.url = url;
    f.state = 'open';
    if (!f.el) {
      f.el = document.createElement('iframe');
      f.el.allow = padsFor(s.app);
      f.el.name = 'studio'; // how the page in it knows where it is (in-studio.js in each app)
      f.el.title = s.name;
      f.el.dataset.name = name;
      f.el.addEventListener('load', () => { f.loaded = true; arrange(ui, true); });
    }
    f.el.src = url;
    if (!f.el.isConnected) document.getElementById('frames').append(f.el); // after its address, as an empty frame would say it has loaded
  } catch (e) { f.state = 'stopped'; f.why = e.message; }
  show();
}

function drop(name) {
  const f = frames.get(name);
  if (!f) return;
  f.el?.remove();
  frames.delete(name);
}

// A part's own Settings button opens Studio's, at that part (README.md, "One Settings").
let toEntry = () => {};
addEventListener('message', (e) => {
  if (e.data?.type !== 'studio-open') return;
  const f = [...frames.values()].find((x) => x.el && x.el.contentWindow === e.source && !x.el.hidden);
  if (f && new URL(f.url).origin === e.origin) toEntry(String(e.data.settings || ''), String(e.data.find || ''));
});

let shown = '', went = '';
let roomAt = ''; // where the 3D room is, for the Room page. A Pi's own screen has none: it is too much for it to draw
/** Shows the one frame that belongs to the page, and tells each whether it is looked at: one that isn't can rest.
    ui.go is where in it to go, once. It waits until the frame can hear it. */
function arrange(ui, loaded = false) {
  const s = sectionOf(ui.page), name = s ? frameName(s, ui) : '', once = s && frames.get(name)?.loaded ? ui.go : '', go = once || s?.go || '';
  if (once || !s) ui.go = '';
  for (const [n, f] of frames) if (f.el) f.el.hidden = n !== name || f.state !== 'open';
  if (loaded || shown !== name || went !== go) {
    for (const [n, f] of frames) tellFrame(f, n === name ? { shown: true, go, settings: true, links: linksOut(), room: roomAt } : { shown: false });
    if (!loaded && name) frames.get(name)?.el?.focus();
  }
  shown = name;
  went = go;
}

/** After every drawing of the page: opens what is looked at, and starts a part again that has stopped. */
export function sectionsDrawn(ui, here, tools) {
  toEntry = tools.settings;
  if (practising || !here) return;
  roomAt = here.here && here.machine.kind === 'pi' ? '' : `/room/?for=shoot${here.hire ? '' : '&hire=0'}`;
  for (const [name, f] of frames) {
    const a = here.apps.find((x) => name.startsWith(x.id));
    if (f.state !== 'open') continue;
    if (a?.running) { f.away = 0; if (Date.now() - (f.since ||= Date.now()) > 60000) f.tries = 0; continue; }
    f.away = (f.away || 0) + 1; // one missed answer isn't a stop
    if (f.away < 6) continue;
    Object.assign(f, { away: 0, since: 0 });
    if (f.tries++ < TRIES) f.state = 'again'; else { f.state = 'stopped'; f.why = ''; }
  }
  const s = sectionOf(ui.page);
  if (s) {
    const a = here.apps.find((x) => x.id === s.app), name = frameName(s, ui), f = frames.get(name);
    if (a?.installed && a.framed && (!f || f.state === 'again')) open(name, s, ui, tools);
  }
  arrange(ui);
}

export const sectionActions = ({ ui, call, show, say, openApp }) => ({
  way: (d) => { ui.way = d.to; localStorage.setItem('way', d.to); show(); },
  secagain: () => { const s = sectionOf(ui.page); drop(frameName(s, ui)); show(); },
  secown: (d) => openApp(d.app, 'window'),
  // The script on a screen of its own. The remote takes its place here, so that nothing is on two screens at once. In the app on a
  // phone there is only this screen: the prompter takes it over, and its Home button comes back.
  script: async (d) => {
    try {
      if (d.swap) localStorage.setItem('script-screen', onOther() ? 'this' : 'other');
      const { url } = await call('/api/apps/piprompter/open', { mode: 'fullscreen', view: 'prompter', screen: scriptScreen() });
      if (url) { visit(url); return; }
      ui.way = 'remote';
      drop('piprompter-prompter');
      if (frames.get('multicam')?.el && frames.get('multicam').el.allow !== padsFor('multicam')) drop('multicam'); // opened before the screen was plugged in
      say('The script is on its own screen. F11 or the mouse at the top brings it back to a window.');
    } catch (e) { say(e.message); }
  },
});
