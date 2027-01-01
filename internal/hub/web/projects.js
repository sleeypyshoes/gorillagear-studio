// Projects: one video each, with its parts in order, and the page for sorting recordings into them.
import { practising } from './practice.js';
import { icon, px } from './art.js';
import { behavePage } from './behave.js';
import { binActions, binPage } from './bin.js';
import { HOLDS, lastUsed, many, organiser, picture, touched } from './organise.js';
import { esc, visit } from './page.js';
import { clipsTile } from './shoot.js';
import { closeUp, playPress, player, screens } from './player.js';

// With room for it, the list down the side is the only list, and what is open is beside it. Smaller, a project opens in the list (organise.css)
const wide = matchMedia('(min-width:981px) and (min-height:681px)');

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
  return recordedOn(part);
}
const recordedOn = (part) => ({ text: `Recorded ${dayName(dayOf(newest(part.recordings).started))}`, tick: true });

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

export const projectsPage = (now) => pages(now) + (now.data?.projects && !now.ui.behave && !openPart(now) ? player(now.data, now.ui) : '');
/** The part whose own page is open, with its project. */
function openPart({ data, ui }) {
  const project = !ui.kept && !ui.sorting && !ui.editing && data?.projects?.find((p) => p.id === ui.project), part = project && project.parts.find((p) => p.id === ui.part);
  return part ? { project, part } : null;
}
function pages({ data, ui, here, linked, org, connector }) {
  if (!data) return '';
  if (ui.behave && !org.found()) return behavePage(connector, ui, data);
  if (data.error) return title('Projects') + `<p>${esc(data.error)}</p>`;
  if (ui.kept) return binPage(ui);
  if (ui.sorting) return sortPage(data, ui);
  const project = data.projects.find((p) => p.id === ui.project);
  if (project && ui.editing) return editPage(project, data, ui, here);
  const on = openPart({ data, ui });
  return on ? partPage(on.project, on.part, data, ui, here, org) : wide.matches && (data.projects.length || data.folders?.length) ? besidePage(data, linked, ui, here, org) : allPage(data, linked, ui, here, org);
}

const filmed = (p) => p.parts.filter((x) => x.recordings.length).length;
const summary = (p) => (!p.parts.length ? 'No parts yet' : filmed(p) === p.parts.length ? (p.parts.length === 1 ? 'Its one part is recorded' : `All ${p.parts.length} parts recorded`) : `${filmed(p)} of ${count(p.parts.length, 'part')} recorded`);

// How far recordings have come since: their clips, their sync, and the copies in Drive. One that isn't on this machine isn't spoken for
function steps(recs) {
  const got = recs.map((r) => ({ sound: !r.cameras && !r.clips, ...r.got })), all = (f) => got.length > 0 && got.every(f), some = (f) => got.some(f);
  const going = got.filter((g) => g.drive === 'going'), far = got.reduce((n, g) => n + (g.drive === 'in' || g.backed_up ? 1 : g.drive_at || 0), 0) / got.length;
  const step = (is, words, said) => ({ is, words, said });
  return [
    some((g) => g.clips === 'waiting' && !g.sound) ? step('warn', 'On a card', 'Clips on a card') : some((g) => g.clips === 'coming') ? step('going', 'Coming in', 'Clips coming in') : step(all((g) => g.clips === 'in' || g.sound) ? 'ok' : '', 'Clips in', 'Clips in'),
    step(all((g) => g.synced || g.sound) && some((g) => g.synced) ? 'ok' : '', 'Synced', 'Synced'),
    going.length ? step('going', `Drive ${Math.floor(100 * far)}%`, 'Going to Drive') : step(all((g) => g.drive === 'in' || g.backed_up) ? 'ok' : '', 'In Drive', 'In Drive'),
    step(all((g) => g.backed_up) ? 'ok' : '', 'Backed up', 'Backed up'),
  ];
}
// One that says clips are on a card or coming in opens the page that shows them
const stepTag = (x, words) => (['Clips on a card', 'Clips coming in'].includes(x.said) ? `<button class="pj-step ${x.is}" data-do="page" data-to="clips" aria-label="${x.said}. See them"><i class="spot"></i>${esc(words)}</button>` : '');
const recsOf = (p) => p.parts.flatMap((x) => x.recordings);

// The one thing to know about a project: what is left to record, then how far what was recorded has come
function standing(p, data) {
  if (!p.parts.length) return { text: 'No parts yet', quiet: true };
  if (p.parts.some((x) => isFilming(data, p, x))) return { text: 'On the prompter', mark: 'var(--accent-text)' };
  const recs = recsOf(p), some = (...states) => recs.some((r) => states.includes(r.status)), left = p.parts.length - filmed(p);
  if (some('stopped', 'cutoff', 'damaged')) return { text: 'Needs a look', warn: true };
  if (left) return { text: `${count(left, 'part')} left`, quiet: true };
  const all = steps(recs), now = all.find((x) => x.is === 'warn' || x.is === 'going');
  if (now) return { text: now.said, warn: now.is === 'warn', mark: 'var(--accent-text)' };
  if (some('footage')) return { text: 'Needs a timeline', warn: true };
  if (some('working', 'queued')) return { text: 'Being worked on', mark: 'var(--accent-text)' };
  return { text: all.findLast((x) => x.is === 'ok')?.said || 'All recorded', tick: true };
}
// The same in a word or two, for the list down the side
const SHORT = { 'Needs a look': 'Check it', 'On the prompter': 'Recording', 'Clips on a card': 'On a card', 'Clips coming in': 'Coming in', 'Going to Drive': 'To Drive', 'Needs a timeline': 'No timeline', 'Being worked on': 'Working', 'All recorded': 'Recorded' };
function mark(p, data) {
  const s = standing(p, data), n = p.parts.length;
  if (!n) return '';
  const [short, long] = s.quiet ? [`${filmed(p)}/${n}`, s.text] : [SHORT[s.text] || s.text, s.text];
  return `<span class="m is${s.warn ? ' warn' : s.tick ? ' ok' : ''}" title="${esc(long)}"><span aria-hidden="true">${esc(short)}</span><span class="sr">, ${esc(long)}</span></span>`;
}
const stepsLine = (recs) => (recs.length ? `<span class="pj-steps">${steps(recs).map((x) => stepTag(x, x.words) || `<span class="pj-step ${x.is}">${x.is === 'ok' ? `<i class="ck">${icon.small}</i>` : x.is ? '<i class="spot"></i>' : '<i class="ck no"></i>'}${esc(x.words)}${x.is ? '' : '<span class="sr">, not yet</span>'}</span>`).join('')}</span>` : '');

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
const recRow = (x, ui, org, cls = '') => org.row(x, { cls: [cls, ui.heard?.rec === x.id && 'hear'].filter(Boolean).join(' '), press: recPress(x.of), drawing: playPress(x.of, x.name, ui, 'span') });

