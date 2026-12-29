// Projects: one video each, with its parts in order, and the page for sorting recordings into them.
import { practising } from './practice.js';
import { icon, px } from './art.js';
import { binActions, binPage } from './bin.js';
import { many, organiser, picture } from './organise.js';
import { esc, visit } from './page.js';

const KINDS = { camera: 'To camera', voiceover: 'Voiceover, sound only', freestyle: 'Freestyle', interview: 'Interview' };
const NEW = 'new'; // "A new part", in the menu
const count = (n, one, many = one + 's') => `${n} ${n === 1 ? one : many}`;
const post = (project, part = '') => `/api/projects/${encodeURIComponent(project)}${part && `/parts/${encodeURIComponent(part)}`}`;

// ---- Days, each written as 2026-12-27. The hub counts a late night as the day it began, to match it to a plan.
// The words here go by the clock.

const date = (day) => new Date(`${day}T12:00:00`);
const dayOf = (ts) => { const d = new Date(ts); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
function dayName(day) {
  const today = dayOf(Date.now());
  const away = Math.round((date(day) - date(today)) / 864e5);
  if (away === 0) return 'today';
  if (away === 1) return 'tomorrow';
  if (away === -1) return 'yesterday';
  if (Math.abs(away) < 7) return date(day).toLocaleDateString([], { weekday: 'long' });
  return date(day).toLocaleDateString([], { day: 'numeric', month: 'long', ...(day.slice(0, 4) === today.slice(0, 4) ? {} : { year: 'numeric' }) });
}
const capital = (s) => s[0].toUpperCase() + s.slice(1);
const clock = (ts) => new Date(ts).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
const when = (r) => `${capital(dayName(dayOf(r.started)))} at ${clock(r.started)}`;
const list = (names) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`);
const facts = (r) => [r.clips && count(r.clips, 'clip'), r.takes && count(r.takes, 'take'), r.cameras && count(r.cameras, 'camera')].filter(Boolean).join(', ');

const toSort = (data) => data.loose.filter((l) => !l.older);
const open = (data) => data.projects.filter((p) => !p.archived);
const isFilming = (data, project, part) => data.filming?.project === project.id && data.filming.part === part.id;

// How a part is getting on, from the work on its recordings.
function progress(part, data, project) {
  if (isFilming(data, project, part)) return { text: 'On the prompter now', mark: 'var(--accent-text)' };
  if (!part.recordings.length) return { text: part.day ? `Planned for ${dayName(part.day)}` : 'Still to record', quiet: true };
  const some = (...states) => part.recordings.some((r) => states.includes(r.status));
  if (some('stopped', 'cutoff', 'damaged')) return { text: 'Needs a look', warn: true };
  if (some('footage')) return { text: 'Needs a timeline', warn: true };
  if (some('working', 'queued')) return { text: 'Being worked on', mark: 'var(--accent-text)' };
  return { text: `Recorded ${list([...new Set(part.recordings.map((r) => dayName(dayOf(r.started))))])}`, tick: true };
}

function state(p) {
  const mark = p.tick ? `<span style="color:var(--ok)">${icon.tick}</span>` : p.warn ? `<span style="color:var(--warn)">${icon.warn}</span>` : p.mark ? `<span class="spot" style="background:${p.mark}"></span>` : '';
  return `<span class="pj-state${p.quiet ? ' m' : ''}">${mark}<span>${esc(p.text)}</span></span>`;
}

// A scene as Multicam has it now, or as it was when it was chosen.
const sceneOf = (p, ui) => p.scene && ((Array.isArray(ui.scenes) && ui.scenes.find((s) => s.id === p.scene.id)) || p.scene);
// The same for a look: how the lights are, and nothing else.
const lookOf = (p, ui) => p.look && (ui.looks?.find((l) => l.id === p.look.id) || p.look);
const still = (s) => (s?.picture ? `<img class="pj-still" src="/api/scenes/${encodeURIComponent(s.id)}/pictures/${encodeURIComponent(s.picture)}?${encodeURIComponent(s.saved)}" alt="" loading="lazy">` : '<span class="pj-still"></span>');

const field = (id, label, inner) => `<div class="pj-field"><label for="${id}">${label}</label>${inner}</div>`;
const option = (value, name, picked) => `<option value="${esc(value)}"${picked ? ' selected' : ''}>${esc(name)}</option>`;
const title = (text, under) => `${text === 'Projects' ? `<div class="titled">${px('projects', 4)}` : ''}<div class="pj-title"><h1 class="j">${text}</h1>${under ? `<p class="m">${under}</p>` : ''}</div>${text === 'Projects' ? '</div>' : ''}`;
const add = (id, label, hint, button, main) => `<form class="ask pj-add" data-ask="${id}"><input class="field" id="${id}" aria-label="${label}" placeholder="${hint}" maxlength="80" autocomplete="off"><button class="b${main ? ' p' : ''}">${button}</button></form>`;

// ---- The pages

export const projectsPage = (now) => pages(now) + (now.data?.projects ? player(now.data, now.ui) : '');
function pages({ data, ui, here, linked, org }) {
  if (!data) return '';
  if (data.error) return title('Projects') + `<p>${esc(data.error)}</p>`;
  if (ui.kept) return binPage(ui);
  if (ui.sorting) return sortPage(data, ui);
  const project = data.projects.find((p) => p.id === ui.project);
  if (project && ui.editing) return editPage(project, data, ui, here);
  return project ? orderPage(project, data, ui, here, org) : allPage(data, linked, ui, here, org);
}

const filmed = (p) => p.parts.filter((x) => x.recordings.length).length;
const summary = (p) => (!p.parts.length ? 'No parts yet' : filmed(p) === p.parts.length ? (p.parts.length === 1 ? 'Its one part is recorded' : `All ${p.parts.length} parts recorded`) : `${filmed(p)} of ${count(p.parts.length, 'part')} recorded`);

// Files that haven't followed the folders on the page yet: something has them open, or one couldn't be moved
function followBar(data) {
  const f = data.following || {}, by = f.waiting, failed = f.failed || [];
  if (!by && !failed.length) return '';
  const head = by ? `Moved here. Its files follow when ${esc(by)} is closed` : `${failed.length === 1 ? 'One folder’s files' : 'Some files'} are still where they were`;
  const words = by ? `Nothing is lost, and you can carry on. Studio moves the files by itself once ${esc(by)} has let go of them.`
    : `Nothing is lost. ${failed.map((x) => esc(x)).join(' ')}`;
  return `<section class="panel pj-bar" aria-label="Files that haven’t moved yet"><span style="color:var(--warn);display:flex">${icon.warn}</span><div class="pj-words"><h2>${head}</h2><p class="m" aria-live="polite">${words}</p></div><button class="b" data-do="pjfollow">Try now</button></section>`;
}

function sortBar(data) {
  const n = toSort(data).length;
  return n ? `<section class="panel pj-bar" aria-label="Recordings with no part"><span style="color:var(--warn);display:flex">${icon.warn}</span><div class="pj-words"><h2>${n === 1 ? '1 recording has no part yet' : `${n} recordings have no part yet`}</h2><p class="m">${n === 1 ? 'It’s safe. It just needs' : 'They’re safe. They just need'} a place in a video.</p></div><button class="b" data-do="pjsort">Sort ${n === 1 ? 'it' : 'them'}</button></section>` : '';
}

// A project's own folder is on this machine (carried on a drive, or fetched) and the project isn't in the list
function foundBar(data) {
  return (data.found || []).map((f) => `<section class="panel pj-bar" aria-label="A project found in a folder"><div class="pj-words"><h2>${esc(f.name)} is in a folder here</h2><p class="m">It has ${count(f.parts.length, 'part')} and isn’t in your projects yet.${f.folder ? ` ${esc(f.folder)}` : ''}</p></div><div class="pj-buttons"><button class="b" data-do="pjfound" data-id="${esc(f.id)}">Add it</button><button class="b q" data-do="pjdismiss" data-id="${esc(f.id)}" aria-label="Dismiss ${esc(f.name)}">Dismiss</button></div></section>`).join('');
}

function shared(s, linked) {
  const it = !linked ? 'the other machine' : linked.kind === 'pi' ? 'the Pi' : esc(linked.name); // nobody knows its name while it's off
  if (s.error) return `${esc(s.error)} You can carry on here, and your changes go across when it’s back.`;
  return s.at ? `These are the same on this machine and ${it}. Recordings stay where they are.` : `Checking what’s on ${it}…`;
}

// The projects kept in the person's own cloud too, so every device they sign in on has them
function cloudBar(c, here, ui) {
  const own = here?.here; // turned on and off on the machine itself
  if (!c) {
    if (!own) return '';
    return `<section class="panel pj-bar" aria-label="Projects in the cloud"><div class="pj-words"><h2>Have your projects on every device</h2><p class="m">Keeps your projects, parts and running orders in your own Google Drive, so they are there wherever you open Studio. Recordings stay where they are.</p>${ui.cloudError ? `<p class="m" aria-live="polite">${esc(ui.cloudError)}</p>` : ''}</div><button class="b" data-do="pjcloud" data-on="1">Turn on</button></section>`;
  }
  const others = c.devices || [];
  // Not signed in to Google yet: the next step is offered right here, on the machine itself
  const d = c.error && c.drive && !c.drive.signed_in ? c.drive : null;
  if (d) {
    const off = own ? '<button class="b q" data-do="pjcloud">Turn off</button>' : '';
    const wrong = ui.cloudError || d.problem ? `<p class="m" aria-live="polite">${esc(ui.cloudError || d.problem)}</p>` : '';
    const [say, buttons] = !own ? ['Sign in to Google Drive on that machine itself, on its Projects page.', '']
      : d.code ? [`On your phone or this computer, open <a href="${esc(d.url)}" target="_blank" rel="noopener">${esc(d.url.replace(/^https?:\/\/(www\.)?/, ''))}</a> and type this code: <strong class="pj-code">${esc(d.code)}</strong>. Choose your Google account there, and this page carries on by itself.`, `<button class="b q" data-do="pjdrivein">Get a new code</button>${off}`]
        : d.client ? ['Sign in to your Google account once on this device, and your projects go to your own Google Drive.', `<button class="b" data-do="pjdrivein">Sign in to Google</button>${off}`]
          : ['Google Drive hasn’t been set up on this device yet. It takes a few minutes, once: Settings has the steps, then come back here to sign in.', `<button class="b" data-do="pjdriveset">Set up Google Drive</button>${off}`];
    return `<section class="panel pj-bar" aria-label="Projects in the cloud"><div class="pj-words"><h2>${d.code ? 'Type this code at Google' : 'Sign in to Google Drive'}</h2><p class="m" aria-live="polite">${say}</p>${wrong}</div>${buttons ? `<div class="pj-buttons">${buttons}</div>` : ''}</section>`;
  }
  const words = c.error ? `${esc(c.error)} You can carry on here, and your changes go up when it works again.`
    : !c.at ? 'Checking your Google Drive…'
      : others.length ? `Your projects are in your Google Drive, the same here and on ${esc(list(others))}.`
        : 'Your projects are in your Google Drive. Turn this on, on your other devices, with the same Google sign-in, and they appear there.';
  // What was recorded here and isn't edited yet goes up too, for another device to take over: say when this one can be shut
  const s = c.shoots, sent = !s || c.error ? ''
    : s.sending ? `<p class="m" aria-live="polite"><strong>Sending ${esc(s.sending)} to your Google Drive${s.waiting ? `, and ${count(s.waiting, 'more recording')} after it` : ''}.</strong> Keep Studio open until it says it is there.</p>`
      : s.problem ? `<p class="m" aria-live="polite">What you recorded here couldn’t be sent just now: ${esc(s.problem)} It is tried again by itself.</p>`
        : s.up ? `<p class="m" aria-live="polite">${s.up === 1 ? 'The recording you made here is' : `The ${s.up} recordings you made here are`} in your Google Drive, without the cameras’ clips. Another device can take ${s.up === 1 ? 'it' : 'them'} over with Fetch from another device, and this one can be shut.</p>` : '';
  return `<section class="panel pj-bar" aria-label="Projects in the cloud"><div class="pj-words"><h2>On every device</h2><p class="m" aria-live="polite">${words}</p>${sent}</div>${own ? '<button class="b q" data-do="pjcloud">Turn off</button>' : ''}</section>`;
}

// What is beside a project's name: a dot for each of its parts
const partDots = (p, more = '') => (p.parts.length ? `<span class="pj-dots${more}" aria-hidden="true">${p.parts.map((x) => `<i class="${x.recordings.length ? 'on' : ''}"></i>`).join('')}</span>` : '');
const recPress = (r) => ({ attrs: `data-do="pjplay" data-rec="${esc(r.id)}" data-name="${esc(r.name)}"`, cls: 'pj-rec' });
const newest = (recs) => recs.reduce((a, b) => (b.started > a.started ? b : a));
// Playing one: a small player at the foot of the page, so nothing in the list moves. Its waveform is to press or drag along
const time = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, '0')}`;
function player(data, ui) {
  const h = ui.heard;
  if (!h) return '';
  const of = data.projects.flatMap((p) => p.parts.filter((x) => x.recordings.some((r) => r.id === h.rec)).map((x) => [p.name, x.name]))[0];
  const w = h.shape.map((v, i) => `<rect x="${i * 4}" y="${50 - Math.max(3, v / 2)}" width="2.6" height="${Math.max(6, v)}" rx="1"/>`).join(''), box = `viewBox="0 0 ${h.shape.length * 4} 100" preserveAspectRatio="none" aria-hidden="true"`;
  return `<section class="pj-heard" id="pj-heard" aria-label="Playing" style="--at:${(100 * h.at / h.of).toFixed(2)}%"><button class="b" data-do="pjpause" aria-label="${h.on ? 'Pause' : 'Carry on with'} ${esc(h.name)}">${h.on ? 'Pause' : 'Play'}</button><span class="pj-what"><strong>${esc(of ? of[1] : h.name)}</strong>${of ? `<span class="m">${esc(of[0])}</span>` : ''}</span><span class="pj-wave"><svg ${box}>${w}</svg><svg class="done" ${box}>${w}</svg><input type="range" min="0" max="${h.of}" step="0.1" value="${h.at}" data-pj="at" aria-label="Where in ${esc(h.name)}"></span><span class="m" id="pj-time">${time(h.at)} / ${time(h.of)}</span><button class="ic" data-do="pjhush" aria-label="Stop ${esc(h.name)}">${icon.shut}</button></section>`;
}
const playButton = (r) => `<button class="b pj-play" ${recPress(r).attrs} aria-label="Play ${esc(r.name)}">Play</button>`;

// A line of the list, whatever it is of
function line(x, data, org) {
  if (x.kind === 'project') return org.row(x, { press: { attrs: `data-do="pjopen" data-id="${esc(x.id)}"`, cls: 'pj-project' }, extra: org.o.q ? '' : partDots(x.of) });
  if (x.kind === 'recording') return org.row(x, { press: recPress(x.of), act: playButton(x.of) });
  if (x.kind === 'part') return org.row(x, { press: { attrs: `data-do="pjto" data-project="${esc(x.parent)}" data-part="${esc(x.id)}"` } });
  return org.row(x);
}
const foundRows = (found, data, org) => `<p class="m" role="status">${many(found.length, 'thing')} with “${esc(org.o.q.trim())}”</p>${org.list(found.map((x) => line(x, data, org)).join(''), 'Nothing has that in its name.')}`;
const FIND = 'Find a project, part or recording';

function allPage(data, linked, ui, here, org) {
  const at = org.get(ui.folder), top = !at, first = top && !data.projects.length && !data.folders?.length;
  const found = org.found();
  const rows = found ? foundRows(found, data, org) : org.list(org.sorted(at ? at.key : null).map((x) => line(x, data, org)).join(''), top ? 'Your projects are all in the Archive.' : 'Nothing in this folder yet. Drag projects here, or right-click for the menu.');
  // Recordings from before the first project aren't asked about, but they can be found, sorted, archived and deleted
  const others = !first && data.loose.length && !toSort(data).length ? '<button class="b q" data-do="pjsort">Recordings with no part</button>' : '';
  const kept = `<div class="pj-buttons onlysmall">${others}<button class="b q" data-do="bnopen" data-what="archive">Archive</button><button class="b q" data-do="bnopen" data-what="bin">Recycle bin</button></div>`;
  const device = ui.device ? deviceBar(ui) : fetchDoor(ui);
  const rest = !top || found ? '' : kept + device
    + (data.shared ? `<p class="m" style="font-size:14px">${shared(data.shared, linked)}</p>` : '')
    + cloudBar(data.cloud, here, ui)
    + (!first || !data.loose.length ? '' : `<p class="m" style="font-size:14px">You have ${count(data.loose.length, 'recording')} already. Once there’s a project, you can add them to it.</p>`);
  if (first) {
    return title('Projects', 'One project is one video. List its parts, record them on any day and in any order, and each recording goes to its place.')
      + fetchBar({ id: DEVICE }, ui) + foundBar(data) + add('pjnew', 'Name of the new project', 'Name of the video', 'Start a project', true) + rest;
  }
  return org.crumbs() + org.head(at ? 'folder' : 'project', at ? at.name : 'Projects', at ? esc(at.sub) : '')
    + followBar(data) + (top ? fetchBar({ id: DEVICE }, ui) + foundBar(data) + sortBar(data) : '') + org.tools(FIND, { adds: ['New project', 'project'] }) + rows + rest;
}

// What a part on this page says for itself isn't said again: only one that is up in another project, or one planned for today
function filmingBar(project, data) {
  const of = data.projects.find((p) => p.id === data.filming?.project), now = of?.parts.find((p) => p.id === data.filming.part);
  const bar = (head, words, buttons) => `<section class="panel pj-bar" aria-label="Recording today"><div class="pj-words"><h2>${head}</h2><p class="m">${words}</p></div><div class="pj-buttons">${buttons}</div></section>`;
  if (now) {
    return of.id === project.id ? '' : bar(`On the prompter: ${esc(now.name)}, in ${esc(of.name)}`, 'Every recording goes into this part until you finish, or until tonight.', '<button class="b" data-do="pjprompter">Open the prompter</button><button class="b" data-do="pjfinish">Finish</button>');
  }
  const next = project.parts.find((p) => p.day && [data.today, dayOf(Date.now())].includes(p.day) && !p.recordings.length);
  return next ? bar(`${esc(next.name)} is planned for today`, 'Record opens the prompter. Nothing records until you press Start there.', `<button class="b p" data-do="pjfilm" data-part="${esc(next.id)}">Record ${esc(next.name)}</button>`) : '';
}

// How far the fetching of this project from the linked machine has got, or how it ended
function fetchBar(project, ui) {
  const f = ui.fetch;
  if (!f || f.project !== project.id) return '';
  const from = f.device ? 'the other device' : 'the other machine';
  const mb = (n) => (n >= 1e9 ? `${(n / 1e9).toFixed(2)} GB` : `${Math.round(n / 1e6)} MB`);
  const far = f.going && f.total ? `<progress max="${f.total}" value="${f.done}" aria-label="Fetched so far"></progress><p class="m">${mb(f.done)} of ${mb(f.total)}${f.rate ? `, ${(f.rate / 1e6).toFixed(1)} MB a second` : ''}</p>` : '';
  const head = f.error ? 'It couldn’t be fetched' : f.going ? `Fetching from ${from}` : `Fetched from ${from}`;
  const next = f.device && !f.going && !f.error && f.taken ? ' Put the cameras’ cards in this machine, and it carries on from there.' : '';
  return `<section class="panel pj-bar" aria-label="Fetching" aria-live="polite"><div class="pj-words"><h2>${head}</h2><p class="m">${esc((f.error || f.said || '') + next)}</p>${far}</div>${f.going ? '' : '<button class="b q" data-do="pjfetched">OK</button>'}</section>`;
}

// The way in to fetching, shut: a bar of its own like the others on this page, so it is seen
function fetchDoor(ui) {
  return `<section class="panel pj-bar pj-door" aria-label="Fetch from another device">${px('tablet', 3)}<div class="pj-words"><h2>Recorded on another device?</h2><p class="m">Bring a shoot, its scripts and its edit here from a tablet, the Pi or another computer.</p></div><button class="b" data-do="pjdevice"${ui.fetch?.going ? ' disabled' : ''}>Fetch from another device</button></section>`;
}

// A shoot on a device that isn't the linked machine, such as a tablet that was out on location: find it, see what it has, fetch it
const DEVICE = '\u0000device';
function deviceBar(ui) {
  const d = ui.device;
  if (!d) return '';
  const words = '<h2>Fetch from another device</h2><p class="m">A shoot recorded on a tablet or another computer on this Wi-Fi. On that device, open the prompter, press Add a device, then Let them in, and keep Studio on its screen. What isn’t edited yet is carried on with here: afterwards, put the cameras’ cards in this machine.</p>';
  const found = d.looking ? '<p class="m" aria-live="polite">Looking for devices…</p>'
    : (d.devices || []).length ? `<div class="pj-buttons">${d.devices.map((x) => `<button class="b${d.from === x.address ? ' p' : ''}" data-do="pjthere" data-from="${esc(x.address)}">${esc(x.name)}</button>`).join('')}</div>`
      : `<p class="m" aria-live="polite">${esc(d.error || 'No other device was found. On it, has Let them in been pressed, under Add a device on the prompter? Is it on this Wi-Fi, with Studio on its screen? You can type the address it shows instead.')}</p>`;
  const typed = `<form class="ask pj-add" data-ask="pjaddress"><input class="field" id="pjaddress" aria-label="The device’s address" placeholder="Its address, such as 192.168.1.20" maxlength="80" autocomplete="off" inputmode="url"><button class="b">Look there</button></form>`;
  const t = d.there;
  const has = (x) => [x.unfinished && `${count(x.unfinished, 'recording')} to carry on with`, x.finished && `${count(x.finished, 'finished recording')}`].filter(Boolean).join(', ') || 'its scripts and edit';
  const there = d.asking ? '<p class="m" aria-live="polite">Asking what it has…</p>'
    : d.thereError ? `<p class="m" aria-live="polite">${esc(d.thereError)}</p>`
      : !t ? ''
        : !t.projects.length && !t.loose.finished && !t.loose.unfinished ? '<p class="m" aria-live="polite">It has nothing to fetch yet.</p>'
          : `<div class="pj-list" aria-live="polite">${t.projects.map((x) => `<div class="pj-rec"><span class="pj-words"><strong>${esc(x.name || 'A project')}</strong><span class="m">${has(x)}</span></span><button class="b" data-do="pjtake" data-project="${esc(x.id)}">Fetch</button></div>`).join('')}${t.loose.finished + t.loose.unfinished ? `<p class="m">${count(t.loose.finished + t.loose.unfinished, 'recording')} in no project.</p>` : ''}<div class="pj-buttons"><button class="b p" data-do="pjtake">Fetch everything</button></div></div>`;
  return `<section class="panel pj-bar" aria-label="Fetch from another device"><div class="pj-words">${words}${found}${typed}${there}</div><button class="b q" data-do="pjdevice">Close</button></section>`;
}

function orderPage(project, data, ui, here, org) {
  const at = data.kept?.[project.id]; // where its files are, for whoever is at the machine they are on
  const buttons = `${project.parts.some((p) => p.scene) ? '<button class="b" data-do="pjready">Get ready to record</button>' : ''}${project.parts.length ? `<button class="b${filmed(project) === project.parts.length ? ' p' : ''}" data-do="pjedit"${filmed(project) ? '' : ' disabled'}>Ready to edit</button>` : ''}`;
  const head = org.crumbs() + org.head('project', project.name, summary(project), buttons) + (at ? `<p class="m pj-kept">Its files are in ${esc(at)}</p>` : '') + fetchBar(project, ui);
  const found = org.found();
  if (found) return head + org.tools(FIND, { sorts: false }) + foundRows(found, data, org);
  const recs = (key) => org.inside(key).filter((x) => x.kind === 'recording'), rec = (x) => org.row(x, { cls: 'in', press: recPress(x.of), act: playButton(x.of) });
  const loose = recs(project.id), unplaced = loose.length ? `<h2>Not in a part yet</h2>${loose.map((x) => line(x, data, org)).join('')}` : '';
  if (!project.parts.length) {
    return head + `<div class="pj-list"><h2>Running order</h2><p class="m">What comes first in the video? Add each part, such as Intro, First ride and Verdict. You can change the order at any time.</p></div>` + add('pjadd', 'Name of the part', 'Name of the first part', 'Add it', true) + (unplaced && org.list(unplaced));
  }
  const part = (p, i) => `<div class="pj-part" id="part-${esc(p.id)}">${partRow(org.get(p.id), p, i, project, data, ui, org)}${ui.part === p.id ? `${recs(p.id).map(rec).join('')}${partOpen(p, i, project, data, ui, here)}` : ''}</div>`;
  return head + partDots(project, ' far') + filmingBar(project, data) + sortBar(data) + org.tools(FIND, { sorts: false })
    + org.list(`${project.parts.map(part).join('')}${unplaced}`) + add('pjadd', 'Name of the new part', 'Name of another part', 'Add a part');
}

// ---- Ready to edit

const partsOf = (project, want) => project.parts.filter((p) => p.recordings.some(want));

// The edit's file, and the programs on this machine that open it
function openBar(e, where, ui, here) {
  const { all, sound, here: has } = here.editors, able = (x) => !x.session || !!e.session?.endsWith(x.session);
  const sync = !e.sound_only && here.editors.sync;
  const wanted = e.sound_only ? [sound, 'premiere'] : ['premiere', 'resolve'];
  const open = here.folders ? all.filter((x) => wanted.includes(x.id) && has.includes(x.id) && able(x)).sort((a, b) => wanted.indexOf(a.id) - wanted.indexOf(b.id)) : [];
  const own = all.find((x) => x.session && able(x)), how = ui.opened || own || all.find((x) => x.id === 'premiere');
  const file = own && !ui.opened ? e.session : e.file;
  const said = ui.opened ? `${esc(ui.opened.editor)} is opening${ui.opened.steps ? `. ${esc(ui.opened.steps)}` : ' with your edit in it.'}` : `${esc(how.steps)}`;
  const also = own && !ui.opened ? ` For Premiere there is ${esc(e.file)}, in the same folder.` : '';
  return `<section class="panel pj-bar"><div class="pj-words"><h2>${esc(ui.opened ? ui.opened.file : file)}</h2><p class="m" aria-live="polite">${said}${where}.${also}</p></div><div class="pj-buttons">${sync ? '<button class="b p" data-do="pjsync">Open in AnySync</button>' : ''}${open.map((x, i) => `<button class="b${i || sync ? '' : ' p'}" data-do="pjinto" data-in="${x.id}">Open in ${esc(x.name)}</button>`).join('')}${here.folders ? '<button class="b" data-do="pjshow">Show the folder</button>' : ''}</div></section>`;
}

function editPage(project, data, ui, here) {
  const back = `<button class="b q pj-back" data-do="pjedited">${icon.back}${esc(project.name)}</button>`;
  const gaps = project.parts.filter((p) => !p.recordings.length), late = partsOf(project, (r) => r.new), e = project.edit;
  // Parts with no edit of their own get one first. The result then comes with the list of projects
  const work = data.edits?.[project.id], going = work && !work.done;
  if (going) ui.made = { making: work.parts };
  const waited = ui.made?.making?.length > 0, just = waited ? (work?.done && !work.problem ? work.report : null) : ui.made;
  const making = going ? `<section class="panel pj-bar" aria-live="polite"><div class="pj-words"><h2>Making the edit of ${esc(list(work.parts))} first</h2><p class="m">${work.parts.length === 1 ? 'It was' : 'They were'} recorded but not edited yet. The edit of the whole video follows by itself. You can carry on with something else.</p></div></section>` : '';
  const failed = waited && work?.done && work.problem ? `<p class="pj-warn">${icon.warn}<span>${esc(work.problem)}</span></p>` : '';
  const busy = going ? [] : partsOf(project, (r) => ['working', 'queued'].includes(r.status));
  const wait = making + failed + (busy.length ? `<p class="pj-warn">${icon.warn}<span>${esc(list(busy.map((p) => p.name)))} ${busy.length === 1 ? 'is' : 'are'} still being worked on. It’s best to wait for that.</span></p>` : '');
  const off = going ? ' disabled' : '';
  if (!e) {
    const missing = gaps.length ? `${count(gaps.length, 'part isn’t', 'parts aren’t')} recorded yet.` : 'Everything is recorded.';
    return back + title(missing, gaps.length ? esc(list(gaps.map((p) => p.name))) : '')
      + `<p class="m pj-say">${gaps.length ? 'You can start the edit now. Each missing part gets a marked gap, ready to fill later.' : 'Your parts go on one timeline, in your order, whichever day you recorded them.'}</p>${partDots(project, ' far')}${wait}<div class="pj-buttons"><button class="b p" data-do="pjmake"${off}>${gaps.length ? 'Start the edit now' : 'Make the edit'}</button><button class="b" data-do="pjedited">${gaps.length ? 'Keep recording' : 'Not yet'}</button></div>`;
  }
  const told = just ? [
    ...just.left.filter((l) => !gaps.some((p) => p.name === l.part)).map((l) => `${esc(l.part)} was left out. ${esc(l.why)}`),
    just.missing && `${count(just.missing, 'clip or sound', 'clips and sounds')} couldn’t be found on this machine. Your editing program will ask where ${just.missing === 1 ? 'it is' : 'they are'}.`,
  ].filter(Boolean).map((t) => `<p class="pj-warn">${icon.warn}<span>${t}</span></p>`).join('') : '';
  const where = e.folder ? ` It’s in ${esc(e.folder)}` : ' It’s in the Projects folder, beside your shoots';
  const more = late.length && !just ? `<section class="panel pj-bar"><div class="pj-words"><h2>Recorded since: ${esc(list(late.map((p) => p.name)))}</h2><p class="m">${late.length === 1 ? 'It comes as its own timeline, to put in its gap.' : 'Each comes as its own timeline, to put in its gap.'} The edit you’ve started isn’t touched.</p></div><button class="b p" data-do="pjmake"${off}>Add to my edit</button></section>` : '';
  return back + title('Your edit is ready.', `Made ${esc(dayName(dayOf(e.at)))} at ${clock(e.at)}`) + told + wait + more
    + openBar(e, where, ui, here)
    + (gaps.length ? `<p class="m pj-say">Still to record: ${esc(list(gaps.map((p) => p.name)))}. Record ${gaps.length === 1 ? 'it' : 'them'} when you like, then come back here.</p>` : '')
    + `<div><button class="b q pj-fresh" data-do="pjmake" data-fresh="true"${off}>Make a new edit of the whole video</button></div>`;
}

// One line: the arrow opens it, its newest recording plays from here, and a part with none is recorded from here
function partRow(x, p, i, project, data, ui, org) {
  const has = p.recordings.length > 0, id = esc(p.id), name = esc(p.name), up = isFilming(data, project, p), at = progress(p, data, project), is = ui.part === p.id;
  const last = has && newest(p.recordings);
  const lead = `<button class="pj-turn" data-do="pjpart" data-part="${id}" aria-expanded="${is}" aria-label="More about ${name}">${icon.open}</button>`;
  const play = has && !up ? `<button class="b pj-play1" data-do="pjplay" data-rec="${esc(last.id)}" data-name="${name}" aria-label="Play ${name}">Play</button>` : '';
  const act = up ? `<button class="b" data-do="pjprompter">Open the prompter</button><button class="b p" data-do="pjfinish">Finish</button>` : has ? '' : `<button class="b pj-film" data-do="pjfilm" data-part="${id}" aria-label="Record ${name}">Record</button>`;
  return org.row({ ...x, sub: '' }, { cls: [(at.warn || at.mark) && 'told', up && 'up'].filter(Boolean).join(' '), lead, num: String(i + 1), drawing: '', extra: state(at), act: play + act, press: { attrs: `data-do="pjpart" data-part="${id}" aria-expanded="${is}"`, cls: 'pj-name' } });
}
const partSub = (p, ui) => [KINDS[p.kind], p.script && 'with a script', p.scene && `scene: ${sceneOf(p, ui).name}`, p.look && `lights: ${lookOf(p, ui).name}`, !p.recordings.length && p.day && `planned for ${dayName(p.day)}`].filter(Boolean).join(', ');

/** The scenes to choose from, then the looks: this project's first, then the rest. */
function sceneField(p, project, ui, here) {
  if (!p.scene && !p.look && !here.apps.some((a) => a.id === 'multicam' && a.installed)) return '';
  const id = esc(p.id), all = Array.isArray(ui.scenes) ? ui.scenes : [], own = (s) => s.project === project.name;
  const first = (list) => [...list.filter(own), ...list.filter((s) => !own(s))], known = first(all), looks = first(ui.looks || []);
  const gone = p.scene && !known.some((s) => s.id === p.scene.id);
  const lost = p.look && !looks.some((l) => l.id === p.look.id), elsewhere = Array.isArray(ui.scenes) ? 'Not on this machine' : '';
  const chosen = (is, s) => (s.id ? p[is]?.id === s.id : !p.scene && !p.look);
  const tile = (s, picture, under = '', is = 'scene') => `<button class="pj-scene" data-do="pjscene" data-is="${is}" data-part="${id}" data-id="${esc(s.id)}" data-name="${esc(s.name)}" aria-pressed="${chosen(is, s)}">${picture}<strong>${esc(s.name)}</strong>${under && `<span class="m">${esc(under)}</span>`}</button>`;
  const light = (l, under) => tile(l, '', ['Lights only', under].filter(Boolean).join(', '), 'look');
  const tiles = known.length || looks.length || p.scene || p.look ? `<div class="pj-scenes">${tile({ id: '', name: 'Leave as it is' }, still())}${gone ? tile(p.scene, still(), elsewhere) : ''}${known.map((s) => tile(s, still(s), own(s) ? '' : s.project)).join('')}${lost ? light(p.look, elsewhere) : ''}${looks.map((l) => light(l, own(l) ? '' : l.project)).join('')}</div>` : '';
  const said = typeof ui.scenes === 'string' ? esc(ui.scenes) : !ui.scenes ? 'Looking for your scenes' : known.length || looks.length ? 'Recording this part sets it up by itself. A scene has the lights, gimbals and live camera; a look only the lights.' : 'A scene is your lights, gimbals and live camera, saved together. A look is only the lights. Set them how you like in Cameras, then save them there.';
  const set = sceneOf(p, ui) || lookOf(p, ui), shown = ui.more ?? !!set;
  return `<div class="pj-more"><button class="b q" id="more-${id}" data-do="pjmore" data-on="${shown ? '' : '1'}" aria-expanded="${shown}">${icon.open}More${set ? `<span class="m">Scene: ${esc(set.name)}</span>` : ''}</button></div>${shown ? `<div class="pj-field pj-scenefield" role="group" aria-labelledby="scene-${id}"><span class="pj-label" id="scene-${id}">Scene</span>${tiles}<div class="pj-buttons pj-scenenote"><p class="m pj-note">${said}</p>${known.length || looks.length || !ui.scenes ? '' : '<button class="b" data-do="pjcameras">Open Cameras</button>'}</div></div>` : ''}`;
}

// The two choices every recording has, wherever it is
const putAway = (r) => ['archive', 'delete'].map((to) => `<button class="b q" data-do="pjrec" data-to="${to}" data-rec="${esc(r.id)}" data-name="${esc(r.name)}" aria-label="${capital(to)} the recording from ${esc(when(r))}">${capital(to)}</button>`).join('');

// Its script, to read while its recording plays
const keyOf = (s) => `${s.source}/${s.filename}`;
function scriptWords(p, ui) {
  if (!p.script) return '';
  const w = ui.words?.of === keyOf(p.script) ? ui.words : null;
  return `<div class="pj-field pj-script"><span class="pj-label">What it says</span><div class="pj-said" tabindex="0" aria-label="The words of ${esc(p.script.title)}">${esc(w ? w.text ?? w.error : 'Getting its words')}</div><div><button class="b" data-do="pjscript" data-part="${esc(p.id)}">Edit the script</button></div></div>`;
}

function partOpen(p, i, project, data, ui, here) {
  const id = esc(p.id), last = i === project.parts.length - 1;
  const known = Array.isArray(ui.scripts) ? ui.scripts : [];
  const same = (s) => p.script && s.filename === p.script.filename && s.source === p.script.source;
  const scripts = p.script && !known.some(same) ? [p.script, ...known] : known;
  const script = p.kind !== 'camera' && p.kind !== 'voiceover' ? '' : field(`script-${id}`, 'Script', scripts.length
    ? `<select class="field" id="script-${id}" data-pj="script" data-part="${id}">${option('', 'No script chosen', !p.script)}${scripts.map((s) => option(JSON.stringify([s.title, s.filename, s.source]), s.title, same(s))).join('')}</select>`
    : `<p class="m pj-note" id="script-${id}">${esc(typeof ui.scripts === 'string' ? ui.scripts : ui.scripts ? 'PiPrompter has no scripts yet.' : 'Looking for your scripts')}</p>`);
  return `<div class="pj-open" id="open-${id}"><div class="pj-fields">${field(`name-${id}`, 'Name', `<input class="field" id="name-${id}" data-pj="name" data-part="${id}" value="${esc(p.name)}" maxlength="80" autocomplete="off">`)}${field(`kind-${id}`, 'Method', `<select class="field" id="kind-${id}" data-pj="kind" data-part="${id}">${Object.entries(KINDS).map(([k, name]) => option(k, name, k === p.kind)).join('')}</select>`)}${field(`day-${id}`, 'Planned for (optional)', `<input class="field" type="date" id="day-${id}" data-pj="day" data-part="${id}" value="${esc(p.day || '')}">`)}${script}</div>${scriptWords(p, ui)}${sceneField(p, project, ui, here)}<div class="pj-buttons">${p.recordings.length && !isFilming(data, project, p) ? `<button class="b" data-do="pjfilm" data-part="${id}">Record more</button>` : ''}<button class="b" data-do="pjmove" data-part="${id}" data-by="-1"${i ? '' : ' disabled'}>${icon.up}Move up</button><button class="b" data-do="pjmove" data-part="${id}" data-by="1"${last ? ' disabled' : ''}>${icon.down}Move down</button></div></div>`;
}

// ---- Sorting

// What the menus on a card say: what was picked by hand, or else the guess.
function picked(l, data, ui) {
  const mine = ui.picks[l.id];
  const at = mine || l.guess || { project: ui.project, part: '' };
  const project = data.projects.find((p) => p.id === at.project) || open(data)[0] || data.projects[0];
  const part = at.part === NEW || project.parts.some((p) => p.id === at.part) ? at.part : '';
  return { project, part, byHand: !!mine };
}

function why(l, data) {
  const at = data.projects.find((p) => p.id === l.guess.project), part = at.parts.find((p) => p.id === l.guess.part);
  const reason = { name: `It’s called “${l.name}”.`, script: 'It has the same name as that part’s script.', day: `You planned it for ${dayName(l.day)}.`, words: 'What was said is in that part’s script.' }[l.guess.why] || '';
  return [`Looks like ${part.name}${data.projects.length > 1 ? ` in ${at.name}` : ''}.`, reason];
}

function card(l, data, ui) {
  const { project, part } = picked(l, data, ui), id = esc(l.id);
  const [guess, reason] = l.guess ? why(l, data) : ['Not sure about this one.', 'Its name, its day and what was said don’t match a part.'];
  const name = part === NEW ? 'a new part' : project.parts.find((p) => p.id === part)?.name;
  return `<section class="panel pj-card" id="rec-${id}"><div class="pj-head"><h2>${esc(l.name)}</h2><span class="m">${esc([when(l), facts(l)].filter(Boolean).join(', '))}</span></div><p><strong>${esc(guess)}</strong> <span class="m">${esc(reason)}</span></p>
<div class="pj-fields">${field(`to-${id}`, 'Project', `<select class="field" id="to-${id}" data-pj="project" data-rec="${id}">${data.projects.filter((p) => !p.archived || p === project).map((p) => option(p.id, p.name, p === project)).join('')}</select>`)}${field(`in-${id}`, 'Part', `<select class="field" id="in-${id}" data-pj="part" data-rec="${id}">${option('', 'Choose a part', !part)}${project.parts.map((p, i) => option(p.id, `${i + 1}. ${p.name}`, p.id === part)).join('')}${option(NEW, 'A new part', part === NEW)}</select>`)}</div>
<div class="pj-buttons"><button class="b p" data-do="pjput" data-rec="${id}"${part ? '' : ' disabled'}>${part ? `Put in ${esc(name)}` : 'Put in place'}</button>${putAway(l)}</div></section>`;
}

function sortPage(data, ui) {
  const at = data.projects.find((p) => p.id === ui.project);
  const back = `<button class="b q pj-back" data-do="pjsorted">${icon.back}${esc(at?.name || 'Projects')}</button>`;
  if (!data.projects.length) return back + title('Where do these go?') + '<p class="m">Start a project first.</p>';
  const now = toSort(data), rest = data.loose.filter((l) => l.older);
  return back + title('Where do these go?', 'Give each one a part. If it isn’t for a video, archive it to keep it, or delete it.')
    + (now.length ? `<div class="pj-list pj-cards">${now.map((l) => card(l, data, ui)).join('')}</div>` : `<section class="panel pj-bar"><span style="color:var(--ok);display:flex">${icon.tick}</span><div class="pj-words"><h2>${rest.length ? 'Everything recorded since your first project has a place.' : 'Everything has a place.'}</h2></div><button class="b p" data-do="pjsorted">${at ? 'See the running order' : 'See your projects'}</button></section>`)
    + (rest.length ? `<button class="b" style="align-self:flex-start" data-do="pjolder" aria-expanded="${!!ui.older}">${ui.older ? 'Hide the others' : `Show ${count(rest.length, 'other')}`}</button>${ui.older ? `<p class="m">Recorded before your first project.</p><div class="pj-list pj-cards">${rest.map((l) => card(l, data, ui)).join('')}</div>` : ''}` : '');
}

// ---- Doing things

export function projectActions({ repair, ui, call, refresh, show, say, data, el, here, apps, openPrompter, openCameras, openSync, openList, openScript, others }) {
  // What a device has, asked before anything is copied
  async function lookThere(from) {
    const d = ui.device;
    if (!d || !from) return;
    Object.assign(d, { from, there: null, thereError: '', asking: true });
    show();
    try { d.there = await call(`/api/fetch/there?from=${encodeURIComponent(from)}`); d.thereError = d.there.error || ''; } catch (e) { d.thereError = e.message; }
    d.asking = false;
    if (ui.device === d) show();
  }
  Object.assign(ui, { project: null, part: null, sorting: false, folder: null, editing: false, made: null, older: false, picks: {}, scripts: null, scenes: null, looks: null, fetch: null });
  const bin = binActions({ ui, call, refresh, show, say });
  const project = () => data().projects.find((p) => p.id === ui.project);
  const top = () => { show(); scrollTo(0, 0); };
  const focus = (id) => document.getElementById(id)?.focus();

  // Does something, then shows how things are now. It gives back what the hub said, or nothing if it refused.
  async function act(path, send = {}) {
    try {
      const said = await call(path, send);
      await refresh();
      return said;
    } catch (e) {
      say(e.message);
      await refresh();
    }
  }
  const place = (rec, to) => act(`/api/recordings/${encodeURIComponent(rec)}/place`, to);
  const edit = (part, change) => act(post(ui.project, part), change);

  // Which of the apps with the scripts and the scenes are here and open. If one couldn't answer, it's asked again once this changes.
  const askable = () => apps().filter((a) => a.id === 'piprompter' || a.id === 'multicam').map((a) => [a.id, a.installed, a.running].join()).join(' ');
  let asked = '';

  async function findScripts() {
    try { ui.scripts = (await call('/api/scripts')).scripts; } catch (e) { ui.scripts = e.message; }
    show();
  }

  async function findScenes() {
    try { const got = await call('/api/scenes'); ui.scenes = got.scenes; ui.looks = got.looks || []; } catch (e) { ui.scenes = e.message; }
    show();
  }

  // The words of the open part's script
  async function findWords() {
    const s = project()?.parts.find((p) => p.id === ui.part)?.script;
    if (!s || ui.words?.of === keyOf(s) && ui.words.text !== undefined) return;
    const got = ui.words = { of: keyOf(s) };
    try { got.text = (await call(`/api/scripts/words?${new URLSearchParams({ filename: s.filename, source: s.source })}`)).text; } catch (e) { got.error = e.message; }
    if (ui.words === got) show();
  }

  // What the prompter is playing, looked at while it plays. The line moves without the page being drawn again.
  let looking = 0;
  async function follow() {
    const mine = ++looking;
    while (ui.heard?.on && mine === looking) {
      await new Promise((r) => setTimeout(r, 400));
      const h = ui.heard;
      if (!h || mine !== looking) return;
      let now;
      try { now = await call('/api/play'); } catch { now = { playing: false }; }
      if (h !== ui.heard || mine !== looking) return;
      if (!now.playing) { ui.heard = null; show(); return; }
      if (h.dragging) continue;
      h.at = Math.min(now.at, h.of);
      moved(h);
    }
  }
  function moved(h) {
    const bar = document.getElementById('pj-heard');
    if (!bar) return;
    bar.style.setProperty('--at', `${(100 * h.at / h.of).toFixed(2)}%`);
    bar.querySelector('input').value = h.at;
    document.getElementById('pj-time').textContent = `${time(h.at)} / ${time(h.of)}`;
  }
  async function playFrom(rec, name, at) {
    looking++;
    await call(`/api/recordings/${encodeURIComponent(rec)}/play`, at ? { at } : {});
    let now = {};
    try { now = await call('/api/play?shape=1'); } catch { /* a prompter from before it could say */ }
    // One that can't show it still plays it
    if (!now.shape?.length || !now.of) { ui.heard = null; say(`Playing ${name}`, () => call('/api/play/stop', {}).catch((e) => say(e.message)), 'Stop'); return; }
    ui.heard = { rec, name, at: now.at, of: now.of, shape: now.shape, on: true };
    show();
    follow();
  }

  const does = {
    ...bin.does,
    pjopen: (d) => { Object.assign(ui, { kept: '', sorting: false, editing: false, project: d.id, part: null }); top(); if (project()?.parts.some((p) => p.scene || p.look)) findScenes(); },
    pjpart: (d) => {
      ui.part = ui.part === d.part && !d.open ? null : d.part;
      show();
      if (d.open) document.getElementById(`part-${d.part}`)?.scrollIntoView({ block: 'nearest' });
      ui.more = undefined;
      if (ui.part) { asked = askable(); findScripts(); findScenes(); ui.words = null; findWords(); }
    },
    // A part that was found: its project, with the part open
    pjto: (d) => { org.leave(); does.pjopen({ id: d.project }); return does.pjpart({ part: d.part, open: true }); },
    // The prompter reads it out on the machine that Studio is on
    pjplay: async (d) => {
      try { await playFrom(d.rec, d.name, 0); } catch (e) { ui.heard = null; say(e.message); }
    },
    pjpause: async () => {
      const h = ui.heard;
      if (!h) return;
      try {
        if (!h.on) { await playFrom(h.rec, h.name, h.at); return; }
        looking++;
        h.on = false;
        show();
        await call('/api/play/stop', {});
      } catch (e) { say(e.message); }
    },
    pjhush: async () => { looking++; ui.heard = null; show(); await call('/api/play/stop', {}).catch((e) => say(e.message)); },
    pjmore: (d) => { ui.more = !!d.on; show(); },
    pjscript: async (d) => {
      const s = project().parts.find((p) => p.id === d.part).script;
      openScript(s);
    },
    // Its parts come with the ids their folders have, so the recordings in them fall into place
    pjfound: async (d) => {
      const f = (data().found || []).find((x) => x.id === d.id);
      if (await act('/api/projects/found', { id: d.id })) say(`${f ? f.name : 'It'} is in your projects, with its recordings.`);
    },
    pjdismiss: async (d) => { if (await act('/api/projects/found/dismiss', { id: d.id })) say('It won’t be offered again. Its folder is still there'); },
    // Its recordings, scripts and edit come from the linked machine to this one, and nothing there changes
    pjfetch: async () => {
      const id = ui.project;
      try {
        ui.fetch = { ...(await call(`${post(id)}/fetch`, {})), project: id };
      } catch (e) {
        ui.fetch = { project: id, going: false, error: e.message };
      }
      show();
      while (ui.fetch?.going) {
        await new Promise((r) => setTimeout(r, 1000));
        try { ui.fetch = { ...(await call('/api/projects/fetch')), project: id }; } catch (e) { ui.fetch = { project: id, going: false, error: e.message }; }
        show();
      }
      await refresh();
    },
    pjfetched: () => { ui.fetch = null; show(); },
    // The projects in the person's cloud too: on or off, for this machine
    pjcloud: async (d) => {
      ui.cloudError = '';
      try { await call('/api/settings', { cloud: !!d.on }); } catch (e) { ui.cloudError = e.message; }
      await refresh();
    },
    // Signing in to Google for it: the prompter asks Google for a code, and the bar says where to type it
    pjdrivein: async () => {
      ui.cloudError = '';
      try { await call('/api/cloud/signin', {}); } catch (e) { ui.cloudError = e.message; }
      await refresh();
    },
    pjdriveset: () => { Object.assign(ui, { page: 'settings', set: 'accounts', setOpen: true, find: '', more: false }); show(); },
    // A device that isn't the linked machine: PiPrompter here looks for prompters on this network
    pjdevice: async () => {
      if (ui.device) { ui.device = null; show(); return; }
      const d = ui.device = { looking: true };
      show();
      try { d.devices = (await call('/api/fetch/devices')).devices; } catch (e) { d.devices = []; d.error = e.message; }
      d.looking = false;
      if (ui.device === d) show();
    },
    pjthere: (d) => lookThere(d.from),
    // One project of it, or with none everything it gives. What isn't edited is taken over, and nothing there is removed
    pjtake: async (d) => {
      const from = ui.device?.from;
      if (!from) return;
      ui.device = null;
      try {
        ui.fetch = { ...(await call('/api/fetch/device', { from, project: d.project || '' })), project: DEVICE, device: true };
      } catch (e) {
        ui.fetch = { project: DEVICE, device: true, going: false, error: e.message };
      }
      show();
      while (ui.fetch?.going) {
        await new Promise((r) => setTimeout(r, 1000));
        try { ui.fetch = { ...(await call('/api/projects/fetch')), project: DEVICE, device: true }; } catch (e) { ui.fetch = { project: DEVICE, device: true, going: false, error: e.message }; }
        show();
      }
      await refresh();
    },
    pjfilm: async (d) => {
      const part = project().parts.find((p) => p.id === d.part);
      const light = lookOf(part, ui), set = sceneOf(part, ui) || light;
      if (set) say(`Setting up ${set.name}`);
      const said = await act('/api/filming', { project: ui.project, part: d.part });
      if (!said) return;
      ui.part = null;
      const kept = [said.script === 'not' && `Its script isn’t up: ${said.why}`, said.scene === 'not' && `Its ${light ? 'lights aren’t' : 'scene isn’t'} set: ${said.unset}`].filter(Boolean);
      const words = [`${part.name} is on the prompter`, ...kept].map((t) => t.replace(/\.$/, '')).join('. ');
      // Multicam asks in Cameras if the live camera would have to move. Kit that is moving can be seen, and stopped, there too.
      if (said.scene === 'ready' && !light) say(words, () => openCameras('scenes'), 'Show the cameras'); else say(words);
      if (said.scene === 'asks') openCameras('part'); else openPrompter();
    },
    pjfinish: async () => { if (await act('/api/filming')) say('Finished. Anything you recorded is in its part'); },
    pjprompter: () => openPrompter(),
    pjcameras: () => openCameras('scenes'),
    pjscene: (d) => edit(d.part, d.id ? { [d.is]: { id: d.id, name: d.name } } : { scene: { id: '' }, look: { id: '' } }),
    pjready: async () => { say('Opening Get ready'); if (await act(`${post(ui.project)}/ready`)) { ui.note = ''; openCameras('ready'); } },
    pjmove: async (d) => {
      const at = project().parts.findIndex((p) => p.id === d.part), button = `[data-do=pjmove][data-part="${d.part}"]`;
      await edit(d.part, { to: at + Number(d.by) });
      // The buttons have moved with the part, so the keyboard goes with them.
      (document.querySelector(`${button}[data-by="${d.by}"]:not(:disabled)`) || document.querySelector(`${button}:not(:disabled)`))?.focus();
    },
    pjrec: (d) => bin.away(d.to, { kind: 'recording', id: d.rec }, d.name || 'The recording'),
    pjedit: () => { Object.assign(ui, { editing: true, made: null, opened: null }); top(); },
    pjedited: () => { Object.assign(ui, { editing: false, made: null }); top(); },
    pjmake: async (d) => {
      const made = await act(`${post(ui.project)}/edit`, { fresh: d.fresh === 'true' });
      if (made) { Object.assign(ui, { made, opened: null }); top(); }
    },
    pjsync: () => openSync(ui.project),
    pjinto: async (d) => {
      const o = await act(`${post(ui.project)}/edit/open`, { editor: d.in });
      if (o) { ui.opened = { ...o, file: o.file.split(/[\\/]/).pop() }; show(); }
    },
    pjfollow: async () => { await call('/api/folders/follow', {}).catch((e) => say(e.message)); setTimeout(refresh, 1500); },
    pjfolderof: (d) => call(`/api/folders/${encodeURIComponent(d.id)}/folder`, {}).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
    pjfolder: (d) => call(`${post(d.id || ui.project)}/folder`, {}).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
    pjshow: () => call(`${post(ui.project)}/edit/show`, {}).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
    pjsort: () => { Object.assign(ui, { sorting: true, older: false, picks: {} }); top(); },
    pjsorted: () => { ui.sorting = false; top(); },
    pjolder: () => { ui.older = !ui.older; show(); },
    pjput: async (d) => {
      const l = data().loose.find((x) => x.id === d.rec), to = picked(l, data(), ui);
      let { part } = to, made = null;
      if (part === NEW) {
        made = await act(`${post(to.project.id)}/parts`, { name: l.name, kind: 'freestyle' });
        if (!made) return;
        part = made.id;
      }
      if (!await place(l.id, { project: to.project.id, part })) return;
      delete ui.picks[l.id];
      const undo = async () => {
        await place(l.id, {});
        // The part is empty again and was never wanted, so it doesn't stay in the recycle bin either
        if (made && await act(`${post(to.project.id, part)}/remove`)) await act('/api/bin', { do: 'forever', kind: 'part', id: part });
      };
      say(`Put in ${to.project.parts.find((p) => p.id === part)?.name || `${l.name}, a new part of ${to.project.name}`}`, undo);
    },
  };

  const org = organiser({ el, show, say, page: () => (ui.page !== 'projects' ? others() : data() && !data().error ? list : null) });
  const list = projectList({ repair, ui, data, here, call, refresh, say, top, bin, does, openList, org: () => org });

  return {
    does,
    org,
    bin,
    start: () => { org.leave(); Object.assign(ui, { kept: '', folder: null, project: null, part: null, sorting: false, editing: false, made: null }); },

    /** The hub has just been asked how things are. */
    looked() {
      if (!ui.part || askable() === asked) return;
      asked = askable();
      if (typeof ui.scripts === 'string') findScripts();
      if (typeof ui.scenes === 'string') findScenes();
    },

    /** A menu or box on these pages has a new value. */
    changed({ value, dataset: d }) {
      if (d.pj === 'project') { ui.picks[d.rec] = { project: value, part: '' }; show(); }
      if (d.pj === 'part') { ui.picks[d.rec] = { project: picked(data().loose.find((l) => l.id === d.rec), data(), ui).project.id, part: value }; show(); }
      if (d.pj === 'name' && value.trim()) edit(d.part, { name: value });
      if (d.pj === 'at' && ui.heard) { const h = ui.heard; h.dragging = false; h.at = Number(value); if (h.on) playFrom(h.rec, h.name, h.at).catch((e) => { ui.heard = null; say(e.message); }); else show(); return; }
      if (d.pj === 'kind') edit(d.part, { kind: value });
      if (d.pj === 'day') edit(d.part, { day: value });
      if (d.pj === 'script') { const [title = '', filename = '', source = ''] = value ? JSON.parse(value) : []; edit(d.part, { script: { title, filename, source } }).then(findWords); }
    },

    /** The line on a waveform is being dragged: the sound follows once it is let go. */
    sliding({ value, dataset: d }) { if (d.pj === 'at' && ui.heard) { ui.heard.dragging = true; ui.heard.at = Number(value); moved(ui.heard); } },

    /** One of these pages' forms was sent. Says whether it was one of them. */
    sent(id, form) {
      if (!['pjnew', 'pjadd', 'pjaddress'].includes(id)) return false;
      const name = form.elements[id].value.trim();
      if (!name) { focus(id); return true; }
      if (id === 'pjaddress') { lookThere(/^https?:\/\//.test(name) ? name : `http://${name}`); return true; }
      if (id === 'pjnew') act('/api/projects', { name }).then((made) => { if (made) { ui.project = made.id; top(); focus('pjadd'); } });
      if (id === 'pjadd') act(`${post(ui.project)}/parts`, { name }).then((made) => { if (made) { form.reset(); focus('pjadd'); } });
      return true;
    },
  };
}

// ---- The list, for organise.js

function projectList({ repair, ui, data, here, call, refresh, say, top, bin, does, openList, org }) {
  const LOOSE = 'loose';
  const recording = (r, parent) => ({ key: `${parent}~${r.id}`, kind: 'recording', id: r.id, parent, name: r.name || 'Recording', at: r.started, made: r.started, of: r,
    sub: [when(r), facts(r), r.places > 1 && `in ${r.places} parts`, !r.here && 'not on this machine right now'].filter(Boolean).join(', ') });
  const wire = (x) => ({ kind: x.kind, id: x.id, ...(x.kind === 'recording' && x.parent !== LOOSE ? { from: x.parent } : {}) });
  const failed = async (e) => { say(e.message); await refresh(); };
  let made = null, from = null;

  function nodes() {
    const d = data();
    if (made && from === d) return made;
    from = d;
    const open_ = open(d), folders = d.folders || [];
    const holds = (id) => { const n = open_.filter((p) => p.in === id).length + folders.filter((f) => f.in === id).reduce((k, f) => k + holds(f.id), 0); return n; };
    made = [
      ...folders.filter((f) => !f.for).map((f) => ({ key: f.id, kind: 'folder', id: f.id, parent: f.in || null, name: f.name, at: f.at, made: f.created, sub: holds(f.id) ? count(holds(f.id), 'project') : 'Empty' })),
      ...open_.flatMap((p) => [{ key: p.id, kind: 'project', id: p.id, parent: p.in || null, name: p.name, at: p.at, made: p.created, sub: summary(p), of: p },
        ...p.parts.flatMap((x, i) => [{ key: x.id, kind: 'part', id: x.id, parent: p.id, name: x.name, at: i, sub: partSub(x, ui), of: x }, ...x.recordings.map((r) => recording(r, x.id))]),
        ...(p.loose || []).map((r) => recording(r, p.id))]),
      ...d.loose.map((r) => recording(r, LOOSE)),
    ];
    return made;
  }

  const place = (key) => (key === LOOSE || !key ? { kind: '', id: '' } : { kind: nodes().find((x) => x.key === key)?.kind, id: key });
  const send = async (path, body) => { try { const said = await call(path, body); await refresh(); return said; } catch (e) { await failed(e); return undefined; } };

  const self = {
    name: 'Projects', all: 'All projects', item: 'project', nodes,
    at: () => (ui.kept ? ui.kept : ui.sorting ? LOOSE : nodes().some((x) => x.key === ui.project) ? ui.project : nodes().some((x) => x.key === ui.folder) ? ui.folder : null),
    go(key) {
      if (key === LOOSE) return does.pjsort();
      const x = nodes().find((y) => y.key === key);
      if (x?.kind === 'project') return does.pjopen({ id: key });
      if (x?.kind === 'part') return does.pjto({ project: x.parent, part: key });
      Object.assign(ui, { kept: '', sorting: false, editing: false, project: null, part: null, folder: key });
      return top();
    },
    side: (fixed) => fixed('Not in a part yet', picture('recording', 1), 'data-do="pjsort"', ui.sorting && !ui.kept, LOOSE, data().loose.length || '')
      + fixed('Archive', px('box', 1), 'data-do="bnopen" data-what="archive"', ui.kept === 'archive', 'archive')
      + fixed('Recycle bin', px('parcel', 1), 'data-do="bnopen" data-what="bin"', ui.kept === 'bin', 'bin'),
    adds: (key) => (ui.kept || key === LOOSE ? null : nodes().find((x) => x.key === key)?.kind === 'project' ? ['New part', 'part'] : ['New project', 'project']),
    add: (kind) => { const box = kind === 'part' && document.getElementById('pjadd'); if (box) { box.focus(); box.scrollIntoView({ block: 'center' }); } return !!box; }, // its own box, for one after another
    folders: (key) => !ui.kept && key !== LOOSE && nodes().find((x) => x.key === key)?.kind !== 'project',
    renames: (x) => x.kind !== 'recording',
    shut: () => { ui.part = null; }, // what the first click of a double click opened

    first: (x) => (x.kind === 'recording' ? ['Play', () => does.pjplay({ rec: x.id, name: x.name })] : ['Open', () => (x.kind === 'part' ? does.pjto({ project: x.parent, part: x.id }) : self.go(x.key))]),
    own(list) {
      const [x] = list, h = here(), folders = h?.folders;
      if (list.length > 1) return [];
      if (x.kind === 'folder') return [['New project in it', () => org().make('project', x.key)], ['New folder in it', () => org().make('folder', x.key)], folders && ['Open its folder', () => does.pjfolderof({ id: x.id })]];
      if (x.kind === 'project') {
        const premiere = x.of.edit && folders && !x.of.edit.sound_only && h.editors?.here.includes('premiere');
        const on = (f) => () => { if (ui.project !== x.id) does.pjopen({ id: x.id }); return f(); };
        return [filmed(x.of) > 0 && ['Make the edit', on(does.pjedit)], premiere && ['Open in Premiere', on(async () => { does.pjedit(); await does.pjinto({ in: 'premiere' }); })],
          ['Its scripts', () => openList('scripts', x.id)], ['Its looks', () => openList('looks', x.id)], data().shared && !ui.fetch?.going && ['Fetch from the other machine', on(does.pjfetch)], folders && ['Open its folder', () => does.pjfolder({ id: x.id })]];
      }
      if (x.kind === 'part') {
        const to = async (what, more) => { await does.pjto({ project: x.parent, part: x.id }); if (more) { ui.more = true; show(); } const f = document.getElementById(`${what}-${x.id}`); f?.scrollIntoView({ block: 'center' }); f?.focus(); };
        return [[x.of.recordings.length ? 'Record more' : 'Record', async () => { if (ui.project !== x.parent) does.pjopen({ id: x.parent }); await does.pjfilm({ part: x.id }); }],
          ['camera', 'voiceover'].includes(x.of.kind) && ['Choose its script', () => to('script')], ['Choose its scene', () => to('scene', true)]];
      }
      const shoot = (what) => () => call(`/api/shoots/${x.of.key}/open`, { what }).then(({ url }) => url && visit(url)).catch((e) => say(e.message));
      return x.of.here && folders ? [x.of.has_edit && ['Open the edit', shoot('edit')], ['Open its folder', shoot('folder')], !practising && ['Repair a video in it', () => repair(x.of.key)]] : [];
    },

    async move(list, to, before) { return !!await send('/api/move', { items: list.map(wire), to: place(to), before }); },
    async copy(list, to, before) {
      const said = await send('/api/copy', { items: list.map(wire), to: place(to), before });
      return said && (async () => {
        for (const m of said.made) {
          const ok = m.kind === 'recording' ? await send('/api/move', { items: [m], to: { kind: '', id: '' }, before: '' })
            : m.kind === 'folder' ? await send(`/api/folders/${encodeURIComponent(m.id)}/bin`, { do: 'delete' }) : await send('/api/bin', { do: 'delete', kind: m.kind, id: m.id });
          if (!ok) return false;
        }
        return true;
      });
    },
    rename: (x, name) => send(x.kind === 'folder' ? `/api/folders/${encodeURIComponent(x.id)}` : x.kind === 'part' ? post(x.parent, x.id) : post(x.id), { name }),
    async make(kind, parent, name) {
      const said = await send(kind === 'folder' ? '/api/folders' : kind === 'part' ? `${post(parent)}/parts` : '/api/projects', kind === 'part' ? { name } : { name, in: parent || '' });
      return said?.id;
    },
    away: (list, how) => bin.awayAll(list.map((x) => ({ kind: x.kind, id: x.id, name: x.name, from: x.kind === 'recording' && x.of.places > 1 ? x.parent : '', to: place(x.parent) })), how),
  };
  return self;
}
