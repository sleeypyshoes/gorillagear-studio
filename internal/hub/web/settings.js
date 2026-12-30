// The one Settings: what is for everything first, then a page for each part. It opens at the part someone came from.
import { aiPage } from './ai.js';
import { behavePage } from './behave.js';
import { connectPage } from './connect.js';
import { copyPage } from './copy-setup.js';
import { hireRows } from './hire.js';
import { allDevices } from './letin.js';
import { esc } from './page.js';
import { partSettings, partsSay } from './part-settings.js';
import { pluginsPage } from './plugins.js';
import { practising } from './practice.js';
import { missingClips } from './rescue.js';
import { updateRow } from './update.js';

// rows are Studio's own settings, for the search. A part says which it has (part-settings.js), and words stand in until it has.
// The parts use these ids too: see README.md, "One Settings", before changing one.
export const ENTRIES = [
  { id: 'machine', name: 'This machine', all: true, say: 'The look, updates, and what’s installed.', parts: [{ app: 'piprompter', pi: true }],
    rows: [['Colours', 'theme look dark light midnight purple blue'], ['GORILLAGEAR Studio', 'version update go back about github'], ['Show me how', 'practice help guide'], ['Hire links', 'gorillagear kit'], ['What’s installed', 'apps versions prompter multicam anysync']], words: 'battery shut down restart reboot power' },
  { id: 'devices', name: 'Wi-Fi and devices', all: true, say: 'What this machine is connected to, and who may use it.', parts: [{ app: 'piprompter' }, { app: 'multicam', running: true }],
    rows: [['Use from other devices', 'phone tablet ipad laptop address network'], ['PIN', 'sign in lock security password'], ['Your Raspberry Pi', 'link other machine computer address']], words: 'wi-fi network hotspot bluetooth controller clicker pedal keyboard' },
  { id: 'copy', name: 'Copy my setup', all: true, say: 'Set Studio up once, and have it the same on every device you connect.', rows: [['Kept the same', 'sync same settings every device copy setup'], ['Hiring a device out, or giving it away?', 'take accounts keys off sign out remove sell rent']], words: 'copy setup transfer move new computer keys accounts' },
  { id: 'storage', name: 'Storage', all: true, say: 'Where your shoots are kept, and how much room is left.', parts: [{ app: 'piprompter' }],
    rows: [['Shoots folder', 'folders drive ssd where kept'], ['Where projects are kept', 'projects folder place videos documents find files move'], ['Clips coming in', 'ingest import copy card camera wifi'], ['Rescue footage', 'recover lost deleted formatted corrupted card clips repair broken video']], words: 'space clear drive usb card room' },
  { id: 'after', name: 'After filming', all: true, say: 'What happens to the footage once you stop.', parts: [{ app: 'piprompter' }],
    rows: [], words: 'automatic manual copy card reader camera ftp delivery upload google drive send computer sync edit' },
  { id: 'accounts', name: 'Accounts and AI', all: true, say: 'Each account is entered once, for everything. All of it is optional.', parts: [{ app: 'piprompter' }],
    rows: [['Connected AIs', 'claude chatgpt gemini connector assistant'], ['How Claude behaves', 'brief chatty talk quiet silent recording instructions from now on'], ['Editing in Premiere', 'claude connector'], ['Keys and local AI', 'api key claude gemini openai ollama'], ['Sound services', 'assemblyai auphonic key']], words: 'google drive sign in transcript tidy' },
  { id: 'plugins', name: 'Plug-ins', all: true, wide: true, say: '', rows: [['Added plug-ins', 'plugin add on remove'], ['Built in features', 'switch off feature'], ['Build a plug-in with AI', 'make plugin']] },
  { id: 'prompter', name: 'Prompter', say: 'How the script looks and moves.', parts: [{ app: 'piprompter' }], rows: [], words: 'text size font mirror glass colours eye-line lines voice follow speech hey studio phone tablet' },
  { id: 'sound', name: 'Sound', say: 'Your microphone, your headphones and the clean copy.', parts: [{ app: 'piprompter' }], rows: [], words: 'microphone headphones speaker level audio noise clean loudness breaths sound check' },
  { id: 'cameras', name: 'Cameras and lights', say: 'Everything on a stand: add it, name it, take it off.', parts: [{ app: 'multicam' }, { app: 'piprompter' }], rows: [['On your other machine too', 'use them here carry over copy set-up move pi laptop']], words: 'camera add sony dji light battery record usb webcam' },
  { id: 'sync', name: 'Sync and edit', say: 'What the finished edit is made for.', parts: [{ app: 'anysync' }], rows: [['Which Premiere do you edit with?', 'editor premiere pro version'], ['What do you edit sound in?', 'sound editor audition reaper voiceover audio session']], words: 'proxies proxy subtitles template project folder graphics card' },
];
// Not in the list: the clips coming in, a page of Projects.
export const CLIPS = { id: 'clips', name: 'Clips coming in', say: 'From a card, or from a camera over Wi-Fi.', parts: [{ app: 'piprompter' }] };