// A script, wherever it is listed. The words that were looked for are said, if they are in it
const scriptRow = (x, org, cls = '') => org.row(x, { cls, press: { attrs: `data-do="scopen" data-key="${esc(x.key)}"` }, drawing: picture('script', 1), ...(x.found ? { sub: `“${x.found}”` } : org.o.q && !x.parent ? { sub: 'Script in no project' } : {}),
  act: `<button class="b sc-read" data-do="scread" data-id="${esc(x.id)}" aria-label="Read ${esc(x.name)} on the prompter">Read it</button>` });
const onPart = (p, s) => p.parts.some((x) => x.script && x.script.filename === s.filename && x.script.source === s.source);

// A line of the list, whatever it is of
function line(x, data, ui, org) {
  if (x.kind === 'script') return scriptRow(x, org);
  if (x.kind === 'recording') return recRow(x, ui, org);
  if (org.o.q) return org.row(x, x.kind === 'folder' ? {} : { press: { attrs: x.kind === 'part' ? `data-do="pjto" data-project="${esc(x.parent)}" data-part="${esc(x.id)}"` : `data-do="pjopen" data-id="${esc(x.id)}"` } });
  return x.kind === 'project' ? projectLine(x, data, ui, org) : org.row(x, { lead: '<span class="pj-turn"></span>', drawing: picture('folder', 1), extra: `<span class="pj-state m"><span>${esc(x.sub)}</span></span>`, cls: 'pj-top' });
}
const foundRows = (found, data, ui, org) => `<p class="m" role="status">${many(found.length, 'thing')} with “${esc(org.o.q.trim())}”</p>${org.list(FOUND.map(([kind, name]) => { const its = found.filter((x) => x.kind === kind); return its.length ? `<h2 class="pj-found">${name}</h2>${its.map((x) => line(x, data, ui, org)).join('')}` : ''; }).join(''), 'Nothing has that in its name or its script.')}`;
const FOUND = [['folder', 'Folders'], ['project', 'Projects'], ['part', 'Parts'], ['script', 'Scripts'], ['recording', 'Recordings']];
const FIND = 'Find a project, part, recording or words in a script';

// The project that is open, beside the list of them all
function besidePage(data, linked, ui, here, org) {
  const found = org.found(), p = data.projects.find((x) => x.id === ui.project), things = found?.filter((x) => !HOLDS.includes(x.kind));
  const coming = clipsTile(here.status?.clips), bars = coming + followBar(data) + fetchBar({ id: DEVICE }, ui) + foundBar(data) + data.projects.map((x) => fetchBar(x, ui)).join('') + filmingBar(data, ui) + sortBar(data);
  if (found) return things.length || !found.length ? foundRows(things, data, ui, org) : '<p class="m" role="status">What was found is in the list at the side.</p>';
  const open_ = p ? org.head('project', p.name, summary(p), '', p.id) + `<div class="pj-group on" id="project-${esc(p.id)}" data-here="1">${projectOpen(p, data, ui, org)}</div>`
    : title('Projects', 'One project is one video. List its parts, record them on any day and in any order, and each recording goes to its place.') + add('pjnew', 'Name of the new project', 'Name of the video', 'Start a project', true);
  return bars + open_ + elsewhere(data, linked, ui, here, coming);
}
// Under everything: bringing in what is somewhere else, and where else the projects are
const elsewhere = (data, linked, ui, here, coming) => (coming || practising ? '' : clipsDoor()) + (ui.device ? deviceBar(ui) : fetchDoor(ui))
  + (data.shared ? `<p class="m" style="font-size:14px">${shared(data.shared, linked)}</p>` : '') + cloudBar(data.cloud, here, ui);

function allPage(data, linked, ui, here, org) {
  const at = org.get(ui.folder), top = !at, first = top && !data.projects.length && !data.folders?.length;
  const found = org.found();
  const rows = found ? foundRows(found, data, ui, org) : org.list(org.sorted(at ? at.key : null).filter((x) => x.kind !== 'script').map((x) => line(x, data, ui, org)).join(''), top ? 'Your projects are all in the Archive.' : 'Nothing in this folder yet. Drag projects here, or right-click for the menu.');
  // Recordings from before the first project aren't asked about, but they can be found, sorted, archived and deleted
  const others = !first && data.loose.length && !toSort(data).length ? '<button class="b q" data-do="pjsort">Recordings with no part</button>' : '';
  const kept = `<div class="pj-buttons onlysmall"><button class="b q" data-do="page" data-to="scripts">Scripts with no project</button>${others}<button class="b q" data-do="bnopen" data-what="archive">Archive</button><button class="b q" data-do="bnopen" data-what="bin">Recycle bin</button></div>`;
  const coming = clipsTile(here.status?.clips);
  const rest = !top || found ? '' : kept + elsewhere(data, linked, ui, here, coming)
    + (!first || !data.loose.length ? '' : `<p class="m" style="font-size:14px">You have ${count(data.loose.length, 'recording')} already. Once there’s a project, you can add them to it.</p>`);
  if (first) {
    return title('Projects', 'One project is one video. List its parts, record them on any day and in any order, and each recording goes to its place.')
      + coming + fetchBar({ id: DEVICE }, ui) + foundBar(data) + add('pjnew', 'Name of the new project', 'Name of the video', 'Start a project', true) + rest;
  }
  return org.crumbs() + org.head(at ? 'folder' : 'project', at ? at.name : 'Projects', at ? esc(at.sub) : '')
    + coming + followBar(data) + (top ? fetchBar({ id: DEVICE }, ui) + foundBar(data) : '') + data.projects.map((p) => fetchBar(p, ui)).join('') + filmingBar(data, ui) + (top || data.projects.some((p) => p.id === ui.project) ? sortBar(data) : '') + org.tools(FIND, { adds: ['New project', 'project'] }) + rows + rest;
}

