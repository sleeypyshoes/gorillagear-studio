// A page that lists things of one kind, such as scripts, in the same folders and projects as every other page. What is on such a
// page besides (what a thing says of itself, its own entries in the menu) comes from the page: see scripts.js.
import { icon, px } from './art.js';
import { binPage } from './bin.js';
import { lastUsed, many } from './organise.js';
import { esc } from './page.js';

/**
 * What organise.js asks of such a page. of:
 *   id, name, item, all     'scripts', 'Scripts', 'script', 'All scripts'
 *   things()                [{ id, name, parent, at, made, sub, of, app }], from what was fetched last
 *   again()                 fetches them again, after something was done
 *   first(x), own(x)        for one thing: what a press does, and its own entries in the menu
 *   fresh(parent)           starts a new one there. New is what that is called
 *   rename(x, name)         gives back its id from then on, or nothing
 *   make(to, name)          only if one is made in the list with a plain name: gives back its id
 *   up                      [name, name in the folders, attributes of its press], if this page is a place in another one. It then
 *                           lists only what is in no project, and a project opens on its own page
 */
export function thingList({ ui, projects, call, refresh, say, top, bin, org, openProject, of }) {
  const at = () => ui.at[of.id];
  const wire = (x) => ({ kind: x.kind, id: x.id });
  let made = [], from = [];

  function nodes() {
    const d = projects(), things = of.things();
    if (from[0] === d && from[1] === things) return made;
    from = [d, things];
    if (!d || d.error) { made = []; return made; }
    const folders = d.folders.filter((f) => !f.for || f.for === of.id), open = d.projects.filter((p) => !p.archived);
    const places = new Set([...folders, ...open].map((x) => x.id)), away = new Set(d.projects.filter((p) => p.archived).map((p) => p.id));
    const its = things.filter((x) => !away.has(x.parent)).map((x) => ({ ...x, key: `${of.item}:${x.id}`, kind: of.item, parent: places.has(x.parent) ? x.parent : null }));
    const ownProject = new Set(open.map((p) => p.id));
    const up = new Map([...folders, ...open].map((x) => [x.id, x.in])), n = new Map();
    for (const x of its) for (let p = x.parent, deep = 0; p && deep < 20 && !(of.up && ownProject.has(p)); p = up.get(p), deep++) n.set(p, (n.get(p) || 0) + 1);
    const holds = (id) => (n.get(id) ? many(n.get(id), of.item) : `No ${of.item}s yet`);
    made = [
      ...folders.map((f) => ({ key: f.id, kind: 'folder', id: f.id, parent: f.in || null, name: f.name, at: f.at, made: f.created, sub: holds(f.id), quiet: !!of.up && !f.for && !n.get(f.id) })),
      ...open.map((p) => ({ key: p.id, kind: 'project', id: p.id, parent: p.in || null, name: p.name, at: p.at, made: p.created, used: lastUsed(p), sub: holds(p.id) })),
      ...its,
    ];
    return made;
  }
  const node = (key) => nodes().find((x) => x.key === key);
  const place = (key) => (key ? { kind: node(key)?.kind, id: key } : { kind: '', id: '' });
  const bare = (key) => (node(key)?.kind === of.item ? node(key).id : key);
  const again = async () => { await of.again(); await refresh(); };
  const send = async (path, body) => { try { const said = await call(path, body); await again(); return said || {}; } catch (e) { say(e.message); await again(); return undefined; } };
  // Folders and projects can be moved together, but not with anything else
  const sorted = (list) => [list.filter((x) => x.kind !== of.item), list.filter((x) => x.kind === of.item)].filter((l) => l.length);

  const self = {
    name: of.name, all: of.all, item: of.item, up: of.up, nodes,
    lists: (x) => !of.up || x.kind !== 'project' && !x.quiet,
    at: () => ui.kept || (node(at()) ? at() : null),
    go(key) { if (of.up && node(key)?.kind === 'project') return openProject(key); Object.assign(ui, { kept: '' }); ui.at[of.id] = key; return top(); },
    side: (fixed) => (of.up ? fixed(of.name, px('script', 1), 'data-org="go"', self.at() === null, 'top', of.loose()) : '') + fixed('Archive', px('box', 1), 'data-do="bnopen" data-what="archive"', ui.kept === 'archive', 'archive')
      + fixed('Recycle bin', px('parcel', 1), 'data-do="bnopen" data-what="bin"', ui.kept === 'bin', 'bin'),
    adds: () => (ui.kept ? null : [of.fresh.name, of.item]),
    add: (kind, key) => { if (kind !== of.item) return false; of.fresh.start(node(key) ? place(key) : place(null)); return true; },
    folders: (key) => !ui.kept && node(key)?.kind !== 'project',
    renames: (x) => x.kind !== of.item || of.mine(x),
    finds: of.finds, found: of.found,

    first: (x) => (x.kind === of.item ? of.first(x) : ['Open', () => self.go(x.key)]),
    own(list) {
      const [x] = list;
      if (list.length > 1) return [];
      if (x.kind === of.item) return of.own(x);
      return [[`${of.fresh.name} in it`, () => of.fresh.start(place(x.key))],
        x.kind === 'folder' ? ['New folder in it', () => org().make('folder', x.key)] : ['Open it in Projects', () => openProject(x.id)]];
    },

    async move(list, to, before) {
      for (const some of sorted(list)) if (!await send('/api/move', { items: some.map(wire), to: place(to), before: bare(before) })) return false;
      return true;
    },
    async copy(list, to, before) {
      const back = [];
      for (const some of sorted(list)) {
        const said = await send('/api/copy', { items: some.map(wire), to: place(to), before: bare(before) });
        if (!said) break;
        back.push(...said.made);
      }
      return back.length && (async () => {
        for (const m of back.reverse()) {
          const ok = m.kind === 'folder' ? await send(`/api/folders/${encodeURIComponent(m.id)}/bin`, { do: 'delete' })
            : await send('/api/bin', { do: 'delete', kind: m.kind, ...(m.kind === of.item ? of.gone(m.id) : { id: m.id }) });
          if (!ok) return false;
        }
        return true;
      });
    },
    async rename(x, name) {
      const id = x.kind === of.item && (now.get(x.id) || x.id); // an undo is asked with the id it had before
      if (id) { const is = await of.rename(id, name); if (is) now.set(x.id, is); await again(); return !!is; }
      return !!await send(x.kind === 'folder' ? `/api/folders/${encodeURIComponent(x.id)}` : `/api/projects/${encodeURIComponent(x.id)}`, { name });
    },
    async make(kind, parent, name) {
      if (kind === of.item) { const id = await of.make(place(parent), name); await again(); return id && `${of.item}:${id}`; }
      return (await send('/api/folders', { name, in: parent || '', for: of.id }))?.id;
    },
    // What is in a folder goes with it, and comes back with it
    async away(list, how) {
      const its = list.filter((x) => x.kind === 'folder').flatMap((x) => inside(x.key)).filter((x) => !list.includes(x));
      const back = await bin.awayAll([...list, ...its].map((x) => ({ kind: x.kind, name: x.name, id: x.id, ...(x.kind === of.item ? of.gone(x.id) : {}) })), how);
      await again();
      return back && (async () => { const ok = await back(); await again(); return ok; });
    },
  };
  const now = new Map();
  const inside = (key) => nodes().filter((x) => x.parent === key).flatMap((x) => (x.kind === of.item ? [x] : x.kind === 'folder' ? inside(x.key) : []));
  return self;
}