const OPENS = { prompter: 'prompter', cameras: 'cameras', lights: 'cameras', podcast: 'sound', sync: 'sync', editor: 'accounts', projects: 'storage' };
const PAGES = { prompter: 'Prompter', cameras: 'Cameras', lights: 'Room', podcast: 'Podcast', sync: 'Sync', editor: 'Editor', projects: 'Projects', clips: 'clips' };
export const entryOf = (id) => ENTRIES.find((e) => e.id === id);

/** Goes to Settings: at an entry, or at the one for the page someone was on. */
export function toSettings(ui, id = '') {
  if (ui.page === 'settings' && !id) { ui.setOpen = false; ui.find = ''; return; } // pressed again: on a phone, back to the list
  if (ui.page !== 'settings') ui.from = ui.page;
  const at = entryOf(id) ? id : OPENS[ui.page];
  Object.assign(ui, { page: 'settings', set: at || 'machine', setOpen: !!at, find: '', step: 0, more: false });
}

// ---- Rows

export const row = (title, text, control = '') => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600">${title}</p>${text ? `<p class="m" style="font-size:14px">${text}</p>` : ''}</div>${control}</div>`;
const ask = (id, label, value, hint, button) => `<form class="ask" data-ask="${id}"><input class="field" id="${id}" aria-label="${label}" value="${esc(value)}" placeholder="${hint}" autocomplete="off" spellcheck="false"><button class="b">${button}</button></form>`;
const card = (title, rows) => (rows ? `<section class="panel card"><h2>${title}</h2>${rows}</section>` : '');
const toggle = (what, on, name) => `<button class="sw" data-do="${what}" aria-pressed="${on}" aria-label="${name}"><span class="track"></span><span class="swt">${on ? 'On' : 'Off'}</span></button>`;
const web = (url) => (/^https:\/\//.test(url || '') ? url : '');

function pinRows(p, ui) {
  const asking = ui.setPin || p.broken;
  const text = p.broken ? 'Its file is missing or damaged, so no other device can get in. Set a PIN to put that right.'
    : !p.chosen ? 'Choose whether other devices need one to use this machine.'
      : p.on ? `It’s ${esc(p.pin)}. Each device enters it once, for every part.` : 'Worth it on Wi-Fi you share, or on a machine you hire out.';
  const control = asking ? ask('newpin', 'New PIN', '', '4 to 8 numbers', 'Set')
    : !p.chosen ? '<div style="display:flex;gap:8px"><button class="b" data-do="pinoff">No PIN</button><button class="b" data-do="newpin">Set a PIN</button></div>'
      : `<div style="display:flex;gap:8px">${p.on ? '<button class="b q" data-do="newpin">Change it</button>' : ''}${toggle('pinon', p.on, 'PIN')}</div>`;
  return row('PIN', text, control);
}

// The year in Premiere's name. The list runs to next year, and keeps a later one that is already saved.
function premiere(here) {
  const last = Math.max(new Date().getFullYear() + 1, here.premiere);
  const years = Array.from({ length: last - 2020 + 1 }, (_, i) => last - i);
  return `<select class="field pick-one" id="premiere" aria-label="Which Premiere do you edit with?"><option value="0"${here.premiere ? '' : ' selected'}>Not sure</option>${years.map((y) => `<option value="${y}"${y === here.premiere ? ' selected' : ''}>${y}</option>`).join('')}</select>`;
}

// Left alone, it is whichever is on this machine
function soundEditor({ editors: e }) {
  const name = (id) => e.all.find((x) => x.id === id).name;
  return `<select class="field pick-one" id="soundeditor" aria-label="What do you edit sound in?"><option value=""${e.chosen ? '' : ' selected'}>${e.here.length && !e.chosen ? `${name(e.sound)}, as it’s here` : 'Whichever is here'}</option>${e.all.map((x) => `<option value="${x.id}"${x.id === e.chosen ? ' selected' : ''}>${x.name}</option>`).join('')}</select>`;
}

function installed({ picked: m, switcher }) {
  const place = m.kind === 'pi' ? 'the Pi' : 'this computer';
  return (switcher && `<div class="set">${switcher}</div>`) + m.apps.map((a) => {
    const meta = a.installed ? [a.version, a.busy.includes('recording') ? 'Recording' : a.busy.includes('prompting') ? 'Prompting' : a.running ? 'Open' : ''].filter(Boolean).join(' · ') || 'Installed'
      : a.available ? `Not on ${m.here || m.kind === 'pi' ? place : 'that computer'} yet` : `Not out for ${m.kind === 'pi' ? 'the Pi' : m.kind === 'mac' ? 'Mac' : m.kind === 'windows' ? 'Windows' : 'this system'} yet`;
    return row(esc(a.name), esc(a.what || ''), `<span class="m">${esc(meta)}</span>${!a.installed && web(a.repo) ? `<a class="b" href="${esc(web(a.repo))}" target="_blank" rel="noopener noreferrer">See it on GitHub</a>` : ''}`);
  }).join('');
}

// The cameras and lights on two machines (setup.go): one uses them at a time, and the set-up goes along.
function usedCard(here, ui) {
  if (practising || !here.apps.find((a) => a.id === 'multicam')?.installed) return '';
  const s = here.setup, title = 'On your other machine too', mine = here.here ? 'This machine' : esc(here.machine.called || here.machine.name);
  if (!s) return card(title, row('Set them up once', 'Link your two machines, and your cameras, lights and scenes come along to the other one.', here.settings ? '<button class="b" data-do="entry" data-to="devices" data-find="link">Link them</button>' : ''));
  const other = esc(s.here ? s.other || 'the other machine' : s.name), moving = ui.moving || s.moving;
  const button = `<button class="b p" data-do="usehere"${moving ? ' disabled' : ''}>${moving ? 'Bringing them over' : 'Use them here'}</button>`;
  const notes = (s.here && ui.brought || []).map((n) => row(esc(n), '')).join('');
  if (s.needs === 'pin') {
    return card(title, row('The other machine has to know this one', 'Your cameras’ passwords and your lights’ keys go along, so they are only sent after a PIN. Turn on the PIN there, in Settings, Wi-Fi and devices, then enter it here. After that you can turn it off again.', here.settings ? ask('linkpin', 'The other machine’s PIN', '', 'PIN', 'Sign in') : ''));
  }
  if (s.needs === 'update') return card(title, row('Studio on the other machine needs an update', 'Then your cameras, lights and scenes can come along.'));
  const trouble = s.error ? row(esc(s.error), '') : '';
  if (!s.turn) return card(title, row('Each has cameras and lights of its own', `Bring them together and use them here. ${other === 'the other machine' ? 'The other machine' : other} then lets go of them, until you press this there.`, button) + trouble + notes);
  if (s.here) return card(title, row(`${mine} uses the cameras and lights`, `To use them on ${other}, press “Use them here” on it. Everything you set up comes along.`) + trouble + notes);
  return card(title, row(`${other} uses the cameras and lights`, 'Use them here and everything set up there comes along. Not in the middle of a recording.', button) + trouble + notes);
}

// ---- What Studio itself has in each entry. The parts' own settings follow it.

const own = {
  machine(c) {
    const { here } = c, themes = ['midnight', 'purple', 'dark', 'blue', 'light'];
    return card('Studio', row('Colours', 'The same in every part.', `<div class="seg" role="group" aria-label="Colours">${themes.map((t) => `<button class="b" data-do="theme" data-to="${t}" aria-pressed="${here.theme === t}">${t[0].toUpperCase() + t.slice(1)}</button>`).join('')}</div>`)
      + (updateRow(here, row) || row(`GORILLAGEAR Studio ${esc(here.version)}`, ''))
      + (practising ? '' : row('Show me how', 'Practise on a made-up shoot. Nothing of yours is touched.', '<button class="b" data-do="showme">Start</button>'))
      + hireRows(here, row)
      + row('Free and open source', 'Made by GORILLAGEAR, built with Claude.', '<a class="b" href="https://github.com/sleeypyshoes/gorillagear-studio" target="_blank" rel="noopener">See it on GitHub</a>'))
      + card('What’s installed', installed(c));
  },
  devices({ here, other, ui, beside }) {
    const s = here.settings;
    if (!s) return '<p>Who may use this machine is set on the machine itself. The devices that joined in are on Home.</p>';
    return card('Phones, tablets and computers', row('Use from other devices', `Open Studio in a browser on your phone, tablet or laptop, at ${esc(here.machine.name)}.local:${esc(location.port || 80)}`, toggle('net', here.open_to_network, 'Use from other devices'))
      + pinRows(s.pin, ui)
      + row(here.machine.kind === 'pi' ? 'Your computer' : 'Your Raspberry Pi', other?.error ? esc(other.error) : other ? `Linked to ${esc(other.machine.called || other.machine.name)}. Your projects and the prompter’s settings are the same on both.` : 'Link it to see both machines here.', (practising || other?.machine ? '' : '<button class="b p" data-do="finddevice">Find it</button>') + ask('link', 'Address of the other machine', s.link?.replace('http://', ''), here.machine.kind === 'pi' ? '192.168.1.20' : 'autocue.local', 'Link') + (s.link && !practising ? `<button class="b q" data-do="takeoff" data-id="other" data-name="${esc(other?.machine?.name || 'the other machine')}">Take it off</button>` : ''))
      + (other?.error?.includes('wants its PIN') ? row('The other machine’s PIN', 'You’ll find it in Settings there.', ask('linkpin', 'The other machine’s PIN', '', 'PIN', 'Sign in')) : '')
      + beside.map((m) => row(esc(m.label), m.off ? esc(m.asleep === 'busy' ? 'Connected. It’s too busy to answer just now.' : m.asleep ? 'Connected, but Studio isn’t open on it now.' : m.error) : 'Connected. Its projects and settings are its own.', `<button class="b q" data-do="takeoff" data-id="${esc(m.id)}" data-name="${esc(m.label)}" aria-label="Take ${esc(m.label)} off">Take it off</button>`)).join(''))
      + (practising || !here.joined?.length ? '' : `<section class="panel card"><h2>Devices that joined in</h2><div class="set">${allDevices(here, null, ui)}</div></section>`);
  },
  copy: (c) => (practising ? '<p>Not in the practice. Leave it first.</p>' : copyPage(c)),
  storage({ here }) {
    const s = here.settings;
    const rescue = practising ? '' : card('Footage', row('Clips coming in', 'From a card, or from a camera over Wi-Fi. They’re in Projects.', '<button class="b" data-do="page" data-to="clips">Open</button>') + row('Rescue footage', 'Lost clips, and videos that won’t play.', '<button class="b" data-do="rsgo">Open</button>'));
    if (!s) return `<p>Your folders are chosen on the machine itself.</p>${rescue}`;
    return card('Shoots', s.folders.map((f) => row(esc(f.path), f.there ? 'Your shoots are kept here.' : 'Not there right now. Is the drive plugged in?', `<button class="b q" data-do="forget" data-path="${esc(f.path)}">Take off the list</button>`)).join('')
      + row(s.folders.length ? 'Another folder' : 'Shoots folder', 'A folder your shoots are kept in.', ask('shoots', 'Shoots folder', '', here.machine.kind === 'windows' ? 'D:\\Shoots' : '~/Videos/Shoots', 'Add')))
      + card('Projects', row('Where projects are kept', s.projects ? `New projects get a folder each in ${esc(s.projects)}. The ones you have stay where they are.` : 'New projects get a folder each beside the prompter’s recordings. Choose a place that is easier to find.',
        ask('projectsplace', 'Where projects are kept', '', here.machine.kind === 'windows' ? 'D:\\GORILLAGEAR Studio' : '~/Movies/GORILLAGEAR Studio', 'Keep them here')))
      + rescue;
  },
  accounts({ connector, ai, ui }) {
    return `${connectPage(connector, ui)}<div class="jobs"><h2>Jobs that run on their own</h2><p class="m">Some features work with no chat open, such as tidying your takes while the machine finishes a shoot. They need a key for an AI, or a local one. Most people can leave this.</p><button class="b" data-do="keys" aria-expanded="${ui.keys}">${ui.keys ? 'Hide it' : 'Set up keys and local AI'}</button></div>`
      + (!ui.keys ? '' : ai?.error ? `<p>${esc(ai.error)}</p>` : aiPage(ai, ui));
  },
  plugins: ({ plugins, ui, ai, here }) => pluginsPage(plugins, ui, ai, here.here),
  cameras: ({ here, ui }) => usedCard(here, ui),
  sync: ({ here }) => card('Your editor', row('Which Premiere do you edit with?', 'On the computer you edit on. Your edits are then made to open in it.', premiere(here))
    + row('What do you edit sound in?', 'An edit with sound only, such as a voiceover, is then made to open in it.', soundEditor(here))),
};

// ---- The page

function results(q) {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean), has = (text) => words.every((w) => text.toLowerCase().includes(w));
  const parts = partSettings();
  const found = ENTRIES.map((e) => {
    const mine = parts.filter((p) => p.entry === e.id);
    const all = [...e.rows.map(([name, more]) => ({ name, words: more })), ...mine];
    const hits = all.filter((s) => has(`${s.name} ${s.words}`));
    if (!hits.length && has(`${e.name} ${e.words || ''}`)) hits.push({ name: `Everything in ${e.name}`, all: true });
    return hits.length ? card(e.name, hits.map((s) => `<button class="hit" data-do="entry" data-to="${e.id}" data-find="${s.all ? '' : esc(s.name)}">${esc(s.name)}<span aria-hidden="true">›</span></button>`).join('')) : '';
  }).join('');
  return `<div class="set-hd"><h2 class="j">Search</h2><p class="m" role="status">${found ? 'Press one to go to it.' : 'Nothing has those words in it. Try a shorter one.'}</p></div>${found}`;
}

