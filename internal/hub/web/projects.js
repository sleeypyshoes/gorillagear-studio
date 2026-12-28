// Projects: one video each, with its parts in order, and the page for sorting recordings into them.
import { icon, px } from './art.js';
import { binActions, binPage } from './bin.js';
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
  if (isFilming(data, project, part)) return { text: part.kind === 'voiceover' ? 'On the prompter now' : 'Filming now', mark: 'var(--accent-text)' };
  if (!part.recordings.length) return { text: part.kind === 'voiceover' ? 'Still to record' : 'Still to film', quiet: true };
  const some = (...states) => part.recordings.some((r) => states.includes(r.status));
  if (some('stopped', 'cutoff', 'damaged')) return { text: 'Needs a look', warn: true };
  if (some('footage')) return { text: 'Needs a timeline', warn: true };
  if (some('working', 'queued')) return { text: 'Being worked on', mark: 'var(--accent-text)' };
  return { text: `Filmed ${list([...new Set(part.recordings.map((r) => dayName(dayOf(r.started))))])}`, tick: part.recordings.every((r) => ['ready', 'check', 'upload'].includes(r.status)) };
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

export function projectsPage({ data, ui, here, linked }) {
  if (!data) return '';
  if (data.error) return title('Projects') + `<p>${esc(data.error)}</p>`;
  if (ui.kept) return binPage(ui);
  if (ui.sorting) return sortPage(data, ui);
  const project = data.projects.find((p) => p.id === ui.project);
  if (project && ui.editing) return editPage(project, data, ui, here);
  return project ? orderPage(project, data, ui, here) : allPage(data, linked, ui, here);
}

function strip(project, data) {
  return `<div class="pj-strip" role="group" aria-label="The video, in order">${project.parts.map((p, i) => {
    const filmed = p.recordings.length > 0, now = isFilming(data, project, p);
    return `<button class="${now ? 'now' : filmed ? 'on' : ''}" data-do="pjpart" data-part="${esc(p.id)}" data-open="true" aria-label="${i + 1}. ${esc(p.name)}, ${now ? 'filming now' : filmed ? 'filmed' : 'still to film'}">${i + 1}<span class="lbl">. ${esc(p.name)}</span></button>`;
  }).join('')}</div>`;
}

const filmed = (p) => p.parts.filter((x) => x.recordings.length).length;
const summary = (p) => (!p.parts.length ? 'No parts yet' : filmed(p) === p.parts.length ? (p.parts.length === 1 ? 'Its one part is filmed' : `All ${p.parts.length} parts filmed`) : `${filmed(p)} of ${count(p.parts.length, 'part')} filmed`);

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
  const words = c.error ? `${esc(c.error)} You can carry on here, and your changes go up when it works again.`
    : !c.at ? 'Checking your Google Drive…'
      : others.length ? `Your projects are in your Google Drive, the same here and on ${esc(list(others))}.`
        : 'Your projects are in your Google Drive. Turn this on, on your other devices, with the same Google sign-in, and they appear there.';
  // What was filmed here and isn't edited yet goes up too, for another device to take over: say when this one can be shut
  const s = c.shoots, sent = !s || c.error ? ''
    : s.sending ? `<p class="m" aria-live="polite"><strong>Sending ${esc(s.sending)} to your Google Drive${s.waiting ? `, and ${count(s.waiting, 'more recording')} after it` : ''}.</strong> Keep Studio open until it says it is there.</p>`
      : s.problem ? `<p class="m" aria-live="polite">What you filmed here couldn’t be sent just now: ${esc(s.problem)} It is tried again by itself.</p>`
        : s.up ? `<p class="m" aria-live="polite">${s.up === 1 ? 'The recording you filmed here is' : `The ${s.up} recordings you filmed here are`} in your Google Drive, without the cameras’ clips. Another device can take ${s.up === 1 ? 'it' : 'them'} over with Fetch from another device, and this one can be shut.</p>` : '';
  return `<section class="panel pj-bar" aria-label="Projects in the cloud"><div class="pj-words"><h2>On every device</h2><p class="m" aria-live="polite">${words}</p>${sent}</div>${own ? '<button class="b q" data-do="pjcloud">Turn off</button>' : ''}</section>`;
}

