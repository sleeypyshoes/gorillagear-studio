// Looks: how the lights were set, saved to go back to, in the same folders and projects as the other pages. It is the other half of
// Lights, where they are set.
import { thingList, thingPage } from './lists.js';
import { esc } from './page.js';

const says = (l) => [l.lights ? `${l.lights} light${l.lights === 1 ? '' : 's'}` : 'All lights off', l.kelvin && `${l.kelvin}K`, l.moving && 'with an animation', l.theirs && `for ${l.theirs}`].filter(Boolean).join(', ');

/** The switch between the two, at the top of both. */
export const lightsBar = (page, cls = '') => `<div class="sec-bar ${cls}"><div class="seg two-up" role="group" aria-label="Which one"><span class="thumb" style="transform:translateX(${page === 'looks' ? 100 : 0}%)" aria-hidden="true"></span>${[['lights', 'Lights'], ['looks', 'Looks']].map(([id, name]) => `<button data-do="page" data-to="${id}" aria-pressed="${page === id}">${name}</button>`).join('')}</div></div>`;

export function lookActions({ ui, call, refresh, show, say, projects, org, bin, openProject }) {
  ui.at ||= {};
  let list = [], problem = '', looked = 0;
  const top = () => { show(); scrollTo(0, 0); };
  const at = (id) => `/api/looks/${encodeURIComponent(id)}`;

  async function look() {
    looked = Date.now();
    try {
      const all = (await call('/api/looks')).looks;
      problem = '';
      list = all.map((l) => ({ id: l.id, name: l.name, parent: l.project || l.folder || null, at: l.at, made: -l.at, of: l, sub: says(l) }));
    } catch (e) {
      if (e.needsPin || e.lost) throw e;
      problem = e.message;
      list = [];
    }
  }
  const tell = async (path, send) => { try { return await call(path, send) || {}; } catch (e) { say(e.message); return undefined; } };
  const go = async (x) => { if (await tell(`${at(x.id)}/use`, {})) say(`The lights go to ${x.name}`); };

  async function over(x) {
    const said = await tell(at(x.id), { again: true });
    if (!said) return;
    await look();
    show();
    say(`${x.name} is now how the lights are`, said.undo && (async () => { if (await tell(at(x.id), { back: said.undo })) { await look(); say('Undone'); } }));
  }

  // The parts it can be for, those of its own project first
  function forPart(x) {
    const all = projects().projects.filter((p) => !p.archived), parts = [...all.filter((p) => p.id === x.parent), ...all.filter((p) => p.id !== x.parent)]
      .flatMap((p) => p.parts.map((y) => ({ id: y.id, name: y.name, sub: p.name, path: `/api/projects/${encodeURIComponent(p.id)}/parts/${encodeURIComponent(y.id)}`, was: y })));
    if (!parts.length) { say('There are no parts yet. Add one to a project first'); return; }
    org().choose({ title: `Use ${x.name} for…`, button: 'Use it for', list: parts, async put(p) {
      if (!await tell(p.path, { look: { id: x.id, name: x.name } })) return;
      await refresh();
      const { scene, look: before } = p.was;
      say(`Recording ${p.name} sets the lights to ${x.name}`, async () => {
        if (await tell(p.path, scene ? { scene } : { look: before || { id: '' } })) { await refresh(); say('Undone'); }
      });
    } });
  }

  const page = thingList({ ui, projects, call, refresh, say, top, bin, org, openProject, of: {
    id: 'looks', name: 'Looks', item: 'look', all: 'All looks',
    things: () => list,
    again: look,
    mine: () => true,
    gone: (id) => ({ app: 'multicam', id }),
    fresh: { name: 'Save the lights now', start: (to) => org().make('look', to.id || null) },
    make: async (to, name) => (await tell('/api/looks', { name, to }))?.id,
    first: (x) => ['Go to this look', () => go(x)],
    own: (x) => [['Save the lights over it', () => over(x)], ['Use it for a part…', () => forPart(x)]],
    rename: async (id, name) => (await tell(at(id), { name }) ? id : ''),
  } });

  const does = { lkgo: (d) => { const x = page.nodes().find((y) => y.key === d.key); return x && go(x); } };
  const press = (x) => `data-do="lkgo" data-key="${esc(x.key)}"`;
  return {
    does, page,
    looked: async () => { if (Date.now() - looked > 8000) { await look(); show(); } },
    at: (key) => { ui.at.looks = key; },
    html: () => lightsBar('looks', 'lk-bar') + thingPage({ ui, page, org: org(), find: 'Find a look', problem: projects()?.error || problem,
      empty: looked ? 'No looks yet. Set your lights how you like them, then press Save the lights now.' : 'Looking for your looks',
      row: (x) => org().row(x, { press: { attrs: press(x) }, act: `<button class="b sc-read" ${press(x)} aria-label="Go to ${esc(x.name)}">Go to it</button>` }) }),
  };
}