const parts = (e, here) => `<div id="setsay">${partsSay(e, here)}</div><div id="setframes"></div>`;

export function settingsPage(c) {
  const { ui, here } = c, q = ui.find.trim(), e = entryOf(ui.set) || ENTRIES[0];
  const how = ui.behave && e.id === 'accounts' && !q; // a page of its own, in place of the rest
  const items = (all) => ENTRIES.filter((x) => !!x.all === all).map((x) => `<button data-do="entry" data-to="${x.id}"${x === e && !q ? ' aria-current="page"' : ''}>${x.name}<span aria-hidden="true">›</span></button>`).join('');
  return `<div id="setpage" class="set-page${ui.setOpen || q ? ' open' : ''}"><nav class="set-list" aria-label="Settings"><p>For everything</p>${items(true)}<p>For each part</p>${items(false)}</nav>
<div class="set-body${e.wide && !q ? ' wide' : ''}"><div id="setfound"${q ? '' : ' hidden'}>${q ? results(q) : ''}</div><div id="setown"${q ? ' hidden' : ''}>${how ? behavePage(c.connector, ui, c.projects) : `<button class="b set-up" data-do="allsettings">All settings</button>${e.say ? `<div class="set-hd"><h2 class="j">${e.name}</h2><p class="m">${e.say}</p></div>` : ''}${own[e.id]?.(c) || ''}`}</div><div id="setparts"${q || how ? ' hidden' : ''}>${parts(e, here)}</div></div></div>`;
}

export const clipsPage = (here) => `<div class="set-body"><div id="setparts">${parts(CLIPS, here)}</div>${practising ? '' : missingClips()}</div>`;

/** The top of the page: its name, the way back to where someone was, and the search. */
export const settingsTop = (ui) => `<h1 class="j">Settings</h1>${PAGES[ui.from] ? `<button class="b set-back" data-do="setback">${ui.from === 'clips' ? 'Back to the clips' : `Back to ${PAGES[ui.from]}`}</button>` : ''}<input class="field set-find" id="find" type="search" aria-label="Search every setting" placeholder="Search every setting" autocomplete="off" spellcheck="false">`;