function allPage(data, linked, ui = {}, here = null) {
  const row = (p) => `<button class="panel pj-project" data-do="pjopen" data-id="${esc(p.id)}"><span><strong>${esc(p.name)}</strong><span class="m">${summary(p)}</span></span>${p.parts.length ? `<span class="pj-dots" aria-hidden="true">${p.parts.map((x) => `<i class="${x.recordings.length ? 'on' : ''}"></i>`).join('')}</span>` : ''}</button>`;
  const rows = data.projects.filter((p) => !p.archived).map(row).join('');
  const first = !data.projects.length;
  // Recordings from before the first project aren't asked about, but they can be found, sorted, archived and deleted
  const others = !first && data.loose.length && !toSort(data).length ? '<button class="b q" data-do="pjsort">Recordings with no part</button>' : '';
  const kept = `<div class="pj-buttons">${others}<button class="b q" data-do="bnopen" data-what="archive">Archive</button><button class="b q" data-do="bnopen" data-what="bin">Recycle bin</button></div>`;
  return title('Projects', first ? 'One project is one video. List its parts, film them on any day and in any order, and each recording goes to its place.' : '')
    + fetchBar({ id: DEVICE }, ui) + foundBar(data) + moveBar(ui.moves || data.moves) + (first ? '' : sortBar(data)) + (rows && `<div class="pj-list">${rows}</div>`)
    + add('pjnew', 'Name of the new project', 'Name of the video', first ? 'Start a project' : 'New project', first) + kept
    + (ui.device ? deviceBar(ui) : fetchDoor(ui))
    + (data.shared ? `<p class="m" style="font-size:14px">${shared(data.shared, linked)}</p>` : '')
    + cloudBar(data.cloud, here, ui)
    + (!first || !data.loose.length ? '' : `<p class="m" style="font-size:14px">You have ${count(data.loose.length, 'recording')} already. Once there’s a project, you can add them to it.</p>`);
}

