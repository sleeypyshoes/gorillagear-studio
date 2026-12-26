// The panel beside the latest shoot on Home: the machine, and what is quickest from here. The parts of this machine are sections in the
// menu, and only there. A linked machine's open from here, as their pages are on that machine.
import { icon, machine as drawing } from './art.js';
import { esc } from './page.js';

const button = (name, drawn, does, main = false) => `<button class="b${main ? ' p' : ''} go" ${does}>${drawn}<span>${name}</span></button>`;

export function openApps({ machines, picked, doing, here }) {
  const m = machines[picked];
  const switcher = machines.length > 1
    ? `<div class="seg two-up big" role="group" aria-label="Machine"><span class="thumb" style="transform:translateX(${picked * 100}%)" aria-hidden="true"></span>${machines.map((x, i) => `<button data-do="machine" data-to="${i}" aria-pressed="${i === picked}">${drawing(x.kind, doing(x))}<span>${esc(x.label)}</span></button>`).join('')}</div>`
    : `<div class="one">${drawing(m.kind, doing(m))}<span>${esc(m.label)}</span></div>`;
  const has = (id) => m.apps.find((a) => a.id === id && a.installed);
  const open = (a, view) => `data-do="open" data-app="${esc(a)}" data-mode="window" data-view="${view}"`;
  let rows;
  if (m.own) {
    rows = [has('piprompter') && (here.here ? button('Script full screen', icon.piprompter, 'data-do="script" data-screen="1"', true) : button('Use this as a prompter', icon.piprompter, open('piprompter', 'prompter'), true)),
      button('Film a part of a project', icon.projects, 'data-do="page" data-to="projects"')];
  } else {
    rows = m.apps.filter((a) => a.installed && a.has_page).flatMap((a) => (a.remote ? [button('Its prompter, from here', icon.piprompter, open(a.id, 'remote'), true), button('Its script, on this screen', icon.full, open(a.id, 'prompter'))]
      : a.id === 'multicam' ? [button('Its cameras', icon.multicam, open(a.id, ''))] : []));
  }
  rows = rows.filter(Boolean).join('');
  return `<section class="panel quick" aria-label="Get going">
<div class="w" style="display:flex;flex-direction:column;gap:14px;padding-bottom:8px"><h2 style="font-size:17px">Get going</h2>${switcher}</div>
${rows}${m.error || !rows ? `<p class="m">${esc(m.error || 'Nothing to open on this one yet.')}</p>` : ''}
${m.own ? '' : '<p class="m w" style="margin-top:auto;font-size:14px">These run on the other machine and open here.</p>'}
</section>`;
}
