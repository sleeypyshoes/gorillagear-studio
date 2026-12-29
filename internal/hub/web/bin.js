// The Archive and the recycle bin: one page each, for projects, parts, recordings, scripts, looks and scenes from every part of Studio.
import { icon } from './art.js';
import { esc } from './page.js';

const KINDS = { project: 'Project', part: 'Part', recording: 'Recording', script: 'Script', look: 'Look', scene: 'Scene', clip: 'Camera clip' };
const count = (n, one) => `${n} ${one}${n === 1 ? '' : 's'}`;
const and = (parts) => (parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`);
export const size = (n) => (n >= 1e9 ? `${(n / 1e9).toFixed(1)} GB` : n >= 1e6 ? `${Math.round(n / 1e6)} MB` : `${Math.max(1, Math.round(n / 1e3))} KB`);
export const long = (s) => (s < 60 ? count(Math.round(s), 'second') : s < 5400 ? count(Math.round(s / 60), 'minute') : `${(s / 3600).toFixed(1).replace('.0', '')} hours`);
const day = (at) => new Date(at).toLocaleDateString([], { day: 'numeric', month: 'long' });
function when(at) {
  const days = Math.round((new Date().setHours(12, 0, 0, 0) - new Date(at).setHours(12, 0, 0, 0)) / 864e5);
  return days === 0 ? 'today' : days === 1 ? 'yesterday' : `on ${day(at)}`;
}

/** What goes with something, in words: "6 recordings (48 minutes) and 3 scripts". Nothing, if it is only itself. */
export function inside(g) {
  const scripts = Array.isArray(g.scripts) ? g.scripts.length : g.scripts || 0;
  return and([g.recordings && `${count(g.recordings, 'recording')}${g.seconds ? ` (${long(g.seconds)})` : ''}`, scripts && count(scripts, 'script')].filter(Boolean));
}

/** Whether there's another copy, as far as is known. */
export function copies(k) {
  if (k.kind === 'clip') return 'May be the only copy, if the camera’s card has been wiped';
  if (!k.recordings) return '';
  if (!k.here) return 'No recording files on this machine';
  if (!k.only) return 'On Google Drive too';
  return k.only === k.recordings ? 'No copy on Google Drive that we know of' : `${k.only} of ${k.recordings} have no copy on Google Drive that we know of`;
}

const same = (k) => `data-kind="${esc(k.kind)}" data-app="${esc(k.app)}" data-id="${esc(k.id)}"`;

function row(k, busy) {
  const what = k.kind === 'recording' ? [KINDS.recording, k.seconds && long(k.seconds)] : [KINDS[k.kind] || 'Something', inside(k) && `with ${inside(k)}`];
  const facts = [what.filter(Boolean).join(', ') + (k.in ? `, from ${k.in}` : ''), k.bytes && `${size(k.bytes)} here`, copies(k),
    k.state === 'prompter' ? 'Only in the prompter’s list' : k.at && `${k.state === 'deleted' ? 'Deleted' : 'Archived'} ${when(k.at)}`].filter(Boolean);
  const button = (action, text, quiet) => `<button class="b${quiet ? ' q' : ''}" data-do="${action}" ${same(k)} aria-label="${text}: ${esc(k.name)}"${busy ? ' disabled' : ''}>${text}</button>`;
  const does = k.state === 'deleted' ? button('bnback', 'Restore') + button('bngone', 'Delete permanently', true)
    : k.state === 'archived' ? button('bnback', 'Restore') + button('bndelete', 'Delete', true)
      : button('bndelete', 'Delete', true);
  return `<section class="panel pj-bar"><div class="pj-words"><h2>${esc(k.name)}</h2><p class="m">${esc(facts.join('. '))}.</p></div><div class="pj-buttons">${does}</div></section>`;
}

/** The page, for ui.kept: "archive" or "bin". */
export function binPage(ui) {
  const bin = ui.kept === 'bin', b = ui.bin;
  const back = `<button class="b q pj-back" data-do="bnclose">${icon.back}Projects</button>`;
  const head = `<div class="pj-title"><h1 class="j">${bin ? 'Recycle bin' : 'Archive'}</h1><p class="m">${bin
    ? 'What you delete waits here with everything that went with it. Its files stay on this machine until you delete them permanently. Nothing on Google Drive is ever touched.'
    : 'Out of your lists, and kept for as long as you like. Restore puts things back where they were.'}</p></div>`;
  if (ui.binError) return `${back}${head}<p aria-live="polite">${esc(ui.binError)}</p>`;
  if (!b) return `${back}${head}<p class="m" aria-live="polite">Looking…</p>`;
  const items = b.items.filter((k) => (k.state === 'deleted') === bin), own = items.filter((k) => k.state === 'prompter'), kept = items.filter((k) => k.state !== 'prompter');
  const bytes = items.reduce((n, k) => n + k.bytes, 0), rows = (list) => `<div class="pj-list">${list.map((k) => row(k, ui.binBusy)).join('')}</div>`;
  const room = bin && b.total ? `<p class="m">${items.length && bytes ? `${size(bytes)} in the recycle bin. ` : ''}${size(b.free)} free of ${size(b.total)} on this machine.</p>` : '';
  return back + head + room + (ui.binBusy ? `<p aria-live="polite">${esc(ui.binBusy)}</p>` : '')
    + (kept.length ? rows(kept) : `<p>${bin ? 'The recycle bin is empty.' : 'Nothing is archived.'}</p>`)
    + (own.length ? `<div class="pj-list"><h2>Only on the prompter</h2><p class="m">Projects in the prompter’s own list that Studio doesn’t have.</p></div>${rows(own)}` : '')
    + b.not.map((t) => `<p class="m">${esc(t)}</p>`).join('')
    + (kept.length ? `<div class="pj-buttons"><button class="b" data-do="bnempty"${ui.binBusy ? ' disabled' : ''}>${bin ? 'Empty the recycle bin' : 'Empty the Archive'}</button></div>` : '');
}

export function binActions({ ui, call, refresh, show, say }) {
  Object.assign(ui, { kept: '', bin: null, binError: '', binBusy: '' });
  const top = () => { show(); scrollTo(0, 0); };
  const thing = (d) => ({ kind: d.kind, app: d.app || '', id: d.id });
  const found = (d) => ui.bin?.items.find((k) => k.kind === d.kind && k.app === (d.app || '') && k.id === d.id);

  async function look() {
    try { ui.bin = await call('/api/bin'); ui.binError = ''; } catch (e) { ui.binError = e.message; }
    show();
  }
  async function put(action, t) {
    try {
      const said = await call('/api/bin', { do: action, ...t });
      await refresh();
      if (ui.kept) await look();
      return said;
    } catch (e) {
      say(e.message);
      await refresh();
      if (ui.kept) await look();
    }
  }

  /** Archives or deletes something. It asks first only if other things go with it, and says how to undo it. */
  async function away(action, t, name) {
    let g;
    if (action === 'delete') {
      try { g = await call('/api/bin/about', t); } catch (e) { say(e.message); return false; }
      const its = inside(g);
      if (t.kind !== 'recording' && its) {
        const several = g.recordings + (g.scripts || []).length > 1;
        const others = t.kind === 'project' && g.recordings ? ' Files you put in its folder yourself stay where they are.' : '';
        if (!confirm(`Delete ${name}? Its ${its} ${several ? 'go' : 'goes'} with it. You can restore ${several ? 'them' : 'it'} from the recycle bin.${others}`)) return false;
      }
    }
    const said = await put(action, t);
    if (said) say(action === 'delete' ? `${name} is in the recycle bin${g.doing?.length ? `. ${g.doing.join('. ')}. That has stopped, and carries on if you restore it` : ''}` : `${name} is in the Archive`, () => put('restore', said.back));
    return !!said;
  }

  /**
   * Archives or deletes several things from a list, asking once, and gives back what undoes it. A recording that is in other
   * parts too, with from, only leaves the one it is in. Nothing, if the person said no or nothing went.
   */
  async function awayAll(list, how) {
    const folder = (x) => `/api/folders/${encodeURIComponent(x.id)}`;
    if (how === 'delete') {
      const g = { recordings: 0, seconds: 0, scripts: 0, projects: 0 };
      try {
        for (const x of list) {
          if (x.kind === 'recording' || x.app) continue; // it takes nothing with it
          const a = await (x.kind === 'folder' ? call(`${folder(x)}/about`) : call('/api/bin/about', { kind: x.kind, id: x.id }));
          g.recordings += a.recordings; g.seconds += a.seconds || 0; g.scripts += (a.scripts || []).length; g.projects += a.projects || 0;
        }
      } catch (e) { say(e.message); return undefined; }
      const its = and([g.projects && count(g.projects, 'project'), inside(g)].filter(Boolean)), several = g.projects + g.recordings + g.scripts > 1;
      const files = g.recordings && list.some((x) => x.kind === 'folder' || x.kind === 'project') ? ' Files you put in its folder yourself stay where they are.' : '';
      if (its && !confirm(`Delete ${list.length > 1 ? `${list.length} things` : list[0].name}? ${list.length > 1 ? 'Their' : 'Its'} ${its} ${several ? 'go' : 'goes'} with ${list.length > 1 ? 'them' : 'it'}. You can restore ${several || list.length > 1 ? 'them' : 'it'} from the recycle bin.${files}`)) return undefined;
    }
    const back = [];
    try {
      for (const x of list) {
        if (x.kind === 'folder') {
          const { projects } = await call(`${folder(x)}/bin`, { do: how });
          back.push([`${folder(x)}/bin`, { do: 'restore', projects }]);
        } else if (x.from) {
          await call('/api/move', { items: [{ kind: x.kind, id: x.id, from: x.from }], to: { kind: '', id: '' }, before: '' });
          back.push(['/api/copy', { items: [{ kind: x.kind, id: x.id }], to: x.to, before: '' }]);
        } else {
          const said = await call('/api/bin', { do: how, kind: x.kind, id: x.id, ...(x.app ? { app: x.app } : {}) });
          back.push(['/api/bin', { do: 'restore', ...(said.back || { kind: x.kind, id: x.id }) }]);
        }
      }
    } catch (e) { say(e.message); }
    await refresh();
    return back.length && (async () => {
      try { for (const [path, send] of back.reverse()) await call(path, send); } catch (e) { say(e.message); await refresh(); return false; }
      await refresh();
      return true;
    });
  }

  // What came of deleting for good: what it freed, and what was left as it wasn't the apps' own
  function told(v, name) {
    const left = v.left?.length ? ` Not everything was Studio’s, so this was left: ${v.left.join(', ')}.` : '';
    if (v.not?.length) return `${v.deleted ? `${count(v.deleted, 'thing')} deleted. ` : ''}${v.not.join(' ')}`;
    return `${name} deleted permanently.${v.freed ? ` ${size(v.freed)} freed.` : ''}${left}`;
  }
  async function gone(action, t, name) {
    ui.binBusy = 'Deleting. This can take a while…';
    show();
    const said = await put(action, t);
    ui.binBusy = '';
    if (said) say(told(said, name)); else show();
  }
  const only = (n, all) => (!n ? '' : n === 1 && all === 1 ? ' It isn’t known to be on Google Drive, so this may be the only copy.' : ` ${n} of its ${all} recordings aren’t known to be on Google Drive, so these may be the only copies.`);

  return {
    away,
    awayAll,
    does: {
      bnopen: (d) => { Object.assign(ui, { kept: d.what, bin: null, binError: '' }); top(); return look(); },
      bnclose: () => { ui.kept = ''; top(); },
      bnback: async (d) => { const k = found(d); if (k && await put('restore', thing(d))) say(`${k.name} is back`); },
      bndelete: (d) => { const k = found(d); return k && away('delete', thing(d), k.name); },
      bngone: (d) => {
        const k = found(d), its = k && k.kind !== 'recording' && inside(k);
        if (!k || !confirm(`Delete ${k.name} permanently?${its ? ` Its ${its} go too.` : ''}${k.kind === 'clip' ? ' This may be the only copy, if the camera’s card has been wiped.' : only(k.only, k.recordings)} This can’t be undone.`)) return;
        return gone('forever', thing(d), k.name);
      },
      bnempty: () => {
        const bin = ui.kept === 'bin', list = ui.bin.items.filter((k) => k.state === (bin ? 'deleted' : 'archived')), sum = (f) => list.reduce((n, k) => n + (k[f] || 0), 0);
        const recs = sum('recordings'), clips = list.filter((k) => k.kind === 'clip').length, bytes = sum('bytes');
        if (!confirm(`${bin ? 'Empty the recycle bin' : 'Delete everything in the Archive permanently'}? ${list.length === 1 ? 'What is in it goes' : `All ${list.length} things in it go`} permanently from this machine${recs || clips ? `, with ${and([recs && count(recs, 'recording'), clips && count(clips, 'camera clip')].filter(Boolean))}${bytes ? ` (${size(bytes)})` : ''}` : ''}.${sum('only') ? ` ${sum('only')} of ${recs + clips} may have no other copy.` : ''} This can’t be undone.`)) return;
        return gone(bin ? 'empty' : 'clear', {}, 'Everything');
      },
    },
  };
}