function filmingBar(project, data, here) {
  const prompter = here.apps.find((a) => a.id === 'piprompter' && a.installed);
  const open = prompter ? '<button class="b p" data-do="pjprompter">Open the prompter</button>' : '';
  const of = data.projects.find((p) => p.id === data.filming?.project), now = of?.parts.find((p) => p.id === data.filming.part);
  if (now) {
    return `<section class="panel pj-bar" aria-label="Filming today"><div class="pj-words"><h2>Filming today: ${esc(now.name)}${of.id === project.id ? '' : `, in ${esc(of.name)}`}</h2><p class="m">Every recording goes into this part until you finish, or until tonight.</p></div><div class="pj-buttons">${open}<button class="b" data-do="pjfinish">Finish filming</button></div></section>`;
  }
  const next = project.parts.find((p) => p.day && [data.today, dayOf(Date.now())].includes(p.day) && !p.recordings.length);
  return `<section class="panel pj-bar" aria-label="Filming today"><div class="pj-words"><h2>What are you filming today?</h2><p class="m">${next ? `${esc(next.name)} is planned for today. You can also choose any part below.` : 'Choose any part below, or just record and sort it out later.'}</p></div>${next ? `<button class="b p" data-do="pjfilm" data-part="${esc(next.id)}">Film ${esc(next.name)}</button>` : ''}</section>`;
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
// Projects made before there was a place for them: take them there, see how that is going, or how it went
function moveBar(m) {
  if (!m || !m.place) return '';
  const now = m.now || {};
  const mb = (n) => (n >= 2 ** 30 ? `${(n / 2 ** 30).toFixed(1)} GB` : `${Math.max(1, Math.round(n / 2 ** 20))} MB`);
  if (now.running) {
    const pct = now.bytes ? Math.min(100, Math.round((100 * now.done) / now.bytes)) : 0;
    return `<section class="panel pj-bar" aria-live="polite"><div class="pj-words"><h2>Moving ${esc(now.name || 'your projects')}</h2><p class="m">${now.bytes ? `${mb(now.done)} of ${mb(now.bytes)} copied` : 'Getting ready'}${now.left ? `, then ${count(now.left, 'more project')}` : ''}. Leave Studio open. ${(now.closed || []).length ? `${esc(now.closed.join(' and '))} ${now.closed.length > 1 ? 'are' : 'is'} closed until it’s done.` : ''}</p><div class="iv-bar" role="progressbar" aria-label="How much is copied" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${pct}"><i style="width:${pct}%"></i></div></div></section>`;
  }
  const failed = (now.failed || []).map((f) => `<p class="pj-warn">${icon.warn}<span><strong>${esc(f.name)}</strong> stayed where it was. ${esc(f.why)}</span></p>`).join('');
  const done = (now.moved || []).length ? `<p class="m">${esc(now.moved.join(', '))} ${now.moved.length > 1 ? 'are' : 'is'} now in ${esc(m.place)}. Every link was checked. The old ${now.moved.length > 1 ? 'folders are' : 'folder is'} kept, untouched, until you say otherwise: open the project and press Put it back if anything looks wrong.</p>` : '';
  if (!m.waiting.length) return done || failed ? `<section class="panel pj-bar"><div class="pj-words"><h2>Your projects have moved</h2>${done}${failed}</div></section>` : '';
  const which = m.waiting.length === 1 ? `<strong>${esc(m.waiting[0].name)}</strong> is` : `${count(m.waiting.length, 'project')} are`;
  return `<section class="panel pj-bar" aria-label="Move your projects"><div class="pj-words"><h2>Put your projects somewhere easy to find</h2><p class="m">${which} still in the prompter’s own folder. Move ${m.waiting.length === 1 ? 'it' : 'them'} to ${esc(m.place)}: ${m.waiting.length === 1 ? 'it' : 'each one'} is copied, every timeline and Premiere project is pointed at the copy and checked, and the old folder is kept untouched. Close Premiere first.</p>${done}${failed}</div><button class="b" data-do="pjfolders">Move ${m.waiting.length === 1 ? 'it' : 'them'}</button></section>`;
}

function fetchDoor(ui) {
  return `<section class="panel pj-bar pj-door" aria-label="Fetch from another device">${px('tablet', 3)}<div class="pj-words"><h2>Filmed on another device?</h2><p class="m">Bring a shoot, its scripts and its edit here from a tablet, the Pi or another computer.</p></div><button class="b" data-do="pjdevice"${ui.fetch?.going ? ' disabled' : ''}>Fetch from another device</button></section>`;
}

// A shoot on a device that isn't the linked machine, such as a tablet that was out on location: find it, see what it has, fetch it
const DEVICE = '\u0000device';
function deviceBar(ui) {
  const d = ui.device;
  if (!d) return '';
  const words = '<h2>Fetch from another device</h2><p class="m">A shoot filmed on a tablet or another computer on this Wi-Fi. On that device, open the prompter, press Add a device, then Let them in, and keep Studio on its screen. What isn’t edited yet is carried on with here: afterwards, put the cameras’ cards in this machine.</p>';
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

function orderPage(project, data, ui, here) {
  const back = `<button class="b q pj-back" data-do="pjall">${icon.back}Projects</button>`;
  const name = ui.renaming
    ? `<form class="ask pj-add" data-ask="pjrename"><input class="field" id="pjrename" aria-label="Name of the project" value="${esc(project.name)}" maxlength="80" autocomplete="off"><button class="b p">Save</button><button class="b" type="button" data-do="pjrenaming">Cancel</button></form>`
    : `<div class="pj-head">${title(esc(project.name), summary(project))}<div class="pj-buttons"><button class="b q" data-do="pjrenaming">Rename</button><button class="b q" data-do="pjaway">${project.archived ? 'Restore from the Archive' : 'Archive'}</button><button class="b q" data-do="pjremove">Delete</button>${data.shared ? `<button class="b q" data-do="pjfetch"${ui.fetch?.going ? ' disabled' : ''}>Fetch from the other machine</button>` : ''}${here.folders ? '<button class="b" data-do="pjfolder">Open folder</button>' : ''}${project.parts.length ? `<button class="b${filmed(project) === project.parts.length ? ' p' : ''}" data-do="pjedit"${filmed(project) ? '' : ' disabled'}>Ready to edit</button>` : ''}${project.parts.some((p) => p.scene) ? '<button class="b" data-do="pjready">Get ready to film</button>' : ''}</div></div>`;
  // Where its files are, for whoever is at the machine they are on
  const at = data.kept?.[project.id];
  const was = (data.moves?.moved || []).find((x) => x.id === project.id);
  const kept = at ? `<p class="m pj-kept">Its files are in ${esc(at)}${was ? `. It was moved here, and its old folder is kept. <button class="b q" data-do="pjfolderback">Put it back</button>` : ''}</p>` : '';
  if (!project.parts.length) {
    return back + name + kept + fetchBar(project, ui) + `<div class="pj-list"><h2>Running order</h2><p class="m">What comes first in the video? Add each part, such as Intro, First ride and Verdict. You can change the order at any time.</p></div>` + add('pjadd', 'Name of the part', 'Name of the first part', 'Add it', true);
  }
  return back + name + kept + fetchBar(project, ui) + strip(project, data) + filmingBar(project, data, here) + sortBar(data)
    + `<div class="pj-list"><h2>Running order</h2>${project.parts.map((p, i) => partRow(p, i, project, data, ui, here)).join('')}</div>`
    + add('pjadd', 'Name of the new part', 'Name of another part', 'Add a part');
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
    const missing = gaps.length ? `${count(gaps.length, 'part isn’t', 'parts aren’t')} filmed yet.` : 'Everything is filmed.';
    return back + title(missing, gaps.length ? esc(list(gaps.map((p) => p.name))) : '')
      + `<p class="m pj-say">${gaps.length ? 'You can start the edit now. Each missing part gets a marked gap, ready to fill later.' : 'Your parts go on one timeline, in your order, whichever day you filmed them.'}</p>${strip(project, data)}${wait}<div class="pj-buttons"><button class="b p" data-do="pjmake"${off}>${gaps.length ? 'Start the edit now' : 'Make the edit'}</button><button class="b" data-do="pjedited">${gaps.length ? 'Keep filming' : 'Not yet'}</button></div>`;
  }
  const told = just ? [
    ...just.left.filter((l) => !gaps.some((p) => p.name === l.part)).map((l) => `${esc(l.part)} was left out. ${esc(l.why)}`),
    just.missing && `${count(just.missing, 'clip or sound', 'clips and sounds')} couldn’t be found on this machine. Your editing program will ask where ${just.missing === 1 ? 'it is' : 'they are'}.`,
  ].filter(Boolean).map((t) => `<p class="pj-warn">${icon.warn}<span>${t}</span></p>`).join('') : '';
  const where = e.folder ? ` It’s in ${esc(e.folder)}` : ' It’s in the Projects folder, beside your shoots';
  const more = late.length && !just ? `<section class="panel pj-bar"><div class="pj-words"><h2>Filmed since: ${esc(list(late.map((p) => p.name)))}</h2><p class="m">${late.length === 1 ? 'It comes as its own timeline, to put in its gap.' : 'Each comes as its own timeline, to put in its gap.'} The edit you’ve started isn’t touched.</p></div><button class="b p" data-do="pjmake"${off}>Add to my edit</button></section>` : '';
  return back + title('Your edit is ready.', `Made ${esc(dayName(dayOf(e.at)))} at ${clock(e.at)}`) + told + wait + more
    + openBar(e, where, ui, here)
    + (gaps.length ? `<p class="m pj-say">Still to film: ${esc(list(gaps.map((p) => p.name)))}. Film ${gaps.length === 1 ? 'it' : 'them'} when you like, then come back here.</p>` : '')
    + `<div><button class="b q pj-fresh" data-do="pjmake" data-fresh="true"${off}>Make a new edit of the whole video</button></div>`;
}

const film = (p, has) => (p.kind === 'voiceover' ? has ? 'Record more' : 'Record this' : has ? 'Film more' : 'Film this');

function partRow(p, i, project, data, ui, here) {
  const open = ui.part === p.id, has = p.recordings.length > 0, now = isFilming(data, project, p), id = esc(p.id);
  const sub = [KINDS[p.kind], p.script && 'with a script', p.scene && `scene: ${sceneOf(p, ui).name}`, p.look && `lights: ${lookOf(p, ui).name}`, !has && p.day && `planned for ${dayName(p.day)}`].filter(Boolean).join(', ');
  return `<section class="panel pj-part" id="part-${id}"><div class="pj-line"><button class="pj-name" data-do="pjpart" data-part="${id}" aria-expanded="${open}"><span class="m pj-num">${i + 1}</span>${sceneOf(p, ui)?.picture ? still(sceneOf(p, ui)) : ''}<span class="pj-words"><strong>${esc(p.name)}</strong><span class="m">${esc(sub)}</span></span></button>${state(progress(p, data, project))}${now ? '' : `<button class="b pj-film" data-do="pjfilm" data-part="${id}" aria-label="${p.kind === 'voiceover' ? has ? 'Record more of' : 'Record' : has ? 'Film more of' : 'Film'} ${esc(p.name)}">${film(p, has)}</button>`}</div>${open ? partOpen(p, i, project, data, ui, here) : ''}</section>`;
}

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
  const said = typeof ui.scenes === 'string' ? esc(ui.scenes) : !ui.scenes ? 'Looking for your scenes' : known.length || looks.length ? 'Filming this part sets it up by itself. A scene has the lights, gimbals and live camera; a look only the lights.' : 'A scene is your lights, gimbals and live camera, saved together. A look is only the lights. Set them how you like in Cameras, then save them there.';
  return `<div class="pj-field pj-scenefield" role="group" aria-labelledby="scene-${id}"><span class="pj-label" id="scene-${id}">Lights and cameras</span>${tiles}<div class="pj-buttons pj-scenenote"><p class="m pj-note">${said}</p>${known.length || looks.length || !ui.scenes ? '' : '<button class="b" data-do="pjcameras">Open Cameras</button>'}</div></div>`;
}

