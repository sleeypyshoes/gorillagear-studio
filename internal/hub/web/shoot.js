// One shoot on Home: what is happening to it, its timeline and its steps.
import { cards, icon, px } from './art.js';
import { esc } from './page.js';

const STEPS = [
  ['Bring in clips', ['ingest']],
  ['Clean sound', ['clean', 'enhance']],
  ['Make edit', ['conform']],
  ['Sync', ['sync']],
  ['Deliver', ['deliver']],
];

const count = (n, one, many = one + 's') => `${n} ${n === 1 ? one : many}`;
const clock = (ts) => new Date(ts).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
const over = (st) => st.state === 'done' || st.state === 'skipped';

// The app that is waiting for a press.
const holder = (s) => { const app = s.steps.find((st) => st.held)?.app; return !app || app === 'piprompter' ? 'PiPrompter' : app; };

// The words at the top. owner is the machine doing the work, if we know it.
function words(s, status, owner) {
  const who = !owner ? s.machine || 'The machine' : ({ 'Raspberry Pi': 'Your Pi', Computer: 'Your computer' })[owner.label] || owner.label;
  const at = s.changed && clock(s.changed);
  const quiet = s.updated ? (s.moving ? '' : ` Last saved at ${at}.`) : at && Date.now() - s.changed > 30 * 60e3 ? ` Nothing new since ${at}.` : '';
  switch (status) {
    case 'working': return [`${who}’s on it.`, `Nothing for you to do. Leave it switched on until it’s finished.${quiet}`];
    case 'recording': return ['Waiting while you record.', 'Recording comes first. This carries on by itself when you stop.'];
    case 'start': return ['Waiting for you to start.', `Nothing happens until you start it in ${holder(s)}.`];
    case 'upload': return ['Waiting for you to upload.', `${s.has_edit ? 'Your edit is ready. ' : ''}Nothing is uploaded until you press Send in ${holder(s)}.`];
    case 'queued': return ['Waiting to start.', 'It’s in the queue.'];
    case 'ready': return [s.has_edit ? 'Your edit is ready.' : 'All done.', 'Nothing to check.'];
    case 'check': return [s.has_edit ? 'Your edit is ready.' : 'All done.', !s.notes.length ? 'One of the steps didn’t work.' : `There ${s.notes.length === 1 ? 'is 1 thing' : `are ${s.notes.length} things`} to check.`];
    case 'stopped': return ['Stopped.', s.notes.length ? 'This is what it said.' : 'It didn’t say why. Open the app that was working to see more.'];
    case 'cutoff': return ['Stopped. It will carry on.', `${who} was cut off part way. It carries on when the app doing it opens again.`];
    case 'newer': return ['Made by a newer version.', 'Update the hub to see this shoot.'];
    case 'damaged': return ['Can’t read the progress.', 'The jobs.json file in this shoot is damaged. The footage isn’t affected.'];
    default: return ['Recorded.', 'Nothing has been done with it yet.'];
  }
}

function groups(s) {
  const found = [];
  for (const st of s.steps) {
    const known = STEPS.find(([, ids]) => ids.includes(st.step));
    const name = known ? known[0] : st.step;
    const g = found.find((x) => x.name === name);
    if (g) g.parts.push(st); else found.push({ name, parts: [st] });
  }
  return found.map(({ name, parts }) => {
    const at = parts.find((p) => p.state === 'failed') || parts.find((p) => p.state === 'running');
    const state = at ? at.state : parts.every(over) ? (parts.every((p) => p.state === 'skipped') ? 'skipped' : 'done') : 'waiting';
    return { name, state, progress: at?.progress, held: state === 'waiting' && parts.some((p) => p.held) };
  });
}

