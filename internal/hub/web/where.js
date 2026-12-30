// "Where should the script show?": the screens there are, with a tick for each that is to have the script. It is asked when more than one
// is awake. The same ones are ticked the next time, so most of the time it is one press.
import { kindOfMachine, nameOf, picture, shows, kindOf } from './letin.js';
import { esc } from './page.js';

const KEPT = 'scriptScreens';
const last = () => { try { return JSON.parse(localStorage.getItem(KEPT)) || []; } catch { return []; } };

/** Every screen that could show it. what: how a request names it. script: whether there is a script to copy, for a Studio of its own. */
export function screensOf(here, machines, script = true) {
  const rows = [];
  if (here.screen) rows.push({ key: 'this', name: nameOf(here.machine), kind: kindOfMachine(here.machine), say: here.here ? 'This one' : 'Its own screen', awake: true, on: here.screen === 'prompter', mine: here.here });
  for (const d of here.joined || []) {
    if (d.studio || !d.awake && !d.you && Date.now() - d.seen > 24 * 3600e3) continue;
    const awake = d.awake || d.you, on = shows(d);
    rows.push({ key: `device ${d.ids[0]}`, ids: d.ids, name: d.name, kind: kindOf(d), awake, mine: d.you, on: d.on === 'prompter.prompter',
      say: d.you ? on : awake ? on === 'Awake' ? on : `Awake, ${on[0].toLowerCase()}${on.slice(1)}` : 'Asleep. Studio can’t wake it, so tap its screen' });
  }
  if (script) for (const m of machines) if (!m.own && !m.off && m.apps.some((a) => a.id === 'piprompter' && a.installed)) rows.push({ key: `machine ${m.id}`, machine: m.id, name: m.label, kind: kindOfMachine(m), awake: true, say: 'Its own Studio. It gets a copy, and is run from there' });
  return rows.sort((a, b) => b.awake - a.awake);
}

/** Asks, and answers with the rows that were ticked and those that weren't, or null. */
export function askWhere({ rows, title, theme, also = '' }) {
  return new Promise((done) => {
    const box = document.createElement('dialog'), before = last();
    const was = rows.filter((r) => r.awake && before.includes(r.key));
    const ticked = new Set((was.length ? was : rows.some((r) => r.on) ? rows.filter((r) => r.on) : rows.filter((r) => r.mine)).map((r) => r.key));
    box.className = 'where';
    box.dataset.ggTheme = theme;
    box.setAttribute('aria-labelledby', 'wheretitle');
    box.innerHTML = `<form method="dialog"><h2 id="wheretitle">Where should the script show?</h2>${title ? `<p class="m">${esc(title)}</p>` : ''}<div class="where-list">${rows.map((r) => `<label class="where-row${r.awake ? '' : ' off'}">${picture(r.kind, 2)}<span><b>${esc(r.name)}</b><span class="m">${esc(r.say)}</span></span><input type="checkbox" value="${esc(r.key)}"${ticked.has(r.key) && r.awake ? ' checked' : ''}${r.awake ? '' : ' disabled'}></label>`).join('')}</div>${also ? `<p class="m where-also">${esc(also)}</p>` : ''}<div class="opts"><button class="b" value="">Cancel</button><button class="b p" value="yes" id="whereyes">Show the script</button></div></form>`;
    const boxes = [...box.querySelectorAll('input')], yes = box.querySelector('#whereyes');
    const can = () => { yes.disabled = !boxes.some((x) => x.checked); };
    box.addEventListener('change', can);
    box.addEventListener('close', () => {
      const on = boxes.filter((x) => x.checked).map((x) => x.value);
      box.remove();
      if (box.returnValue !== 'yes' || !on.length) { done(null); return; }
      try { localStorage.setItem(KEPT, JSON.stringify(on)); } catch { /* it asks afresh the next time */ }
      done({ on: rows.filter((r) => on.includes(r.key)), off: rows.filter((r) => r.awake && r.on && !on.includes(r.key)) });
    });
    can();
    document.body.append(box);
    box.showModal();
    yes.focus();
  });
}

/** Has each of them show it, all at once, and answers with what went wrong, in words. script: { filename, source } */
export async function showOn({ on, off }, call, script) {
  const turn = (r, page) => call('/api/devices/show', { ids: r.ids || [], page });
  const wrong = await Promise.all([...on.filter((r) => !r.mine).map((r) => [r, r.machine ? call(`/api/machines/${encodeURIComponent(r.machine)}/script`, script) : turn(r, 'prompter')]), ...off.filter((r) => !r.mine).map((r) => [r, turn(r, 'home')])]
    .map(([, asked]) => asked.then(() => '', (e) => e.message)));
  return wrong.filter(Boolean);
}
