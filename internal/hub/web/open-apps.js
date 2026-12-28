// The panel beside the latest shoot on Home: every machine that runs Studio, and what is quickest on the one that is picked. The parts of
// this machine are sections in the menu, and only there. Another's open from here, as their pages are on that machine.
import { icon, machine as drawing } from './art.js';
import { KINDS, isPhone, kindOfMachine, nameOf, picture, pictureOf } from './letin.js';
import { esc } from './page.js';

const button = (name, drawn, does, main = false) => `<button class="b${main ? ' p' : ''} go" ${does}>${drawn}<span>${name}</span></button>`;

/** What to call it in the middle of a line. */
export const theOne = (m) => m.label === m.name ? m.name : `the ${m.label}`;

export function machineTiles(machines, m, doing) {
  const n = machines.length, wide = n < 4 ? n : n === 4 ? 2 : 3;
  return `<div class="mach-pick" style="--wide:${wide}" role="group" aria-label="Machine">${machines.map((x) => `<button data-do="machine" data-to="${esc(x.id)}" aria-pressed="${x === m}">${drawing(KINDS[kindOfMachine(x)][0], x.off ? '' : doing(x))}<span>${esc(x.label)}</span><small${x.off ? ' class="off"' : ''}>${x.own ? 'This one' : !x.off ? 'On' : x.asleep ? isPhone(x) ? 'Not open' : 'Not answering' : 'Needs you'}</small></button>`).join('')}</div>`;
}

// Why nothing opens on it, and what to do about that.
function closed(m) {
  const the = theOne(m), again = `<button class="b p" data-do="connectto" data-address="${esc(m.address || '')}" data-name="${esc(m.label)}" data-kind="${kindOfMachine(m)}">Connect again</button>`;
  const off = m.beside ? `<button class="b q" data-do="takeoff" data-id="${esc(m.id)}" data-name="${esc(the)}">Take it off</button>` : '';
  const app = `Open the Studio app on it and choose <b>Run Studio on this ${m.kind === 'iphone' ? esc(m.label.replace(/ \d+$/, '')) : kindOfMachine(m)}</b>.`;
  const say = !m.asleep ? [`${the} wants something first`, esc(m.error)]
    : isPhone(m) ? [`Studio isn’t open on ${the}`, `${app} It comes back here by itself.`]
      : [`${the} isn’t answering`, 'It may be off, or on another network. It comes back here by itself.'];
  return `<div class="mach-off"><b>${esc(say[0][0].toUpperCase() + say[0].slice(1))}</b><p class="m">${say[1]}</p><div class="opts">${m.beside && !m.asleep && m.address ? again : ''}${!m.beside && !m.asleep ? '<button class="b" data-do="entry" data-to="devices">Open Settings</button>' : ''}${off}</div></div>`;
}

const near = (drawn, name, say, does = '') => `<div class="near">${drawn}<div><b>${esc(name)}</b><span class="m">${say}</span></div>${does}</div>`;

/** picked: the machine that is chosen. found: other Studios on the network. from: those that connected to this one from their own side. */
export function openApps({ machines, picked: m, doing, here, found, from }) {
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
  const others = found.slice(0, 2).map((f) => near(pictureOf(f, 3), nameOf(f), 'On your Wi-Fi', `<button class="b p" data-do="connectto" data-address="${esc(f.address)}" data-name="${esc(nameOf(f))}" data-kind="${kindOfMachine(f)}" aria-label="Connect ${esc(nameOf(f))}">Connect</button>`)).join('')
    + from.slice(0, 2).map((d) => near(picture(d.kind, 3), d.name, 'Runs Studio, and uses this one')).join('');
  return `<section class="panel quick" aria-label="Where Studio runs">
<h2 class="w">Where Studio runs</h2>${machines.length > 1 ? machineTiles(machines, m, doing) : `<div class="one">${drawing(KINDS[kindOfMachine(m)][0], doing(m))}<span>${esc(m.label)}</span></div>`}${others}
${m.off ? closed(m) : rows || '<p class="m">Nothing to open on this one yet.</p>'}
${m.own || m.off ? '' : `<p class="m mach-say">These run on ${esc(theOne(m))} and open here.${m.kind === 'iphone' ? ' Keep Studio open on it.' : ''}</p>`}
</section>`;
}