function step(g, status) {
  const paused = (status === 'recording' || status === 'cutoff') && g.state === 'running';
  const mark = { done: 'var(--ok)', skipped: 'var(--muted)', failed: 'var(--error-text)', running: paused ? 'var(--warn)' : 'var(--accent-text)' }[g.state] || 'var(--line)';
  const note = { skipped: 'Skipped', failed: 'Stopped', running: paused ? 'Waiting' : g.progress > 0 ? `${Math.min(100, Math.round(g.progress * 100))}%` : 'Working' }[g.state] || (g.held ? 'Waiting for you' : '');
  const active = g.state === 'running' || g.state === 'failed';
  return `<div style="display:flex;align-items:flex-start;gap:9px;color:${g.state === 'waiting' || g.state === 'skipped' ? 'var(--muted)' : 'var(--text)'}"><span style="width:20px;height:20px;flex:none;display:grid;place-items:center;color:${mark}">${g.state === 'done' ? icon.tick : `<span style="width:11px;height:11px;border-radius:50%;background:${active ? mark : 'transparent'};border:2px solid ${mark}"></span>`}</span><span style="display:flex;flex-direction:column"><span style="font-weight:600;font-size:14px">${esc(g.name)}</span><span class="m" style="font-size:13px;font-variant-numeric:tabular-nums">${note}</span></span></div>`;
}

// Takes laid end to end, one lane for each camera or recorder. Clips sit a
// little out of line until the sync is done, then slide into place.
function timeline(s, steps) {
  if (!s.takes.length || !s.devices.length) return '';
  const gap = 3;
  const total = s.takes.reduce((n, t) => n + t.end - t.start, 0);
  const scale = (100 - gap * (s.takes.length - 1)) / total;
  if (scale <= 0) return '';
  const sync = steps.find((g) => g.name === 'Sync');
  const finished = ['ready', 'check', 'upload'].includes(s.status);
  const share = finished || sync?.state === 'done' ? 1 : sync?.state === 'running' ? sync.progress || 0 : 0;
  const clips = [];
  // A camera is only listed when it has clips. One that no take speaks of, such as an action camera, is drawn like a recorder.
  const known = new Set(s.takes.flatMap((t) => t.cameras));
  let x = 0;
  for (const t of s.takes) {
    s.devices.forEach((d, lane) => {
      if (d.kind === 'camera' && known.has(d.id) && !t.cameras.includes(d.id)) return;
      clips.push({ lane, d, t, x, w: (t.end - t.start) * scale });
    });
    x += (t.end - t.start) * scale + gap;
  }
  const synced = Math.floor(share * clips.length + 1e-6);
  const lanes = s.devices.map(() => []);
  clips.forEach((c, i) => {
    const inPlace = i < synced;
    const off = inPlace || c.lane === 0 ? 0 : ((i * 7) % 5 - 2) * 0.7 || 1;
    const left = Math.max(0, Math.min(100 - c.w, c.x + off));
    lanes[c.lane].push(`<div class="clip ${inPlace ? (finished ? 'base' : 'in') : ''}" style="left:${left.toFixed(2)}%;width:${c.w.toFixed(2)}%"></div>`);
  });
  if (finished) {
    // With one camera there is nothing to switch between: it is the picture all the way through.
    const shown = (t) => { const own = clips.filter((c) => c.t === t && c.d.kind === 'camera'); return !t.cuts.length && own.length === 1 ? [{ camera: own[0].d.id, at: t.start }] : t.cuts; };
    clips.forEach((c) => shown(c.t).forEach((cut, i, cuts) => {
      if (cut.camera !== c.d.id) return;
      const end = cuts[i + 1]?.at ?? c.t.end;
      lanes[c.lane].push(`<div class="clip in" style="left:${(c.x + (cut.at - c.t.start) * scale).toFixed(2)}%;width:${((end - cut.at) * scale).toFixed(2)}%"></div>`);
    }));
  }
  return `<div style="display:flex;flex-direction:column;gap:5px" role="img" aria-label="The clips from each camera and recorder on a timeline">${s.devices.map((d, i) => `<div style="display:flex;align-items:center;gap:12px"><span class="m" title="${esc(d.name)}" style="width:72px;flex:none;font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(d.name)}</span><div class="lane" style="position:relative;flex:1;background:var(--bg);border-radius:6px;overflow:hidden">${lanes[i].join('')}</div></div>`).join('')}</div>`;
}

