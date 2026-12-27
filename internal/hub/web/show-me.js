// Show me how: the button, the offer the first time, and in the practice (practice.js) the strip that says what to do next.
// Each step watches for what it asked to happen.
import { px } from './art.js';
import { esc } from './page.js';
import { finished, made, practiceAddress, practising, startAgain } from './practice.js';

const SEEN = 'showMeSeen';
const remembered = () => { try { return localStorage.getItem(SEEN); } catch { return '1'; } }; // no memory: don't ask every time
const at = { step: 0, since: Date.now(), card: '', shown: '' };

// In the menu down the side, or on a phone behind More along the bottom.
const menu = (page) => `.nav [data-to=${page}], .nav.low [data-do=more][aria-expanded=false]`;
// In Settings, a phone shows the list or what is open in it, one at a time.
const opened = (ui, id) => ui.page === 'settings' && ui.set === id && ui.setOpen;
const entry = (ui, id, what) => (ui.page !== 'settings' ? menu('settings') : opened(ui, id) ? what : `.set-list [data-to=${id}], .set-page.open .set-up`);
const STEPS = [
  { title: 'Follow your latest shoot', done: () => made.looked === 'edit',
    want: () => (finished() === 1 ? '[data-what=edit]' : ''),
    say: () => (finished() === 1 ? 'It’s ready, and each camera’s cuts are filled in. Press Open the edit.' : 'After filming, your clips are lined up and made into an edit. You can watch it here, or leave it to get on.') },
  { title: 'Everything in one menu', done: () => !!made.opened, want: () => '.nav [data-to=prompter]',
    say: () => `${made.looked ? 'In real use, your editing app would open now. ' : ''}The prompter, cameras, lights and lining up your footage are all in the menu. Press Prompter.` },
  { title: 'Add a plug-in', done: () => made.plugins.some((p) => p.on), want: (ui) => entry(ui, 'plugins', '[data-do=switch]'),
    say: (ui) => (opened(ui, 'plugins') ? 'Switch on Take clock. You can also describe one of your own, and have an AI make it.' : `Plug-ins add things Studio doesn’t do yet. ${ui.page === 'settings' ? 'Press Plug-ins.' : 'They’re in Settings, with everything else you set up. Press Settings.'}`) },
  { title: 'Use it from your phone', done: () => made.open, want: (ui) => entry(ui, 'devices', '[data-do=net]'),
    say: (ui) => (opened(ui, 'devices') ? 'Switch on Use from other devices. Your phone or tablet on the same Wi-Fi can then open this page.' : ui.page === 'settings' ? 'Press Wi-Fi and devices.' : 'Press Settings.') },
];

const button = (does, name, main) => `<button class="b${main ? ' p' : ''}" data-do="${does}">${name}</button>`;
const cards = {
  welcome: () => `<div class="sm-parts">${px('prompter')}${px('cameras')}${px('lights')}${px('sync')}</div><h2 class="j">Welcome to Studio</h2><p>Your prompter, cameras, lights and synced footage, in one place. Try it with a made-up shoot first. It takes about a minute, and nothing of yours is touched.</p><p class="m">You can come back to it any time: Show me how<span class="sm-short"> (the question mark)</span>, at the top.</p>
<div class="sm-buttons">${button('showme', 'Show me how', true)}${button('smfolder', 'Choose my shoots folder')}${button('smclose', 'Skip')}</div>`,
  end: () => `${px('tick', 4)}<h2 class="j">That’s all there is to it</h2><dl><dt>Home</dt><dd>Your latest shoot</dd><dt>The menu</dt><dd>Prompter, Cameras, Lights and Sync</dd><dt>Settings</dt><dd>Everything you set up, for every part, with a search</dd></dl><p class="m">Prompter, Cameras and Sync each have their own Show me how too.</p>
<div class="sm-buttons">${button('smleave', 'Leave practice', true)}${button('smagain', 'Go through it again')}${button('smclose', 'Look around')}</div>`,
};

export const showMe = {
  button: () => (practising ? '' : `<button class="b q sm-open" data-do="showme" title="Show me how: practise on a made-up shoot" aria-label="Show me how"><span class="sm-long">Show me how</span><span class="sm-short" aria-hidden="true">?</span></button>`),

  /** The first time, on the machine itself, while there is nothing to show. */
  offer(here) {
    if (practising || at.card || !here.here || here.shoots.length || remembered()) return;
    localStorage.setItem(SEEN, '1'); // asked once, however it is closed
    at.card = 'welcome';
  },

  /** Moves on once a step has happened. Called before each drawing of the page. */
  check() {
    if (!practising || at.card || Date.now() - at.since < 400) return;
    if (STEPS[at.step]?.done()) showMe.next();
  },
  next() {
    at.step++;
    at.since = Date.now();
    if (at.step === STEPS.length) at.card = 'end';
  },

  html(ui) {
    const step = STEPS[at.step];
    const strip = practising ? `<aside class="coach" id="coach" aria-live="polite"><span class="coach-pill">Practice. Made-up shoot</span><div class="coach-words"><p>${step ? `<small class="m">${at.step + 1} of ${STEPS.length}</small> ` : ''}<b>${step ? step.title : 'Look around'}</b></p><p>${esc(step ? step.say(ui) : 'Try anything you like. None of this is real.')}</p></div><div class="coach-buttons">${step ? '<button class="b q" data-do="smskip">Skip</button>' : ''}<button class="b" data-do="smleave">Leave practice</button></div></aside>` : '';
    return { strip, card: at.card ? `<div class="sm-cover" id="showme"><section class="panel sm-card" role="dialog" aria-modal="true" aria-label="Show me how">${cards[at.card]()}</section></div>` : '' };
  },

  /** After the page is drawn: points at what to press, and keeps the keyboard inside a card. */
  drawn(el, ui) {
    el.classList.toggle('practice', practising);
    const step = practising && !at.card && STEPS[at.step], want = step && step.want(ui);
    if (want) for (const b of el.querySelectorAll(want)) b.classList.add('sm-want');
    // on a small screen it can be further down the page: go to it once, then leave the scrolling to the person
    if (want && at.shown !== want) for (const b of el.querySelectorAll(want)) if (b.offsetParent) { b.scrollIntoView({ block: 'center' }); at.shown = want; }
    if (!want) at.shown = '';
    const card = el.querySelector('#showme');
    for (const part of el.children) part.inert = !!card && part !== card;
    if (card && !card.contains(document.activeElement)) card.querySelector('button').focus();
  },

  does: (ui, show) => ({
    showme: () => { location.assign(practiceAddress(document.getElementById('hub').dataset.ggTheme)); },
    smleave: () => { location.assign('/'); },
    smskip: () => { showMe.next(); show(); },
    smclose: () => { at.card = ''; show(); },
    smfolder: () => { at.card = ''; ui.page = 'settings'; ui.set = 'storage'; ui.setOpen = true; show(); document.getElementById('shoots')?.focus(); },
    smagain: () => { startAgain(); Object.assign(at, { step: 0, since: Date.now(), card: '' }); ui.page = 'home'; show(); },
  }),
};

addEventListener('keydown', (e) => { if (e.key === 'Escape') document.querySelector('#showme [data-do=smclose]')?.click(); });
