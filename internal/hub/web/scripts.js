// Scripts: a page to write one on, and the place in Projects for the ones that are in no project. The others are listed in their project.
import { icon } from './art.js';
import { thingList, thingPage } from './lists.js';
import { esc } from './page.js';

const words = (n) => {
  if (n === null || n === undefined) return '';
  const min = Math.round(n / 150); // about how fast somebody reads out loud
  return `${n.toLocaleString('en-GB')} word${n === 1 ? '' : 's'}, ${n < 50 ? 'under a minute' : min <= 1 ? 'about a minute' : `about ${min} minutes`}`;
};
const count = (text) => text.split(/\s+/).filter((w) => /[\p{L}\p{N}]/u.test(w)).length;
const idOf = (s) => `${s.source}/${s.filename}`;
const refOf = (id) => { const i = id.indexOf('/'); return { source: id.slice(0, i), filename: id.slice(i + 1) }; };

export function scriptActions({ ui, call, refresh, show, say, projects, here, org, bin, openPrompter, showScript, openProject, turnTo, turnBack }) {
  Object.assign(ui, { script: null });
  ui.at ||= {};
  let list = [], problem = '', looked = 0, finding = 0;
  const lines = { q: '', of: new Map() }; // the line of each script that has the words that are looked for
  const top = () => { show(); scrollTo(0, 0); };
  const loose = () => list.filter((x) => !x.of.project);

  /** Starts a new one. after(made) is told of it once it is saved. */
  function write(to, name = '', after = null) {
    turnTo();
    ui.script = { fresh: true, to, name, text: '', was: '', after };
    top();
    document.getElementById(name ? 'scwords' : 'scname')?.focus();
  }

  async function look() {
    looked = Date.now();
    try {
      const all = (await call('/api/scripts')).scripts;
      problem = '';
      list = all.filter((s) => s.source !== 'samples').map((s) => ({ id: idOf(s), name: s.title, parent: s.project || s.folder || null, at: s.at, made: s.edited, of: s,
        sub: [words(s.words), s.source !== 'saved' && 'from your scripts folder', s.theirs && `in ${s.theirs} on the prompter`].filter(Boolean).join(', ') || 'Script' }));
    } catch (e) {
      if (e.needsPin || e.lost) throw e;
      problem = e.message;
      list = [];
    }
  }

  const page = thingList({ ui, projects, call, refresh, say, top, bin, org, openProject, of: {
    id: 'scripts', name: 'Scripts with no project', item: 'script', all: 'Scripts with no project',
    up: ['Projects', 'Projects', 'data-do="page" data-to="projects"'],
    loose: () => loose().length,
    things: () => list,
    again: look,
    mine: (x) => x.of.source === 'saved', // the others are files of the person's own, in a folder that they chose
    gone: (id) => ({ app: 'piprompter', id: refOf(id).filename }),
    fresh: { name: 'New script', start: write },
    first: (x) => ['Open to edit', () => open(x)],
    own: (x) => [['Read it on the prompter', () => does.scread({ id: x.id })], here()?.linked && page.renames(x) && ['Send to the other machine', () => does.scsend({ id: x.id, name: x.name })]],
    async rename(id, name) {
      try { return idOf(await call('/api/scripts/change', { filename: refOf(id).filename, name })); } catch (e) { say(e.message); return ''; }
    },
    // Words in a script are looked for by the prompter, once the typing stops
    finds(q) {
      clearTimeout(finding);
      if (q.trim().length < 2) return;
      finding = setTimeout(async () => {
        try {
          const got = await call(`/api/scripts/find?q=${encodeURIComponent(q)}`);
          Object.assign(lines, { q, of: new Map((got.found || []).map((f) => [idOf(f), f.line])) });
          show();
        } catch { /* the names are still looked in */ }
      }, 300);
    },
    found: (x, q) => x.kind === 'script' && lines.q === q && lines.of.has(x.id),
  } });

  async function open(x) {
    const s = x.of;
    try {
      const { text } = await call(`/api/scripts/words?${new URLSearchParams({ filename: s.filename, source: s.source })}`);
      turnTo();
      ui.script = { id: x.id, filename: s.filename, source: s.source, name: s.title, text, was: text };
      top();
      document.getElementById('scwords').value = text; // a box that was typed in keeps what was typed
    } catch (e) { say(e.message); }
  }
  const typed = () => {
    const s = ui.script, box = document.getElementById('scwords');
    if (!s || !box) return s;
    s.now = box.value;
    s.title = document.getElementById('scname')?.value.trim() ?? s.name;
    return s;
  };
  const same = (a, b) => a.replace(/\r\n/g, '\n') === b.replace(/\r\n/g, '\n');
  const unsaved = () => { const s = typed(); return !!s && s.now !== undefined && (!same(s.now, s.was) || s.title !== s.name) && !(s.fresh && !s.now.trim()); };
  const mayGo = () => !unsaved() || confirm('Leave without saving? What you changed in this script is lost.');
  addEventListener('beforeunload', (e) => { if (unsaved()) e.preventDefault(); });

  const does = {
    scopen: (d) => { const x = page.nodes().find((y) => y.key === d.key); return x && open(x); },
    scback: () => { if (mayGo()) { ui.script = null; if (!turnBack()) top(); } },
    scmove: (d) => org().pick([d.key]),
    async scsave() {
      const s = typed();
      if (!s.now.trim()) { say('Write some words first'); document.getElementById('scwords').focus(); return false; }
      const name = s.title || s.now.trim().split('\n')[0].replace(/^#+\s*/, '').slice(0, 60);
      try {
        if (s.fresh) {
          const made = await call('/api/scripts', { name, text: s.now, project: s.to.kind === 'project' ? s.to.id : '', folder: s.to.kind === 'folder' ? s.to.id : '' });
          ui.script = { id: idOf(made), filename: made.filename, source: made.source, name: made.title, text: s.now, was: s.now };
          say(`${made.title} is saved`);
          await s.after?.(made);
        } else {
          const words_ = !same(s.now, s.was), got = await call('/api/scripts/change', { filename: s.filename, ...(words_ ? { text: s.now, was: s.was } : {}), ...(name !== s.name ? { name } : {}) });
          ui.script = { id: idOf(got), filename: got.filename, source: got.source, name: got.title, text: s.now, was: s.now };
          say(`${got.title} is saved`, got.before && (async () => {
            try { await call('/api/scripts/back', { filename: got.filename, before: got.before }); } catch (e) { say(e.message); return; }
            await look();
            const x = page.nodes().find((y) => y.id === idOf(got));
            if (ui.script?.id === idOf(got) && x) await open(x);
            say('Undone');
          }));
        }
      } catch (e) { say(e.message); return false; }
      await look();
      await refresh();
      return true;
    },
    async scread(d) {
      if (ui.script && unsaved() && !await does.scsave()) return;
      const id = ui.script?.id || d.id;
      try {
        const asked = await showScript(refOf(id), ui.script?.name || list.find((x) => idOf(x) === id)?.title || '');
        if (!asked) return;
        if (asked === 'done') { ui.script = null; show(); return; }
        await call('/api/scripts/read', refOf(id));
      } catch (e) { say(e.message); return; }
      ui.script = null;
      openPrompter();
    },
    async scsend(d) {
      const { filename } = refOf(d.id);
      try {
        let said = await call('/api/scripts/send', { filename });
        if (said.state.startsWith('not sent')) {
          if (!confirm(`${said.to} has a script called ${d.name} that says something else. Put this one in its place?`)) return;
          said = await call('/api/scripts/send', { filename, replace: true });
        }
        say(said.state.startsWith('there already') ? `${d.name} is on ${said.to} already, with the same words` : `${d.name} is on ${said.to} now${said.called_there ? `, called ${said.called_there.replace(/\.md$/, '')}` : ''}`);
      } catch (e) { say(e.message); }
    },
  };

  function writePage(s) {
    const mine = s.fresh || s.source === 'saved', at = s.fresh && s.to.id ? page.nodes().find((x) => x.key === s.to.id)?.name : '';
    const n = count(s.now ?? s.text);
    return `<div><button class="b q pj-back" data-do="scback">${icon.back}${esc(ui.back || 'Scripts with no project')}</button></div>
<div class="sc-top"><input class="field" id="scname" aria-label="Name of the script" placeholder="Name of the script" value="${esc(s.name)}" maxlength="80" autocomplete="off"${mine ? '' : ' readonly'}>
<div class="pj-buttons">${mine ? '<button class="b p" data-do="scsave">Save</button>' : ''}${s.fresh ? '' : `<button class="b" data-do="scread" data-id="${esc(s.id)}">Read it on the prompter</button>`}</div></div>
<p class="m" id="sccount" aria-live="off">${mine ? n ? words(n) : at ? `It goes in ${esc(at)}.` : 'Type or paste your words.' : 'This one is a file in your own scripts folder, so it is changed there. Duplicate it to have one you can change here.'}</p>
<textarea class="field sc-words" id="scwords" aria-label="The words" spellcheck="true" maxlength="200000"${mine ? '' : ' readonly'}>\n${esc(s.text)}</textarea>`;
  }

  return {
    does, page, mayGo, write, loose,
    all: () => list,
    finds: (q) => page.finds(q),
    lines: () => lines.of,
    /** The line of a script that has the words that are looked for, if they are in it. */
    said: (id, q) => (q && lines.q === q && lines.of.get(id)) || '',
    leave: () => { ui.script = null; },
    /** The hub has just been asked how things are. The scripts are asked for less often than that. */
    looked: async () => { if (Date.now() - looked > 8000) { await look(); show(); } },
    typing(t) { if (t.id === 'scwords' || t.id === 'scname') { typed(); const n = count(ui.script.now), p = document.getElementById('sccount'); if (n) p.textContent = words(n); } },
    at: (key) => { ui.script = null; ui.at.scripts = key; },
    /** Open one to edit, from another page. */
    edit: (s) => open({ id: idOf(s), of: s }),
    html: () => (ui.script && !ui.kept ? writePage(ui.script) : thingPage({ ui, page, org: org(), find: 'Find a script, or words in one', problem: projects()?.error || problem,
      empty: !looked ? 'Looking for your scripts' : list.length ? 'Every script is in a project.' : 'No scripts yet. Press New script to write your first.',
      row: (x) => org().row(x, { press: { attrs: `data-do="scopen" data-key="${esc(x.key)}"` }, ...(org().o.q && lines.of.get(x.id) && lines.q === org().o.q ? { sub: `“${lines.of.get(x.id)}”` } : {}),
        act: `${x.of.project ? '' : `<button class="b sc-put" data-do="scmove" data-key="${esc(x.key)}" aria-label="Put ${esc(x.name)} in a project">Put in a project</button>`}<button class="b sc-read" data-do="scread" data-id="${esc(x.id)}" aria-label="Read ${esc(x.name)} on the prompter">Read it</button>` }) })),
  };
}