/** The page itself: where it is, what can be done, and the list. row(x) draws one of the things, and door is what an empty page says. */
export function thingPage({ ui, page, org, find, row, problem, empty }) {
  if (ui.kept) return binPage(ui);
  const at = org.get(page.at()), found = org.found()?.filter(page.lists);
  const line = (x) => (x.kind === page.item ? row(x) : org.row(x));
  const head = org.crumbs() + org.head(at ? at.kind : page.item, at ? at.name : page.name, at ? esc(at.sub) : '');
  if (problem) return head + `<section class="panel pj-bar"><span style="color:var(--warn);display:flex">${icon.warn}</span><div class="pj-words"><p>${esc(problem)}</p></div></section>`;
  const rows = found ? `<p class="m" role="status">${many(found.length, 'thing')} with “${esc(org.o.q.trim())}”</p>${org.list(found.map(line).join(''), 'Nothing here has that in it.')}`
    : org.list(org.sorted(at ? at.key : null).filter(page.lists).map(line).join(''), at ? `Nothing here yet. Drag ${page.item}s here, or right-click for the menu.` : empty);
  return head + org.tools(find, { adds: page.adds(page.at()) }) + rows + (at || found ? '' : '<div class="pj-buttons onlysmall"><button class="b q" data-do="bnopen" data-what="archive">Archive</button><button class="b q" data-do="bnopen" data-what="bin">Recycle bin</button></div>');
}