// What an open project's part says for itself isn't said again: only one that is up in another project, or one planned for today
function filmingBar(data, ui) {
  const of = data.projects.find((p) => p.id === data.filming?.project), now = of?.parts.find((p) => p.id === data.filming.part);
  const bar = (head, words, buttons) => `<section class="panel pj-bar" aria-label="Recording today"><div class="pj-words"><h2>${head}</h2><p class="m">${words}</p></div><div class="pj-buttons">${buttons}</div></section>`;
  if (now) {
    return of.id === ui.project ? '' : bar(`On the prompter: ${esc(now.name)}, in ${esc(of.name)}`, 'Every recording goes into this part until you finish, or until tonight.', '<button class="b" data-do="pjprompter">Open the prompter</button><button class="b" data-do="pjfinish">Finish</button>');
  }
  const today = [data.today, dayOf(Date.now())], list = open(data).flatMap((p) => p.parts.filter((x) => x.day && today.includes(x.day) && !x.recordings.length).map((x) => [p, x]));
  const [project, next] = list.find(([p]) => p.id === ui.project) || list[0] || [];
  return next ? bar(`${esc(next.name)}, in ${esc(project.name)}, is planned for today`, 'Record opens the prompter. Nothing records until you press Start there.', `<button class="b" data-do="pjfilm" data-project="${esc(project.id)}" data-part="${esc(next.id)}">Record ${esc(next.name)}</button>`) : '';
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

// The way in to the clips on a camera or its card, when none are coming in: at the top there is clipsTile once some are
const clipsDoor = () => `<section class="panel pj-bar pj-door" aria-label="Clips from your cameras">${px('card', 3)}<div class="pj-words"><h2>Clips on a camera or its card?</h2><p class="m">Put the card in, or bring them in over Wi-Fi. Each clip goes to the recording it was filmed with.</p></div><button class="b" data-do="page" data-to="clips">Bring in clips</button></section>`;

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

// A project is one line, and opens where it is: its parts, what isn't in one yet, and how far it has come. One is open at a time
function projectLine(x, data, ui, org) {
  const p = x.of, is = ui.project === p.id, id = esc(p.id);
  const lead = `<button class="pj-turn" data-do="pjturn" data-id="${id}" aria-expanded="${is}" aria-label="${is ? 'Close' : 'Open'} ${esc(p.name)}">${icon.open}</button>`;
  const row = org.row(x, { lead, drawing: picture('project', 1), extra: partDots(p) + state(standing(p, data)), cls: 'pj-top', press: { attrs: `data-do="pjturn" data-id="${id}" aria-expanded="${is}"`, cls: 'pj-project' } });
  return `<div class="pj-group${is ? ' on' : ''}" id="project-${id}">${row}${is ? projectOpen(p, data, ui, org) : ''}</div>`;
}

function projectOpen(p, data, ui, org) {
  const recs = (key) => org.inside(key).filter((x) => x.kind === 'recording'), done = filmed(p), first = p.parts.find((x) => !x.recordings.length && !isFilming(data, p, x));
  const parts = p.parts.map((x, i) => `<div class="pj-part" id="part-${esc(x.id)}">${partRow(org.get(x.id), x, i, p, x === first && !data.filming, data, ui, org)}${ui.turn === x.id ? recs(x.id).map((y) => recRow(y, ui, org, 'in')).join('') + partScript(x, ui) : ''}</div>`).join('');
  const scripts = org.inside(p.id).filter((x) => x.kind === 'script' && !onPart(p, x.of));
  const loose = recs(p.id), adding = !p.parts.length || ui.addPart;
  const ready = `${p.parts.some((x) => x.scene) ? '<button class="b" data-do="pjready">Get ready to record</button>' : ''}<button class="b${done === p.parts.length ? ' p' : ''}" data-do="pjedit"${done ? '' : ' disabled'}>Ready to edit</button>`;
  return (p.parts.length ? parts : '<p class="m pj-first">What comes first in the video? Add each part, such as Intro, First ride and Verdict. You can change the order at any time.</p>')
    + (loose.length ? `<h2 class="pj-loose">Not in a part yet</h2>${loose.map((y) => recRow(y, ui, org, 'in')).join('')}` : '')
    + (scripts.length ? `<h2 class="pj-loose">Scripts not on a part yet</h2>${scripts.map((x) => scriptRow(x, org, 'in')).join('')}` : '')
    + (adding ? add('pjadd', 'Name of the new part', p.parts.length ? 'Name of another part' : 'Name of the first part', 'Add it', !p.parts.length) : '')
    + (p.parts.length ? `<div class="pj-foot">${stepsLine(recsOf(p))}${adding ? '' : '<button class="b" data-do="pjaddpart">Add a part</button>'}${ready}</div>` : '');
}
// A part's script that a shared project names, and whose words are still on the other machine. Opening it fetches it
const elsewhere_ = (s, ui) => !!s && (s.source || 'saved') === 'saved' && Array.isArray(ui.scripts) && !ui.scripts.some((k) => k.filename === s.filename && k.source === 'saved');
const partScript = (x, ui) => `<div class="pj-line"><button class="pj-toscript" data-do="pjpart" data-part="${esc(x.id)}">${px('script', 1)}<span>${x.script ? esc(x.script.title) + (elsewhere_(x.script, ui) ? ' <span class="m">· not on this device yet</span>' : '') : ['camera', 'voiceover'].includes(x.kind) ? 'No script yet' : 'No script, just talking'}</span></button><button class="b" data-do="pjpart" data-part="${esc(x.id)}">Open the part</button></div>`;

// ---- Ready to edit

const partsOf = (project, want) => project.parts.filter((p) => p.recordings.some(want));

// The edit's file, and the programs on this machine that open it
function openBar(e, where, ui, here) {
  const { all, sound, here: has } = here.editors, able = (x) => !x.session || !!e.session?.endsWith(x.session);
  const sync = !e.sound_only && here.editors.sync;
  const wanted = e.sound_only ? [sound, 'premiere'] : ['premiere', 'resolve'];
  const open = here.folders ? all.filter((x) => wanted.includes(x.id) && has.includes(x.id) && able(x)).sort((a, b) => wanted.indexOf(a.id) - wanted.indexOf(b.id)) : [];
  const own = all.find((x) => x.session && able(x)), how = ui.opened || own || all.find((x) => x.id === 'premiere');
  const file = own && !ui.opened ? e.session : e.premiere || e.file;
  const said = ui.opened ? `${esc(ui.opened.editor)} is opening${ui.opened.steps ? `. ${esc(ui.opened.steps)}` : ' with your edit in it.'}` : e.premiere && !own ? 'A finished Premiere project: every part has its own timeline and its own multicam, and one more has them all in order. Double-click it to open it' : `${esc(how.steps)}`;
  const also = own && !ui.opened ? ` For Premiere there is ${esc(e.file)}, in the same folder.` : e.premiere && !own ? ` If Premiere won’t open it, import ${esc(e.file)} from the same folder: the same edit on one timeline.` : '';
  return `<section class="panel pj-bar"><div class="pj-words"><h2>${esc(ui.opened ? ui.opened.file : file)}</h2><p class="m" aria-live="polite">${said}${where}.${also}</p></div><div class="pj-buttons">${sync ? '<button class="b p" data-do="pjsync">Open in AnySync</button>' : ''}${open.map((x, i) => `<button class="b${i || sync ? '' : ' p'}" data-do="pjinto" data-in="${x.id}">Open in ${esc(x.name)}</button>`).join('')}${here.folders ? '<button class="b" data-do="pjshow">Show the folder</button>' : ''}</div></section>`;
}

function editPage(project, data, ui, here) {
  const back = `<button class="b q pj-back" data-do="pjedited">${icon.back}${esc(project.name)}</button>`;
  const at = data.kept?.[project.id], kept = at ? `<p class="m pj-kept">Its files are in ${esc(at)}</p>` : ''; // for whoever is at the machine they are on
  const gaps = project.parts.filter((p) => !p.recordings.length), late = partsOf(project, (r) => r.new), e = project.edit;
  // Parts with no edit of their own get one first. The result then comes with the list of projects
  const work = data.edits?.[project.id], going = work && !work.done;
  if (going) ui.made = { making: work.parts };
  const waited = ui.made?.making?.length > 0, just = waited ? (work?.done && !work.problem ? work.report : null) : ui.made;
  const making = going ? `<section class="panel pj-bar" aria-live="polite"><div class="pj-words"><h2>${work.whole ? 'Making your edit' : `Making the edit of ${esc(list(work.parts))} first`}</h2><p class="m">${work.whole ? 'AnySync is putting the parts together. It can take a few minutes.' : `${work.parts.length === 1 ? 'It was' : 'They were'} recorded but not edited yet. The edit of the whole video follows by itself.`} You can carry on with something else.</p></div></section>` : '';
  const failed = waited && work?.done && work.problem ? `<p class="pj-warn">${icon.warn}<span>${esc(work.problem)}</span></p>` : '';
  const busy = going ? [] : partsOf(project, (r) => ['working', 'queued'].includes(r.status));
  const wait = making + failed + (busy.length ? `<p class="pj-warn">${icon.warn}<span>${esc(list(busy.map((p) => p.name)))} ${busy.length === 1 ? 'is' : 'are'} still being worked on. It’s best to wait for that.</span></p>` : '');
  const off = going ? ' disabled' : '';
  if (!e) {
    const missing = gaps.length ? `${count(gaps.length, 'part isn’t', 'parts aren’t')} recorded yet.` : 'Everything is recorded.';
    return back + kept + title(missing, gaps.length ? esc(list(gaps.map((p) => p.name))) : '')
      + `<p class="m pj-say">${gaps.length ? 'You can start the edit now. Each missing part gets a marked gap, ready to fill later.' : 'Your parts go on one timeline, in your order, whichever day you recorded them.'}</p>${partDots(project, ' far')}${wait}<div class="pj-buttons"><button class="b p" data-do="pjmake"${off}>${gaps.length ? 'Start the edit now' : 'Make the edit'}</button><button class="b" data-do="pjedited">${gaps.length ? 'Keep recording' : 'Not yet'}</button></div>`;
  }
  const told = just ? [
    ...just.left.filter((l) => !gaps.some((p) => p.name === l.part)).map((l) => `${esc(l.part)} was left out. ${esc(l.why)}`),
    just.missing && `${count(just.missing, 'clip or sound', 'clips and sounds')} couldn’t be found on this machine. Your editing program will ask where ${just.missing === 1 ? 'it is' : 'they are'}.`,
  ].filter(Boolean).map((t) => `<p class="pj-warn">${icon.warn}<span>${t}</span></p>`).join('') : '';
  const where = e.folder ? ` It’s in ${esc(e.folder)}` : ' It’s in the Projects folder, beside your shoots';
  const more = late.length && !just ? `<section class="panel pj-bar"><div class="pj-words"><h2>Recorded since: ${esc(list(late.map((p) => p.name)))}</h2><p class="m">${late.length === 1 ? 'It comes as its own timeline, to put in its gap.' : 'Each comes as its own timeline, to put in its gap.'} The edit you’ve started isn’t touched.</p></div><button class="b p" data-do="pjmake"${off}>Add to my edit</button></section>` : '';
  return back + kept + title('Your edit is ready.', `Made ${esc(dayName(dayOf(e.at)))} at ${clock(e.at)}`) + told + wait + more
    + openBar(e, where, ui, here)
    + (gaps.length ? `<p class="m pj-say">Still to record: ${esc(list(gaps.map((p) => p.name)))}. Record ${gaps.length === 1 ? 'it' : 'them'} when you like, then come back here.</p>` : '')
    + `<div><button class="b q pj-fresh" data-do="pjmake" data-fresh="true"${off}>Make a new edit of the whole video</button></div>`;
}

// One line: the arrow shows its recordings, its newest one plays from here, its name opens its own page, and one with none is recorded from here
function partRow(x, p, i, project, next, data, ui, org) {
  const has = p.recordings.length > 0, id = esc(p.id), name = esc(p.name), up = isFilming(data, project, p), is = ui.turn === p.id, last = has && newest(p.recordings);
  let at = progress(p, data, project);
  // Clips that aren't here yet are said beside it, and then the rest of it isn't
  const clips = has && !up && !p.recordings.some((r) => ['stopped', 'cutoff', 'damaged'].includes(r.status)) && steps(p.recordings)[0], busy = clips && (clips.is === 'warn' || clips.is === 'going');
  if (busy) at = recordedOn(p);
  const lead = `<button class="pj-turn" data-do="pjtakes" data-part="${id}" aria-expanded="${is}" aria-label="${is ? 'Close' : 'Open'} ${name}">${icon.open}</button>${has ? playPress(last, p.name, ui) : '<span class="pj-pl"></span>'}`;
  const act = up ? '<button class="b" data-do="pjprompter">Open the prompter</button><button class="b p" data-do="pjfinish">Finish</button>' : has ? '' : `<button class="b${next ? ' p' : ''} pj-film" data-do="pjfilm" data-part="${id}" aria-label="Record ${name}">Record</button>`;
  return org.row({ ...x, sub: '' }, { cls: [(at.warn || at.mark || busy) && 'told', up && 'up', ui.heard && p.recordings.some((r) => r.id === ui.heard.rec) && 'hear'].filter(Boolean).join(' '), lead, num: `${i + 1}.`, drawing: '', extra: (busy ? stepTag(clips, clips.words) : '') + state(at), act, press: { attrs: `data-do="pjpart" data-part="${id}"`, cls: 'pj-name' } });
}
const partSub = (p, ui) => [KINDS[p.kind], p.script && 'with a script', p.scene && `scene: ${sceneOf(p, ui).name}`, p.look && `lights: ${lookOf(p, ui).name}`, !p.recordings.length && p.day && `planned for ${dayName(p.day)}`].filter(Boolean).join(', ');

const fold = (id, does, shown, name, under) => `<div class="pj-more"><button id="${id}" data-do="${does}" data-on="${shown ? '' : '1'}" aria-expanded="${shown}">${icon.open}${name}<span class="m">${under}</span></button></div>`;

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
  return `${fold(`more-${id}`, 'pjmore', shown, 'More', set ? `Scene: ${esc(set.name)}` : 'Scene')}${shown ? `<div class="pj-field pj-scenefield" role="group" aria-labelledby="scene-${id}"><span class="pj-label" id="scene-${id}">Scene</span>${tiles}<div class="pj-buttons pj-scenenote"><p class="m pj-note">${said}</p>${known.length || looks.length || !ui.scenes ? '' : '<button class="b" data-do="pjcameras">Open Cameras</button>'}</div></div>` : ''}`;
}