// The picture beside what a shoot is doing.
const SHOWS = { recording: ['cameras', 4, true], working: ['sync', 4, true], ready: ['edit', 4], check: ['edit', 4], upload: ['cloud', 4], stopped: ['warn', 4], cutoff: ['warn', 4], filmed: ['card', 4] };

export function shootPanel({ shoot: s, all, status, owner, canOpen, canTry = false, hint = '' }) {
  const [title, text] = words(s, status, owner);
  const steps = groups(s);
  const cameras = s.devices.filter((d) => d.kind === 'camera').length;
  const facts = [s.takes.length && count(s.takes.length, 'take'), cameras && count(cameras, 'camera')].filter(Boolean).join(', ');
  const name = all.length > 1
    ? `<select class="pickshoot" id="pickshoot" aria-label="Shoot">${all.map((x) => `<option value="${esc(x.key)}"${x.key === s.key ? ' selected' : ''}>${esc(x.name)}</option>`).join('')}</select>`
    : `<span>${esc(s.name)}</span>`;
  const notes = s.notes.map((n) => `<div class="dotrow"><span style="color:var(--warn);display:flex">${icon.warn}</span><p>${esc(n)}</p></div>`).join('');
  const does = [
    canTry && status === 'stopped' ? `<button class="b p" data-do="tryagain" data-key="${esc(s.key)}">Try again</button>` : '',
    canOpen && s.has_edit ? `<button class="b p" data-do="shoot" data-key="${esc(s.key)}" data-what="edit">Open the edit</button>` : '',
    canOpen ? `<button class="b" data-do="shoot" data-key="${esc(s.key)}" data-what="folder">Show the folder</button>` : '',
  ].join('');
  const bring = canOpen && s.import ? `<p class="m" style="font-size:14px;max-width:72ch;text-wrap:pretty">Premiere opens an empty project. To see the timeline there, choose File, Import, and pick <strong>${esc(s.import)}</strong> from the shoot’s XML folder.</p>` : '';
  const buttons = does && `<div class="acts">${does}</div>`;
  return `<section class="panel job"><div style="display:flex;align-items:center;justify-content:space-between;gap:16px;font-size:14px" class="m">${name}<span style="font-variant-numeric:tabular-nums">${facts}</span></div>
<div style="display:flex;flex-direction:column;gap:8px" role="status"><h1 class="j h titled" style="text-wrap:balance">${SHOWS[status] ? px(...(status === 'working' && steps.some((g) => g.name === 'Make edit' && g.state === 'running') ? ['reel', 4, true] : SHOWS[status])) : ''}<span>${esc(title)}</span></h1><p class="m" style="font-size:16px;max-width:72ch;text-wrap:pretty">${esc(text)}</p></div>
${timeline(s, steps)}<div class="steps">${steps.map((g) => step(g, status)).join('')}</div>${notes ? `<div style="display:flex;flex-direction:column;gap:10px">${notes}</div>` : ''}${bring}${buttons}${hint}</section>`;
}

export function emptyPanel(looking, here) {
  const [title, text] = looking
    ? ['No shoots yet.', 'They show up here once something is recorded.']
    : ['Where are your shoots?', here ? 'Pick the folder they’re kept in, and they show up here.' : 'Pick the folder they’re kept in. That’s done on the machine itself.'];
  return `<section class="panel job"><div style="display:flex;flex-direction:column;gap:8px"><h1 class="j h" style="text-wrap:balance">${title}</h1><p class="m" style="font-size:16px">${text}</p></div><div class="cards">${cards}</div>${!looking && here ? '<div class="acts"><button class="b p" data-do="page" data-to="settings">Choose the folder</button></div>' : ''}</section>`;
}

/** The clips coming in from a card or a camera, while there are any, on Home and at the top of Projects. The page for one that went astray is behind it. */
export const clipsTile = (c) => (c?.line ? `<section class="panel update clips"><p><strong>Clips coming in.</strong> ${esc(c.line)}</p><button class="b" data-do="page" data-to="clips">See the clips</button></section>` : '');