// The two choices every recording has, wherever it is
const putAway = (r) => ['archive', 'delete'].map((to) => `<button class="b q" data-do="pjrec" data-to="${to}" data-rec="${esc(r.id)}" data-name="${esc(r.name)}" aria-label="${capital(to)} the recording from ${esc(when(r))}">${capital(to)}</button>`).join('');

function partOpen(p, i, project, data, ui, here) {
  const id = esc(p.id), last = i === project.parts.length - 1;
  const known = Array.isArray(ui.scripts) ? ui.scripts : [];
  const same = (s) => p.script && s.filename === p.script.filename && s.source === p.script.source;
  const scripts = p.script && !known.some(same) ? [p.script, ...known] : known;
  const script = p.kind !== 'camera' && p.kind !== 'voiceover' ? '' : field(`script-${id}`, 'Script', scripts.length
    ? `<select class="field" id="script-${id}" data-pj="script" data-part="${id}">${option('', 'No script chosen', !p.script)}${scripts.map((s) => option(JSON.stringify([s.title, s.filename, s.source]), s.title, same(s))).join('')}</select>`
    : `<p class="m pj-note" id="script-${id}">${esc(typeof ui.scripts === 'string' ? ui.scripts : ui.scripts ? 'PiPrompter has no scripts yet.' : 'Looking for your scripts')}</p>`);
  const recs = p.recordings.map((r) => `<div class="pj-rec"><span class="pj-words"><strong>${esc(when(r))}</strong><span class="m">${esc([r.name, facts(r)].filter(Boolean).join(', '))}${r.here ? '' : '. Not on this machine right now'}</span></span><div class="pj-buttons">${r.here && r.has_edit && here.here ? `<button class="b" data-do="shoot" data-key="${esc(r.key)}" data-what="edit">Open the edit</button>` : ''}<button class="b" data-do="pjout" data-rec="${esc(r.id)}" data-part="${id}" aria-label="Take out the recording from ${esc(when(r))}">Take it out</button>${putAway(r)}</div></div>`).join('');
  return `<div class="pj-open"><div class="pj-fields">${field(`name-${id}`, 'Name', `<input class="field" id="name-${id}" data-pj="name" data-part="${id}" value="${esc(p.name)}" maxlength="80" autocomplete="off">`)}${field(`kind-${id}`, 'How you’ll film it', `<select class="field" id="kind-${id}" data-pj="kind" data-part="${id}">${Object.entries(KINDS).map(([k, name]) => option(k, name, k === p.kind)).join('')}</select>`)}${field(`day-${id}`, 'Planned for (optional)', `<input class="field" type="date" id="day-${id}" data-pj="day" data-part="${id}" value="${esc(p.day || '')}">`)}${script}</div>${sceneField(p, project, ui, here)}${recs && `<div class="pj-recs">${recs}</div>`}<div class="pj-buttons"><button class="b" data-do="pjmove" data-part="${id}" data-by="-1"${i ? '' : ' disabled'}>${icon.up}Move up</button><button class="b" data-do="pjmove" data-part="${id}" data-by="1"${last ? ' disabled' : ''}>${icon.down}Move down</button><button class="b" data-do="pjdrop" data-part="${id}" data-to="archive">Archive this part</button><button class="b" data-do="pjdrop" data-part="${id}" data-to="delete">Delete this part</button></div></div>`;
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
    + (now.length ? `<div class="pj-list pj-cards">${now.map((l) => card(l, data, ui)).join('')}</div>` : `<section class="panel pj-bar"><span style="color:var(--ok);display:flex">${icon.tick}</span><div class="pj-words"><h2>${rest.length ? 'Everything filmed since your first project has a place.' : 'Everything has a place.'}</h2></div><button class="b p" data-do="pjsorted">${at ? 'See the running order' : 'See your projects'}</button></section>`)
    + (rest.length ? `<button class="b" style="align-self:flex-start" data-do="pjolder" aria-expanded="${!!ui.older}">${ui.older ? 'Hide the others' : `Show ${count(rest.length, 'other')}`}</button>${ui.older ? `<p class="m">Filmed before your first project.</p><div class="pj-list pj-cards">${rest.map((l) => card(l, data, ui)).join('')}</div>` : ''}` : '');
}