// The two choices every recording has, wherever it is
const putAway = (r) => ['archive', 'delete'].map((to) => `<button class="b q" data-do="pjrec" data-to="${to}" data-rec="${esc(r.id)}" data-name="${esc(r.name)}" aria-label="${capital(to)} the recording from ${esc(when(r))}">${capital(to)}</button>`).join('');

const keyOf = (s) => `${s.source}/${s.filename}`;

// Its script, to choose, and to read while its recording plays
function scriptPanel(p, project, ui) {
  if (p.kind !== 'camera' && p.kind !== 'voiceover') return '';
  const id = esc(p.id), known = Array.isArray(ui.scripts) ? ui.scripts : [], same = (s) => p.script && s.filename === p.script.filename && s.source === p.script.source;
  const scripts = p.script && !known.some(same) ? [p.script, ...known] : known, w = p.script && ui.words?.of === keyOf(p.script) ? ui.words : null, away = elsewhere_(p.script, ui);
  const pick = scripts.length ? `<select class="field" id="script-${id}" data-pj="script" data-part="${id}">${option('', 'No script chosen', !p.script)}${scripts.map((s) => option(JSON.stringify([s.title, s.filename, s.source]), s === p.script && away ? `${s.title} (not here yet)` : s.title, same(s))).join('')}</select>`
    : `<p class="m pj-note" id="script-${id}">${esc(typeof ui.scripts === 'string' ? ui.scripts : ui.scripts ? 'PiPrompter has no scripts yet.' : 'Looking for your scripts')}</p>`;
  return `<section class="panel pj-panel"><div class="pj-pick">${field(`script-${id}`, 'Script', pick)}${p.script ? `<button class="b" data-do="pjscript" data-part="${id}">Edit</button>` : `<button class="b" data-do="pjwrite" data-part="${id}">Write one</button>`}</div>${p.script ? `<div class="pj-said" tabindex="0" aria-label="The words of ${esc(p.script.title)}">${esc(w ? w.text ?? w.error : away ? 'It isn’t on this device yet. Fetching it from your other machine' : 'Getting its words')}</div>` : ''}</section>`;
}

