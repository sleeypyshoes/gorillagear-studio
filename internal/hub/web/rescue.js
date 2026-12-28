// Rescue footage: lost clips from a card, and videos that won't play (internal/hub/rescue.go does the work, and goes on with this
// page closed). It has no button in the menu: Clips coming in, a recording's menu and Settings, Storage lead here.
import { icon, px } from './art.js';
import { button } from './interview.js';
import { esc, visit } from './page.js';

const MINE = [['Sony A7 IV', 'Worked on a real card', true], ['Sony A7 III', 'Not tried on a real card yet'], ['DJI Osmo Nano', 'Not tried on a real card yet']];
const FEW = 3; // clips of a day that are shown at first
const WAYS = [['lost', 'It was formatted, or clips were deleted', 'The card opens, but footage is missing'], ['bad', 'It won’t open, or says it needs formatting', 'The computer or camera can’t read it']];
const OK = `<span class="oktick">${icon.tick}</span>`, WARN = `<span class="rs-warn">${icon.warn}</span>`;

const size = (n) => (n >= 9.95e9 ? `${Math.round(n / 1e9)} GB` : n >= 1e8 ? `${(n / 1e9).toFixed(1)} GB` : `${Math.max(1, Math.round(n / 1e6))} MB`);
const long = (s) => { const n = Math.max(1, Math.round(s)), h = Math.floor(n / 3600), m = Math.floor(n / 60) % 60; return `${h ? `${h}:${String(m).padStart(2, '0')}` : m}:${String(n % 60).padStart(2, '0')}`; };
const many = (n, one, more = `${one}s`) => `${n.toLocaleString()} ${n === 1 ? one : more}`;
const dayName = (d) => (d ? new Date(`${d}T12:00`).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' }) : 'No date on them');
const total = (list) => list.reduce((n, c) => n + c.bytes, 0);

const head = (name, under, back = ['rsat', 'start', 'Rescue footage']) => `<div class="rs-head"><button class="b q pj-back" data-do="${back[0]}" data-to="${back[1]}"${back[3] || ''}>${icon.back}<span>${back[2]}</span></button><h1 class="j">${name}</h1><p class="m">${under}</p></div>`;
const bar = (done, all) => `<div class="rs-bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${all ? Math.floor(done / all * 100) : 0}"><i style="width:${all ? Math.min(100, done / all * 100).toFixed(1) : 0}%"></i></div>`;
const wrong = (text) => (text ? `<section class="panel rs-note" role="alert">${WARN}<p>${esc(text)}</p></section>` : '');
const acts = (...list) => `<div class="opts">${list.filter(Boolean).join('')}</div>`;
const named = (c) => (c.camera ? `Card from a ${esc(c.camera)}` : c.name ? esc(c.name) : c.opens ? 'A card' : 'A card that won’t open');

function start(d) {
  const door = (to, picture, name, text, go) => `<button class="rs-door panel" data-do="rsat" data-to="${to}">${px(picture, 3)}<strong>${name}</strong><span class="m">${text}</span><span class="rs-go">${go}</span></button>`;
  const now = { looking: 'Studio is reading the card now.', saving: 'Studio is saving your clips now.', copying: 'Studio is making the second copy now.', found: 'Your clips are found, and not saved yet.' }[d.phase];
  return `${head('Rescue footage', 'For a card that was formatted or won’t open, and for videos that won’t play.', ['page', 'settings', 'Settings', ' data-at="storage"'])}
<div class="rs-two">${door('card', 'card', 'Get clips back from a card', now || 'Formatted, deleted, or a card that won’t open.', now ? 'See how it’s going' : 'Choose the card')}
${door('repair', 'recording', 'Repair a video that won’t play', d.fixing ? `Studio is repairing ${esc(d.fixing)} now.` : 'The battery died, or the copy stopped part way.', d.fixing ? 'See how it’s going' : 'Choose the video')}</div>
<section class="panel rs-note">${WARN}<div><h2>Stop filming on that card</h2><p class="m">New clips can write over the lost ones. Don’t format it again, and don’t let the computer “repair” it.</p></div></section>
<section class="panel rs-kit"><h2>Which cameras it knows</h2>${MINE.map(([name, text, good]) => `<div><strong>${name}</strong><span class="m">${good ? OK : ''}${text}</span></div>`).join('')}</section>`;
}

function choose(d, s) {
  const top = head('Get clips back from a card', 'Studio only reads the card. Nothing on it is changed.');
  if (!d.can) return `${top}<section class="panel rs-box"><p>Studio can’t read a card directly on this kind of machine. Put the card in a Windows computer that has Studio.</p></section>`;
  const c = d.cards.find((x) => x.id === s.card) || d.cards[0];
  if (!c) return `${top}${wrong(d.problem)}<section class="panel rs-box"><div class="rs-row">${px('card', 3)}<div class="grow"><h2>Put the card in</h2><p class="m">In this machine’s card reader. It shows up here by itself.</p></div></div></section>`;
  const pick = d.cards.length < 2 ? '' : `<div class="opts" role="group" aria-label="Which card">${d.cards.map((x) => `<button class="b" data-do="rscard" data-to="${esc(x.id)}" aria-pressed="${x === c}">${esc([x.name || (x.opens ? 'A card' : 'Won’t open'), x.id.length < 3 ? x.id : ''].filter(Boolean).join(', '))}</button>`).join('')}</div>`;
  const way = s.way || (c.opens ? 'lost' : 'bad');
  return `${top}${wrong(d.problem)}<section class="panel rs-box">${pick}<div class="rs-row">${px('card', 3)}<div class="grow"><h2>${named(c)}</h2><p class="m">${[c.size && size(c.size), c.camera && c.name ? esc(c.name) : '', c.opens ? 'It opens' : 'The computer can’t open it'].filter(Boolean).join(', ')}</p></div></div>
<div class="rs-ways" role="group" aria-label="What happened to it">${WAYS.map(([id, name, text]) => `<button data-do="rsway" data-to="${id}" aria-pressed="${way === id}"><i></i><span><strong>${name}</strong><span class="m">${text}</span></span></button>`).join('')}</div>
${way === 'bad' && c.opens ? '<p class="m">This one does open here. Is it the right card?</p>' : ''}${acts(button('rslook', 'Look for lost clips', 'p', ` data-to="${esc(c.id)}"`))}</section>
<p class="m">Looking takes a few minutes, or longer on a slow reader. You choose what to save afterwards.</p>`;
}

const working = (name, under, big, left, right, d) => `${head(name, under)}<section class="panel rs-box"><strong class="rs-big" role="status">${big}</strong>${bar(d.done, d.all)}<div class="rs-tell m"><span>${left}</span><span>${right}</span></div>${acts(d.problem ? '<span class="m">Stopping</span>' : button('rsstop', 'Stop'))}</section>`;

function clip(c, s, part) {
  const film = c.film && !s.dark[c.n] ? `<video src="/api/rescue/film/${c.n}#t=1" preload="metadata" muted playsinline data-film="${c.n}" aria-hidden="true"></video>` : px('recording');
  return `<div class="rs-clip panel" id="rs-${c.n}"><span class="rs-film">${film}</span><div class="grow"><strong>${c.time || 'No time'}</strong><p class="m">${[part && c.day ? dayName(c.day) : '', part ? '' : long(c.seconds), size(c.bytes)].filter(Boolean).join(', ')}</p></div><p class="rs-is">${part ? `${WARN}<span>Last ${long(c.seconds - c.from)} of ${long(c.seconds)}</span>` : `${OK}<span>Whole clip</span>`}</p></div>`;
}

/** The clips as they are ticked: whole ones by day, and those with only a part left together. */
function groups(d) {
  const days = d.days.map((x) => ({ id: x.day || 'none', name: dayName(x.day), clips: x.clips.filter((c) => c.whole) }));
  const parts = d.days.flatMap((x) => x.clips.filter((c) => !c.whole).map((c) => ({ ...c, day: x.day })));
  return [...days, { id: 'part', name: 'Only part of it is left', clips: parts, part: true }].filter((g) => g.clips.length);
}
const chosen = (d, s) => groups(d).filter((g) => !s.off[g.id]).flatMap((g) => g.clips);

function found(d, s) {
  const all = groups(d), n = all.reduce((x, g) => x + g.clips.length, 0), parts = all.find((g) => g.part)?.clips.length || 0, list = chosen(d, s), whole = n - parts;
  const says = [!parts ? (n === 1 ? 'It’s whole.' : 'All of them are whole.') : `${whole ? `${whole === 1 ? 'One is' : `${whole} are`} whole. ` : ''}${parts === 1 ? 'One has' : `${parts} have`} only the ending left, because something newer was saved over the rest.`,
    d.unknown && `There were ${many(d.unknown, 'more')} that Studio couldn’t put back together.`, d.bad && 'Some of the card couldn’t be read.'].filter(Boolean).join(' ');
  const one = (g) => `<section class="rs-day" id="day-${g.id}"><button class="rs-tick" data-do="rsday" data-to="${g.id}" aria-pressed="${!s.off[g.id]}"><i>${icon.small}</i><h2>${g.name}</h2><span class="m">${many(g.clips.length, 'clip')}, ${size(total(g.clips))}</span></button>
${g.clips.slice(0, s.all[g.id] ? undefined : FEW).map((c) => clip(c, s, g.part)).join('')}${g.clips.length > FEW ? `<div>${button('rsall', s.all[g.id] ? 'Show fewer' : `Show all ${g.clips.length}`, 'q', ` data-to="${g.id}"`)}</div>` : ''}</section>`;
  return `${head(`Found ${many(n, 'lost clip')}`, says, ['rsagain', 'start', 'Choose another card'])}${wrong(d.problem)}${all.map(one).join('')}
<div class="rs-save"><div class="grow"><strong>${many(list.length, 'clip')}${list.length ? `, ${size(total(list))}` : ''}</strong><p class="m">To ${esc(d.where)}.${d.free ? ` ${size(d.free)} free` : ''}</p></div>${d.choose ? button('rspick', 'Change folder', '', ' data-to="folder"') : ''}<button class="b p" data-do="rssave"${list.length ? '' : ' disabled'}>Save these</button></div>`;
}

function saved(d) {
  const s = d.saved, n = s.whole + s.parts, line = (mark, text) => `<li>${mark}<span>${text}</span></li>`;
  const second = s.second ? `<section class="panel rs-note">${OK}<div class="grow"><h2>There’s a second copy</h2><p class="m">In ${esc(d.choose ? s.second : 'the place you chose')}. Watch a few of them before you use the card again.</p></div>${d.folders ? button('rsshow', 'Open it', '', ' data-to="second"') : ''}</section>`
    : `<section class="panel rs-note">${WARN}<div class="grow"><h2>Don’t use the card yet</h2><p class="m">Put these on a second drive first, in case something happens to this one.</p></div>${d.choose ? button('rspick', 'Copy to another drive', '', ' data-to="copy"') : ''}</section>`;
  return `${head(n === 1 ? 'Your clip is saved' : `${n} clips are saved`, `In ${esc(s.where)}${s.copies ? ', with their small copies for editing' : ''}.`, ['rsagain', 'start', 'Rescue footage'])}${wrong(d.problem)}
<section class="panel rs-box"><ul class="rs-list">${s.whole ? line(OK, `${s.whole === 1 ? 'One is' : `${s.whole} are`} whole`) : ''}${line(OK, 'Named by the day and time they were filmed')}${s.parts ? line(WARN, `${s.parts === 1 ? 'One has' : `${s.parts} have`} only the ending. ${s.parts === 1 ? 'It’s' : 'They’re'} in a folder called Partly saved`) : ''}${s.wrong ? line(WARN, `${s.wrong === 1 ? 'One has' : `${s.wrong} have`} damaged frames, so watch ${s.wrong === 1 ? 'it' : 'them'} through`) : ''}${s.failed ? line(WARN, `${many(s.failed, 'clip')} couldn’t be saved`) : ''}</ul>
<p class="m">Studio checked that every frame is in its place. It can’t see damage inside a picture, so watch what matters.</p>${acts(d.folders && button('rsshow', 'Open the folder', 'p', ' data-to="saved"'), d.rest && button('rsback', 'Back to the clips'))}</section>${second}`;
}

const nothing = (d) => `${head('Nothing to bring back', 'Studio read the whole card and found no lost clips it can put back together.', ['rsagain', 'start', 'Rescue footage'])}
<section class="panel rs-box">${d.unknown ? `<p>There are signs of ${many(d.unknown, 'clip')}, but the rest of ${d.unknown === 1 ? 'it' : 'them'} is gone or in an order Studio doesn’t know.</p>` : ''}<p>That usually means one of these:</p><ul class="rs-list plain"><li>The camera wiped the card fully when it was formatted</li><li>Newer clips were saved over the old ones</li><li>It came from a camera Studio doesn’t know yet</li></ul>${acts(button('rsagain', 'Try another card', 'p', ' data-to="card"'))}</section>
<p class="m">If it really matters, keep the card as it is and ask a data recovery company. Nothing here has changed it.</p>`;

function repair(d, s) {
  if (d.fixing) {
    const far = d.fix_all ? d.fix_done / d.fix_all : 0;
    return `${head(`Repairing ${esc(d.fixing)}`, 'You can carry on in the rest of Studio.')}<section class="panel rs-box"><strong class="rs-big" role="status">${far < 0.5 ? 'Finding every picture in the video' : 'Writing a new copy'}</strong>${bar(d.fix_done, d.fix_all)}${acts(button('rsstopfix', 'Stop'))}</section>`;
  }
  const f = d.fixed;
  if (f?.file) {
    const line = (mark, text) => `<li>${mark}<span>${text}</span></li>`;
    return `${head('It should play again', 'Watch it through before you delete anything.', ['rsfixed', 'start', 'Rescue footage'])}<section class="panel rs-box"><ul class="rs-list">${line(OK, `${f.sound ? 'Picture and sound' : 'Picture'}, ${long(f.seconds)}`)}${f.sound ? line(f.in_step ? OK : WARN, f.in_step ? 'The sound is as long as the picture' : 'The sound isn’t as long as the picture, so check that they stay together') : ''}${f.no_sound ? line(WARN, 'The sound couldn’t be put back. This camera packs it in a way Studio can’t find again') : ''}${line(WARN, 'The last second or two before it stopped may be missing')}</ul>
<p class="m">Saved next to the broken one as ${esc(f.file)}${f.used ? `. Studio learned from ${esc(f.used)}` : ''}.</p>${acts(d.folders && button('rsshow', 'Play it', 'p', ' data-to="fixed"'), d.folders && button('rsshow', 'Open the folder', '', ' data-to="folder"'), button('rsfixed', 'Repair another', 'q', ' data-to="repair"'))}</section>`;
  }
  if (f?.empty) return `${head('This one can’t be repaired', esc(f.problem), ['rsfixed', 'start', 'Rescue footage'])}<section class="panel rs-box"><p>The copy probably stopped, so the picture never reached this computer. The card may still have it.</p>${acts(button('rsfixed', 'Look on the card', 'p', ' data-to="card"'), button('rsfixed', 'Choose another video', '', ' data-to="repair"'))}</section>`;
  const top = head('Repair a video that won’t play', 'Studio makes a new copy. The broken one stays as it is.');
  if (!d.choose) return `${top}<section class="panel rs-box"><p>Choose the video on ${esc(d.machine)} itself. You can follow it here.</p></section>`;
  const one = (what, name, file, none) => `<section class="panel rs-box"><h2>${name}</h2><div class="rs-row">${file && what === 'broken' ? WARN : px('recording')}<div class="grow"><strong class="rs-file">${file ? esc(file.name) : none[0]}</strong><p class="m">${file ? size(file.bytes) : none[1]}</p></div></div>${acts(button('rspick', file ? 'Choose another' : 'Choose it', file || what === 'good' ? '' : 'p', ` data-to="${what}"`), file && what === 'good' && button('rsnogood', 'Let Studio find one', 'q'))}</section>`;
  return `${top}${wrong(f?.problem)}<div class="rs-two">${one('broken', 'The broken one', s.broken, ['No video chosen yet', 'MP4 or MOV'])}${one('good', 'A good one to learn from', s.good, ['Studio finds one', 'From the same folder, or your newest recordings'])}</div>
<p class="m">The good one has to be from the same camera at the same settings. It shows how that camera writes a video.</p>${acts(`<button class="b p" data-do="rsrepair"${s.broken ? '' : ' disabled'}>Repair it</button>`)}`;
}

const PICK = { broken: ['Choose the broken video', 'Ones that Studio can see are broken are marked.'], good: ['Choose a good video', 'From the same camera, at the same settings.'], folder: ['Where to save them', 'Open a folder, then press the button. Not on the card itself.'], copy: ['Copy to another drive', 'Open a folder on another drive, then press the button.'] };
function pick(p) {
  const list = p.list, folders = p.for === 'folder' || p.for === 'copy', [name, under] = PICK[p.for];
  const row = (e) => (folders && !e.folder ? '' : `<button class="rs-file-row" data-do="${e.folder ? 'rsinto' : 'rsfile'}" data-to="${esc(e.path)}" data-name="${esc(e.name)}" data-bytes="${e.bytes || 0}"${p.for === 'good' && !e.folder && e.state !== 'fine' ? ' disabled' : ''}>${px(e.folder ? 'folder' : 'recording', 1)}<strong>${esc(e.name)}</strong><span class="m">${e.folder ? '' : `${{ broken: 'Won’t play, ', empty: 'Empty inside, ' }[e.state] || ''}${size(e.bytes)}`}</span></button>`);
  const rows = list ? list.entries.map(row).join('') : '';
  return `${head(name, under, ['rsunpick', '', 'Back'])}${wrong(p.problem)}<section class="panel rs-box">${list?.in ? `<div class="rs-row"><button class="b" data-do="rsinto" data-to="${esc(list.top ? '' : list.up)}">${icon.up}<span>Up</span></button><strong class="grow rs-file">${esc(list.in)}</strong>${folders ? button('rshere', p.for === 'copy' ? 'Copy here' : 'Save here', 'p') : ''}</div>` : ''}
<div class="rs-files">${rows || `<p class="m">${list ? folders ? 'No folders in here.' : 'No videos in here.' : 'Looking'}</p>`}</div>${list?.more ? '<p class="m">There are more. Only the newest are shown.</p>' : ''}
<form class="ask" data-ask="rspath"><input class="field" name="rspath" aria-label="Or type where it is" placeholder="Or paste where it is" autocomplete="off" spellcheck="false"><button class="b">Go</button></form></section>`;
}

export function rescuePage(d, ui) {
  const s = ui.rs;
  if (!d) return '<p class="m" role="status">One moment.</p>';
  if (d.error) return `<p>${esc(d.error)}</p>`;
  if (s.pick) return `<div class="rs">${pick(s.pick)}</div>`;
  const on = d.card?.name ? esc(d.card.name) : 'the card';
  const card = () => ({ looking: () => working('Looking for lost clips', 'You can carry on in the rest of Studio. Keep the card plugged in.', d.clips ? `${many(d.clips, 'file')} so far` : 'Nothing so far', `Reading ${on}`, `${size(d.done)} of ${size(d.all)}`, d),
    found: () => found(d, s), nothing: () => nothing(d), saved: () => saved(d),
    saving: () => working(d.of === 1 ? 'Saving your clip' : 'Saving your clips', 'Each one is checked once it’s saved. Keep the card plugged in.', `Clip ${Math.max(1, d.clips)} of ${d.of}`, `To ${esc(d.where)}`, `${size(d.done)} of ${size(d.all)}`, d),
    copying: () => working('Making a second copy', 'Each file is read back to see that it’s the same.', `${Math.floor(d.done / Math.max(1, d.all) * 100)}%`, 'To the other drive', '', d) }[d.phase] || (() => choose(d, s)))();
  return `<div class="rs">${s.at === 'card' ? card() : s.at === 'repair' ? repair(d, s) : start(d)}</div>`;
}

/** On Clips coming in, for when one is missing. */
export const missingClips = () => `<section class="panel update"><p><strong>Something missing?</strong> Studio can look for lost clips on the card.</p>${button('rsgo', 'Look for lost clips', '', ' data-to="card"')}</section>`;

export function rescueActions({ ui, call, refresh, show, say, open, data }) {
  const s = ui.rs = { at: 'start', way: '', card: '', off: {}, all: {}, dark: {}, broken: null, good: null, pick: null };
  const go = (at) => { Object.assign(s, { at, pick: null }); show(); scrollTo(0, 0); };
  const act = async (what, done) => {
    try { await call('/api/rescue', what); done?.(); await refresh(); return true; } catch (e) { say(e.message); await refresh(); return false; }
  };
  async function into(folder, shoot = '') {
    const p = s.pick;
    try {
      const list = await call(`/api/rescue/files?${new URLSearchParams(shoot ? { shoot } : { in: folder })}`);
      if (s.pick === p) Object.assign(p, { list, problem: '' });
    } catch (e) { if (s.pick === p) { p.problem = e.message; p.list ||= { in: '', entries: [] }; } }
    show();
  }
  const choosing = (what) => { s.pick = { for: what, list: null, problem: '' }; show(); scrollTo(0, 0); };
  const file = (path, name, bytes) => { s[s.pick.for] = { path, name, bytes: Number(bytes) }; s.pick = null; show(); };
  async function here(folder) {
    const p = s.pick;
    try {
      await call('/api/rescue', { do: p.for, path: folder });
      s.pick = null;
      await refresh();
    } catch (e) { p.problem = e.message; show(); }
  }
  return {
    // The drawing of a clip needs a browser that knows how it was filmed. One that doesn't keeps the plain picture.
    dark: (n) => { if (!s.dark[n]) { s.dark[n] = true; show(); } },
    recording: async (shoot) => { open(); go('repair'); s.good = s.broken = null; choosing('broken'); await into('', shoot); },
    sent(id, form) {
      if (id !== 'rspath') return false;
      const path = form.elements.rspath.value.trim().replace(/^"|"$/g, '');
      if (!path || !s.pick) return true;
      if (/\.(mp4|mov|m4v|insv|lrf|lrv)$/i.test(path) && ['broken', 'good'].includes(s.pick.for)) into(path.replace(/[\\/][^\\/]*$/, '')).then(() => { const e = s.pick?.list?.entries.find((x) => x.path === path); if (e) file(e.path, e.name, e.bytes); else if (s.pick) { s.pick.problem ||= `There’s no video at ${path}`; show(); } });
      else into(path);
      form.reset();
      return true;
    },
    does: {
      rsgo: (d) => { open(); go(d.to || 'start'); return refresh(); },
      rsat: (d) => go(d.to),
      rsagain: async (d) => { const p = data()?.phase; if (p === 'found' && !confirm('Leave these clips? Nothing is saved yet, and Studio would have to look again.')) return; if (await act({ do: 'again' })) { Object.assign(s, { off: {}, all: {}, dark: {}, way: '' }); go(d.to === 'start' && p === 'found' ? 'card' : d.to); } },
      rscard: (d) => { s.card = d.to; s.way = ''; show(); },
      rsway: (d) => { s.way = d.to; show(); },
      rslook: (d) => { Object.assign(s, { off: {}, all: {}, dark: {} }); return act({ do: 'look', card: d.to }); },
      rsstop: () => act({ do: 'stop' }),
      rsday: (d) => { s.off[d.to] = !s.off[d.to]; show(); },
      rsall: (d) => { s.all[d.to] = !s.all[d.to]; show(); },
      rssave: () => act({ do: 'save', clips: chosen(data(), s).map((c) => c.n) }, () => scrollTo(0, 0)),
      rsback: () => act({ do: 'back' }),
      rsshow: (d) => call('/api/rescue', { do: 'show', what: d.to }).then(({ url }) => url && visit(url)).catch((e) => say(e.message)),
      rspick: (d) => { choosing(d.to); return into(''); },
      rsunpick: () => { s.pick = null; show(); },
      rsinto: (d) => into(d.to),
      rsfile: (d) => file(d.to, d.name, d.bytes),
      rshere: () => here(s.pick.list.in),
      rsnogood: () => { s.good = null; show(); },
      rsrepair: () => act({ do: 'repair', path: s.broken.path, good: s.good?.path || '' }),
      rsstopfix: () => act({ do: 'stopfix' }),
      rsfixed: (d) => act({ do: 'fixed' }, () => { s.broken = s.good = null; go(d.to); }),
    },
  };
}