// ---- Doing things

export function projectActions({ ui, call, refresh, show, say, data, apps, openPrompter, openCameras, openSync }) {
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
  Object.assign(ui, { project: null, part: null, sorting: false, editing: false, made: null, renaming: false, older: false, picks: {}, scripts: null, scenes: null, looks: null, fetch: null });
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

  const does = {
    ...bin.does,
    pjall: () => { Object.assign(ui, { project: null, part: null, renaming: false }); top(); },
    pjopen: (d) => { Object.assign(ui, { project: d.id, part: null, renaming: false }); top(); if (project()?.parts.some((p) => p.scene || p.look)) findScenes(); },
    pjpart: (d) => {
      ui.part = ui.part === d.part && !d.open ? null : d.part;
      show();
      if (d.open) document.getElementById(`part-${d.part}`)?.scrollIntoView({ block: 'nearest' });
      if (ui.part) { asked = askable(); findScripts(); findScenes(); }
    },
    pjrenaming: () => { ui.renaming = !ui.renaming; show(); if (ui.renaming) focus('pjrename'); },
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
    // Take the projects to where projects are kept, and say how it is going until it is over
    pjfolders: async () => {
      try { ui.moves = await call('/api/projects/move', {}); } catch (e) { say(e.message); return; }
      show();
      while (ui.moves?.now?.running) {
        await new Promise((r) => setTimeout(r, 1000));
        try { ui.moves = await call('/api/projects/moves'); } catch { break; }
        show();
      }
      await refresh();
    },
    pjfolderback: () => call(`${post(ui.project)}/back`, {}).then(() => { ui.moves = null; say('It’s back where it was. The copy is kept too.'); return refresh(); }).catch((e) => say(e.message)),
    // The projects in the person's cloud too: on or off, for this machine
    pjcloud: async (d) => {
      ui.cloudError = '';
      try { await call('/api/settings', { cloud: !!d.on }); } catch (e) { ui.cloudError = e.message; }
      await refresh();
    },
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
    // Nothing in the project changes: it only leaves the list, here and on the prompter, until it is brought back
    pjaway: async () => {
      const p = project(), away = !p.archived;
      if (await act(post(p.id), { archived: away })) say(away ? `${p.name} is in the Archive. Nothing in it has changed` : `${p.name} is back in your projects.`);
    },
    pjremove: async () => {
      const id = ui.project;
      if (await bin.away('delete', { kind: 'project', id }, project().name)) { if (ui.project === id) ui.project = null; top(); }
    },
    pjfilm: async (d) => {
      const part = project().parts.find((p) => p.id === d.part);
      const light = lookOf(part, ui), set = sceneOf(part, ui) || light;
      if (set) say(`Setting up ${set.name}`);
      const said = await act('/api/filming', { project: ui.project, part: d.part });
      if (!said) return;
      ui.part = null;
      say([`${part.kind === 'voiceover' ? 'Recording' : 'Filming'} ${part.name}`, said.script === 'ready' && 'Its script is on the prompter', said.script === 'not' && `Its script isn’t up: ${said.why}`, said.scene === 'not' && `Its ${light ? 'lights aren’t' : 'scene isn’t'} set: ${said.unset}`].filter(Boolean).map((t) => t.replace(/\.$/, '')).join('. '));
      // Where things can be seen moving, and stopped. Multicam asks there if the live camera would have to move.
      if (part.kind === 'voiceover' && said.scene !== 'asks') openPrompter(); // there are no cameras to look at: the script is what is needed
      else if (said.scene === 'ready' && !light || said.scene === 'asks') openCameras(said.scene === 'asks' ? 'part' : 'scenes'); else scrollTo(0, 0);
    },
    pjfinish: async () => { if (await act('/api/filming')) say('Finished. Anything you filmed is in its part'); },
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
    pjdrop: async (d) => {
      const part = project().parts.find((p) => p.id === d.part);
      if (await bin.away(d.to, { kind: 'part', id: d.part }, part.name)) ui.part = null;
      show();
    },
    pjrec: (d) => bin.away(d.to, { kind: 'recording', id: d.rec }, d.name || 'The recording'),
    pjout: async (d) => {
      const back = { project: ui.project, part: d.part };
      if (await place(d.rec, {})) say('Taken out. Nothing was deleted', () => place(d.rec, back));
    },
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
    pjfolder: () => call(`${post(ui.project)}/folder`, {}).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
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

  return {
    does,
    start: () => Object.assign(ui, { kept: '', project: null, part: null, sorting: false, editing: false, made: null, renaming: false }),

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
      if (d.pj === 'kind') edit(d.part, { kind: value });
      if (d.pj === 'day') edit(d.part, { day: value });
      if (d.pj === 'script') { const [title = '', filename = '', source = ''] = value ? JSON.parse(value) : []; edit(d.part, { script: { title, filename, source } }); }
    },

    /** One of these pages' forms was sent. Says whether it was one of them. */
    sent(id, form) {
      if (!['pjnew', 'pjadd', 'pjrename', 'pjaddress'].includes(id)) return false;
      const name = form.elements[id].value.trim();
      if (!name) { focus(id); return true; }
      if (id === 'pjaddress') { lookThere(/^https?:\/\//.test(name) ? name : `http://${name}`); return true; }
      if (id === 'pjnew') act('/api/projects', { name }).then((made) => { if (made) { ui.project = made.id; top(); focus('pjadd'); } });
      if (id === 'pjadd') act(`${post(ui.project)}/parts`, { name }).then((made) => { if (made) { form.reset(); focus('pjadd'); } });
      if (id === 'pjrename') act(post(ui.project), { name }).then((ok) => { if (ok) { ui.renaming = false; show(); } });
      return true;
    },
  };
}