/** Everything about one part, with room for it. */
function partPage(project, p, data, ui, here, org) {
  const id = esc(p.id), i = project.parts.indexOf(p), last = i === project.parts.length - 1, up = isFilming(data, project, p), has = p.recordings.length > 0, at = progress(p, data, project);
  const recs = org.inside(p.id).filter((x) => x.kind === 'recording').reverse();
  const act = up ? '<button class="b" data-do="pjprompter">Open the prompter</button><button class="b p" data-do="pjfinish">Finish</button>' : `<button class="b p" data-do="pjfilm" data-part="${id}">${has ? 'Record more' : 'Record'}</button>`;
  const details = `<div class="pj-fields">${field(`name-${id}`, 'Name', `<input class="field" id="name-${id}" data-pj="name" data-part="${id}" value="${esc(p.name)}" maxlength="80" autocomplete="off">`)}${field(`kind-${id}`, 'Method', `<select class="field" id="kind-${id}" data-pj="kind" data-part="${id}">${Object.entries(KINDS).map(([k, name]) => option(k, name, k === p.kind)).join('')}</select>`)}${field(`day-${id}`, 'Planned for (optional)', `<input class="field" type="date" id="day-${id}" data-pj="day" data-part="${id}" value="${esc(p.day || '')}">`)}</div><div class="pj-buttons"><button class="b" data-do="pjmove" data-part="${id}" data-by="-1"${i ? '' : ' disabled'}>${icon.up}Move up</button><button class="b" data-do="pjmove" data-part="${id}" data-by="1"${last ? ' disabled' : ''}>${icon.down}Move down</button></div>`;
  return `<button class="b q pj-back" data-do="pjback">${icon.back}${esc(project.name)}</button><div class="fh pj-parthead"><div class="w">${org.naming(p.id, p.name, 'h1 class="j"')}<p class="m">Part ${i + 1} of ${project.parts.length}</p></div>${state(at)}${act}${org.dots(p.id, p.name)}</div>
<div class="pj-open" id="open-${id}"><div class="pj-col">${has ? closeUp(newest(p.recordings), p, data, ui) + (recs.length > 1 ? org.list(recs.map((x) => recRow(x, ui, org)).join('')) : '') : '<section class="panel pj-panel"><p class="m">Nothing recorded yet. Record opens the prompter, and nothing records until you press Start there.</p></section>'}</div>
<div class="pj-col">${scriptPanel(p, project, ui)}<section class="panel pj-panel">${fold(`details-${id}`, 'pjdetails', !!ui.details, 'Details', [KINDS[p.kind], p.day && `planned for ${dayName(p.day)}`].filter(Boolean).join(', '))}${ui.details ? details : ''}${sceneField(p, project, ui, here)}</section></div></div>`;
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

export function projectActions({ repair, ui, call, refresh, show, say, data, el, here, apps, openPrompter, openCameras, openSync, openList, openScript, scripts, behaves, others }) {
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
  Object.assign(ui, { project: null, part: null, turn: null, addPart: false, details: false, heard: null, sorting: false, folder: null, editing: false, made: null, older: false, picks: {}, scripts: null, scenes: null, looks: null, fetch: null });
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
    const away = elsewhere_(s, ui);
    try { got.text = (await call(`/api/scripts/words?${new URLSearchParams({ filename: s.filename, source: s.source })}`)).text; } catch (e) { got.error = e.message; }
    if (away && got.text !== undefined) findScripts();   // it has just been fetched from the linked machine
    if (ui.words === got) show();
  }

  const screen = screens({ ui, call, show, say, el });

  const does = {
    ...bin.does,
    // Its line in the list, open. The arrow and the name open and close it where it is
    pjopen: (d) => {
      org.leave();
      touched(d.id);
      const p = data().projects.find((x) => x.id === d.id);
      Object.assign(ui, { behave: null, kept: '', sorting: false, editing: false, project: d.id, folder: p?.in || null, part: null, turn: null, addPart: false });
      screen.leave();
      top();
      document.getElementById(`project-${d.id}`)?.scrollIntoView({ block: 'nearest' });
      if (p?.parts.some((x) => x.scene || x.look)) findScenes();
    },
    pjturn: (d) => {
      const shut = ui.project === d.id;
      if (!shut) touched(d.id);
      Object.assign(ui, { project: shut ? null : d.id, turn: null, addPart: false });
      show();
      if (!shut && project()?.parts.some((x) => x.scene || x.look)) findScenes();
    },
    pjtakes: (d) => { ui.turn = ui.turn === d.part ? null : d.part; show(); },
    pjaddpart: () => { ui.addPart = true; show(); focus('pjadd'); },
    pjpart: (d) => {
      Object.assign(ui, { part: d.part, more: undefined, details: false, words: null });
      const p = project()?.parts.find((x) => x.id === d.part);
      screen.leave();
      top();
      asked = askable(); findScripts(); findScenes(); findWords();
      return p?.recordings.length ? screen.ready(newest(p.recordings)) : undefined;
    },
    pjback: () => { const { project: id, part } = ui; does.pjopen({ id }); document.getElementById(`go-${part}`)?.focus({ preventScroll: true }); },
    // A part that was found, or is named somewhere else
    pjto: (d) => { org.leave(); Object.assign(ui, { kept: '', sorting: false, editing: false, project: d.project, folder: data().projects.find((x) => x.id === d.project)?.in || null }); return does.pjpart({ part: d.part }); },
    // Written for this part, so it goes on it once it is saved
    pjwrite: (d) => {
      const p = project(), part = p.parts.find((x) => x.id === d.part);
      return scripts().write({ kind: 'project', id: p.id }, part.name, async (made) => { await act(post(p.id, part.id), { script: { title: made.title, filename: made.filename, source: made.source } }); findWords(); });
    },
    pjdetails: (d) => { ui.details = !!d.on; show(); },
    ...screen.does,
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
      if (d.project && d.project !== ui.project) Object.assign(ui, { project: d.project, turn: null, addPart: false });
      const part = project().parts.find((p) => p.id === d.part);
      const light = lookOf(part, ui), set = sceneOf(part, ui) || light;
      if (set) say(`Setting up ${set.name}`);
      const said = await act('/api/filming', { project: ui.project, part: d.part });
      if (!said) return;
      Object.assign(ui, { part: null, turn: null });
      screen.leave();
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
    pjedit: () => { screen.leave(); Object.assign(ui, { editing: true, made: null, opened: null }); top(); },
    pjedited: () => { const id = ui.project; ui.made = null; does.pjopen({ id }); },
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
    pjsort: () => { screen.leave(); Object.assign(ui, { part: null, sorting: true, older: false, picks: {} }); top(); },
    pjsorted: () => { ui.sorting = false; if (project()) does.pjopen({ id: ui.project }); else top(); },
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
  wide.addEventListener('change', () => { if (ui.page === 'projects') show(); });
  const list = projectList({ screen, repair, ui, data, here, call, refresh, say, top, bin, does, openList, scripts, behaves, org: () => org });

  return {
    does,
    org,
    bin,
    /** The name of the project that is open, for a page that comes back to it. */
    open: () => (ui.page === 'projects' && ui.project && project()?.name) || '',
    start: () => { org.leave(); screen.leave(); Object.assign(ui, { kept: '', folder: null, project: null, part: null, turn: null, addPart: false, sorting: false, editing: false, made: null }); },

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
      if (d.pj === 'at') screen.to(Number(value));
      if (d.pj === 'kind') edit(d.part, { kind: value });
      if (d.pj === 'day') edit(d.part, { day: value });
      if (d.pj === 'script') { const [title = '', filename = '', source = ''] = value ? JSON.parse(value) : []; edit(d.part, { script: { title, filename, source } }).then(findWords); }
    },

    /** The line on a waveform is being dragged: the sound follows once it is let go. */
    sliding({ value, dataset: d }) { if (d.pj === 'at') screen.sliding(Number(value)); },

    /** One of these pages' forms was sent. Says whether it was one of them. */
    sent(id, form) {
      if (!['pjnew', 'pjadd', 'pjaddress'].includes(id)) return false;
      const name = form.elements[id].value.trim();
      if (!name) { focus(id); return true; }
      if (id === 'pjaddress') { lookThere(/^https?:\/\//.test(name) ? name : `http://${name}`); return true; }
      if (id === 'pjnew') act('/api/projects', { name }).then((made) => { if (made) { does.pjopen({ id: made.id }); focus('pjadd'); } });
      if (id === 'pjadd') act(`${post(ui.project)}/parts`, { name }).then((made) => { if (made) { ui.addPart = true; form.reset(); show(); focus('pjadd'); } });
      return true;
    },
  };
}

// ---- The list, for organise.js

function projectList({ screen, repair, ui, data, here, call, refresh, say, top, bin, does, openList, scripts, behaves, org }) {
  const LOOSE = 'loose';
  const recording = (r, parent) => ({ key: `${parent}~${r.id}`, kind: 'recording', id: r.id, parent, name: r.name || 'Recording', at: r.started, made: r.started, of: r,
    sub: [when(r), facts(r), r.places > 1 && `in ${r.places} parts`, !r.here && 'not on this machine right now'].filter(Boolean).join(', ') });
  const wire = (x) => ({ kind: x.kind, id: x.id, ...(x.kind === 'recording' && x.parent !== LOOSE ? { from: x.parent } : {}) });
  const failed = async (e) => { say(e.message); await refresh(); };
  let made = null, from = [];
  const isScript = (x) => x.kind === 'script', theirs = () => scripts().page;

  function nodes() {
    const d = data(), its = scripts().all(), q = org().o.q, now = [d, its, q, scripts().lines()];
    if (made && now.every((x, i) => x === from[i])) return made;
    from = now;
    const open_ = open(d), folders = d.folders || [];
    const holds = (id) => { const n = open_.filter((p) => p.in === id).length + folders.filter((f) => f.in === id).reduce((k, f) => k + holds(f.id), 0); return n; };
    made = [
      ...folders.filter((f) => !f.for).map((f) => ({ key: f.id, kind: 'folder', id: f.id, parent: f.in || null, name: f.name, at: f.at, made: f.created, sub: holds(f.id) ? count(holds(f.id), 'project') : 'Empty' })),
      ...open_.flatMap((p) => [{ key: p.id, kind: 'project', id: p.id, parent: p.in || null, name: p.name, at: p.at, made: p.created, used: lastUsed(p), sub: summary(p), of: p },
        ...p.parts.flatMap((x, i) => [{ key: x.id, kind: 'part', id: x.id, parent: p.id, name: x.name, at: i, sub: partSub(x, ui), of: x }, ...x.recordings.map((r) => recording(r, x.id))]),
        ...(p.loose || []).map((r) => recording(r, p.id))]),
      ...d.loose.map((r) => recording(r, LOOSE)),
      // Those in no project have a place of their own, and are found from here
      ...its.filter((x) => !x.of.project || open_.some((p) => p.id === x.of.project)).map((x) => ({ ...x, key: `script:${x.id}`, kind: 'script', parent: x.of.project || null, found: scripts().said(x.id, q) })),
    ];
    return made;
  }

  const place = (key) => (key === LOOSE || !key ? { kind: '', id: '' } : { kind: nodes().find((x) => x.key === key)?.kind, id: key });
  const send = async (path, body) => { try { const said = await call(path, body); await refresh(); return said; } catch (e) { await failed(e); return undefined; } };

  const self = {
    name: 'Projects', all: 'All projects', item: 'project', find: FIND, nodes,
    single: () => wide.matches,
    mark: (x) => (x.kind === 'project' ? mark(x.of, data()) : ''),
    // Beside the list there is always a project open: the one that was used last, until another is chosen
    settle() {
      const { projects } = data();
      if (!wide.matches || ui.kept || ui.sorting || ui.editing || projects.some((p) => p.id === ui.project)) return;
      const p = open(data()).reduce((a, b) => (a && lastUsed(a) >= lastUsed(b) ? a : b), null);
      Object.assign(ui, { project: p?.id || null, folder: p?.in || null, part: null, turn: null, addPart: false });
    },
    at: () => (ui.kept ? ui.kept : ui.sorting ? LOOSE : ui.part && nodes().some((x) => x.key === ui.part && x.parent === ui.project) ? ui.project : !wide.matches && nodes().some((x) => x.key === ui.folder) ? ui.folder : null),
    // What is open in the list, in it or on a page of its own
    shown: () => (ui.kept || ui.sorting ? null : [ui.part, ui.project].find((k) => k && nodes().some((x) => x.key === k)) || null),
    go(key) {
      if (key === LOOSE) return does.pjsort();
      const x = nodes().find((y) => y.key === key);
      if (x?.kind === 'project') return does.pjopen({ id: key });
      if (x?.kind === 'part') return does.pjto({ project: x.parent, part: key });
      if (x && wide.matches) return org().unfold(key);
      Object.assign(ui, { kept: '', sorting: false, editing: false, project: null, part: null, turn: null, folder: key });
      screen.leave();
      return top();
    },
    side: (fixed) => fixed('Scripts with no project', px('script', 1), 'data-do="page" data-to="scripts"', false, '', scripts().loose().length || '')
      + fixed('Not in a part yet', picture('recording', 1), 'data-do="pjsort"', ui.sorting && !ui.kept, LOOSE, data().loose.length || '')
      + fixed('Archive', px('box', 1), 'data-do="bnopen" data-what="archive"', ui.kept === 'archive', 'archive')
      + fixed('Recycle bin', px('parcel', 1), 'data-do="bnopen" data-what="bin"', ui.kept === 'bin', 'bin'),
    adds: (key) => (ui.kept || key === LOOSE ? null : nodes().find((x) => x.key === key)?.kind === 'project' ? ['New part', 'part'] : ['New project', 'project']),
    add: (kind) => { const box = kind === 'part' && document.getElementById('pjadd'); if (box) { box.focus(); box.scrollIntoView({ block: 'center' }); } return !!box; }, // its own box, for one after another
    folders: (key) => !ui.kept && key !== LOOSE && nodes().find((x) => x.key === key)?.kind !== 'project',
    renames: (x) => (isScript(x) ? theirs().renames(x) : x.kind !== 'recording'),
    finds: (q) => scripts().finds(q),
    found: (x) => !!x.found,
    // What the first click of a double click opened or closed
    shut: (x) => { ui.part = null; if (x.kind === 'project') ui.project = ui.project === x.key ? null : x.key; screen.leave(); },

    first: (x) => (isScript(x) ? theirs().first(x) : x.kind === 'recording' ? ['Play', () => does.pjplay({ rec: x.id, name: x.name })] : ['Open', () => (x.kind === 'part' ? does.pjto({ project: x.parent, part: x.id }) : self.go(x.key))]),
    own(list) {
      const [x] = list, h = here(), folders = h?.folders;
      if (list.length > 1) return [];
      if (isScript(x)) return theirs().own([x]);
      if (x.kind === 'folder') return [['New project in it', () => org().make('project', x.key)], ['New folder in it', () => org().make('folder', x.key)], folders && ['Open its folder', () => does.pjfolderof({ id: x.id })]];
      if (x.kind === 'project') {
        const premiere = x.of.edit && folders && !x.of.edit.sound_only && h.editors?.here.includes('premiere');
        const on = (f) => () => { if (ui.project !== x.id) does.pjopen({ id: x.id }); return f(); };
        return [['Add a part', () => { does.pjopen({ id: x.id }); return does.pjaddpart(); }], filmed(x.of) > 0 && ['Make the edit', on(does.pjedit)], premiere && ['Open in Premiere', on(async () => { does.pjedit(); await does.pjinto({ in: 'premiere' }); })],
          ['Write a script for it', () => { does.pjopen({ id: x.id }); return scripts().write({ kind: 'project', id: x.id }); }], ['Its looks', () => openList('looks', x.id)], data().shared && !ui.fetch?.going && ['Fetch from the other machine', on(does.pjfetch)], folders && ['Open its folder', () => does.pjfolder({ id: x.id })], ['How Claude behaves', () => behaves(x.id)]];
      }
      if (x.kind === 'part') {
        const to = async (what, more) => { await does.pjto({ project: x.parent, part: x.id }); if (more) { ui.more = true; show(); } const f = document.getElementById(`${what}-${x.id}`); f?.scrollIntoView({ block: 'center' }); f?.focus(); };
        return [[x.of.recordings.length ? 'Record more' : 'Record', () => does.pjfilm({ project: x.parent, part: x.id })],
          ['camera', 'voiceover'].includes(x.of.kind) && ['Choose its script', () => to('script')], ['Choose its scene', () => to('scene', true)]];
      }
      const shoot = (what) => () => call(`/api/shoots/${x.of.key}/open`, { what }).then(({ url }) => url && visit(url)).catch((e) => say(e.message));
      return x.of.here && folders ? [x.of.has_edit && ['Open the edit', shoot('edit')], ['Open its folder', shoot('folder')], !practising && ['Repair a video in it', () => repair(x.of.key)]] : [];
    },

    async move(all, to, before) {
      const [written, list] = split(all);
      if (written.length && !await theirs().move(written, to, before)) return false;
      return !list.length || !!await send('/api/move', { items: list.map(wire), to: place(to), before });
    },
    async copy(all, to, before) {
      const [written, list] = split(all), first = written.length ? await theirs().copy(written, to, before) : null;
      if (written.length && !first || !list.length) return first;
      const said = await send('/api/copy', { items: list.map(wire), to: place(to), before });
      return said && (async () => {
        for (const m of said.made) {
          const ok = m.kind === 'recording' ? await send('/api/move', { items: [m], to: { kind: '', id: '' }, before: '' })
            : m.kind === 'folder' ? await send(`/api/folders/${encodeURIComponent(m.id)}/bin`, { do: 'delete' }) : await send('/api/bin', { do: 'delete', kind: m.kind, id: m.id });
          if (!ok) return false;
        }
        return !first || first();
      });
    },
    rename: (x, name) => (isScript(x) ? theirs().rename(x, name) : send(x.kind === 'folder' ? `/api/folders/${encodeURIComponent(x.id)}` : x.kind === 'part' ? post(x.parent, x.id) : post(x.id), { name })),
    async make(kind, parent, name) {
      const said = await send(kind === 'folder' ? '/api/folders' : kind === 'part' ? `${post(parent)}/parts` : '/api/projects', kind === 'part' ? { name } : { name, in: parent || '' });
      return said?.id;
    },
    async away(all, how) {
      const [written, list] = split(all), first = written.length ? await theirs().away(written, how) : null;
      if (written.length && !first || !list.length) return first;
      const back = await awayRest(list, how);
      return back ? async () => { const ok = await back(); return (!first || await first()) && ok; } : first;
    },
  };
  const split = (list) => [list.filter(isScript), list.filter((x) => !isScript(x))];
  const awayRest = (list, how) => bin.awayAll(list.map((x) => ({ kind: x.kind, id: x.id, name: x.name, from: x.kind === 'recording' && x.of.places > 1 ? x.parent : '', to: place(x.parent) })), how);
  return self;
}
