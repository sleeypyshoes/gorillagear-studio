// The panel beside the latest shoot on Home: every machine that runs Studio, and what is quickest on the one that is picked. The parts of
// this machine are sections in the menu, and only there. Another's open from here, as their pages are on that machine.
import { icon, machine as drawing } from './art.js';
import { conditionLine, ranOut, wants } from './condition.js';
import { KINDS, isPhone, kindOfMachine, nameOf, picture, pictureOf } from './letin.js';
import { esc } from './page.js';

const button = (name, drawn, does, main = false) => `<button class="b${main ? ' p' : ''} go" ${does}>${drawn}<span>${name}</span></button>`;

/** What to call it in the middle of a line. */
export const theOne = (m) => m.called || (m.label === m.name ? m.name : `the ${m.label}`);

export function machineTiles(machines, m, doing) {
  const n = machines.length, wide = n < 4 ? n : n === 4 ? 2 : 3;
  return `<div class="mach-pick" style="--wide:${wide}" role="group" aria-label="Machine">${machines.map((x) => `<button data-do="machine" data-to="${esc(x.id)}" aria-pressed="${x === m}">${drawing(KINDS[kindOfMachine(x)][0], x.off ? '' : doing(x))}<span>${esc(x.label)}</span><small${x.off ? ' class="off"' : wants(x) ? ' class="off cd-warn"' : ''}>${!x.off && wants(x) ? wants(x) : x.own ? x.here ? 'This one' : 'On this page' : !x.off ? x.using?.length ? 'In use' : x.beside ? 'Its own Studio' : 'On' : !x.asleep ? 'Needs you' : x.asleep === 'busy' ? 'Busy' : isPhone(x) ? 'Not open' : x.asleep === 'closed' ? 'Studio closed' : 'Not answering'}</small></button>`).join('')}</div>`;
}

const clock = (t) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
/** Who does things on it now, or did when it was last heard. */
const usedBy = (m, now = true) => (m.using || []).map((u) => now ? `${u.name} has been using it since ${clock(u.since)}.` : `${u.name} was using it at ${clock(u.last)}.`).join(' ');

// Why nothing opens on it, and what to do about that.
function closed(m, here) {
  const the = theOne(m), again = `<button class="b p" data-do="connectto" data-address="${esc(m.address || '')}" data-name="${esc(m.label)}" data-kind="${kindOfMachine(m)}">Connect again</button>`;
  const off = m.beside || here.here ? `<button class="b q" data-do="takeoff" data-id="${esc(m.id)}" data-name="${esc(the)}">Take it off</button>` : '';
  const app = `Open the Studio app on it and choose <b>Run Studio on this ${m.kind === 'iphone' ? esc(m.label.replace(/ \d+$/, '')) : kindOfMachine(m)}</b>.`;
  const say = !m.asleep ? [`${the} wants something first`, esc(m.error)]
    : isPhone(m) ? [`Studio isn’t open on ${the}`, `${app} It comes back here by itself.`]
      : m.asleep === 'busy' ? [`${the} is busy`, `It’s on, but too busy to answer just now. ${esc(usedBy(m))}`]
        : m.asleep === 'closed' ? [`Studio isn’t open on ${the}`, `The machine is on. Studio may be updating or starting again there, and comes back here by itself. ${m.last ? '' : esc(usedBy(m, false))}`]
          : [`${the} isn’t answering`, `${ranOut(m) || 'It may be off, or on another network.'} It comes back here by itself. ${m.last ? '' : esc(usedBy(m, false))}`];
  return `<div class="mach-off"><b>${esc(say[0][0].toUpperCase() + say[0].slice(1))}</b><p class="m">${say[1]}</p><div class="opts">${m.beside && !m.asleep && m.address ? again : ''}${!m.beside && !m.asleep ? '<button class="b" data-do="entry" data-to="devices">Open Settings</button>' : ''}${off}</div></div>`;
}

const near = (drawn, name, say, does = '') => `<div class="near">${drawn}<div><b>${esc(name)}</b><span class="m">${say}</span></div>${does}</div>`;

// What the picked one is called, and another name for it. It is kept on that machine, so one that is off can't be given any.
const called = (m, naming) => naming ? `<form class="mach-name" data-ask="machname" data-id="${esc(m.id)}"><input class="field" id="machname" maxlength="40" aria-label="Name for ${esc(m.label)}" placeholder="${esc(m.name)}" value="${esc(nameOf(m))}" autocomplete="off"><button class="b p">Save</button></form>`
  : `<div class="mach-name"><b>${esc(nameOf(m))}</b>${m.off ? '' : `<button class="b" data-do="namemachine" aria-label="Rename ${esc(nameOf(m))}">Rename</button>`}</div>`;

/** picked: the machine that is chosen. found: other Studios on the network. from: those that connected to this one from their own side. */
export function openApps({ machines, picked: m, doing, here, found, from, opened, naming }) {
  const has = (id) => m.apps.find((a) => a.id === id && a.installed);
  const open = (a, view) => `data-do="open" data-app="${esc(a)}" data-mode="window" data-view="${view}"`;
  let rows;
  if (m.own) {
    rows = [has('piprompter') && (here.here ? button('Script full screen', icon.piprompter, 'data-do="script" data-screen="1"', true) : button('Use this as a prompter', icon.piprompter, open('piprompter', 'prompter'), true)),
      button('Record a part of a project', icon.projects, 'data-do="page" data-to="projects"')];
  } else {
    rows = m.apps.filter((a) => a.installed && a.has_page).flatMap((a) => (a.remote ? [button('Its prompter, from here', icon.piprompter, open(a.id, 'remote'), true), button('Its script, on this screen', icon.full, open(a.id, 'prompter'))]
      : a.id === 'multicam' ? [button('Its cameras', icon.multicam, open(a.id, ''))] : []));
  }
  rows = rows.filter(Boolean).join('');
  const others = found.slice(0, 2).map((f) => near(pictureOf(f, 3), nameOf(f), 'On your Wi-Fi', `<button class="b p" data-do="connectto" data-address="${esc(f.address)}" data-name="${esc(nameOf(f))}" data-kind="${kindOfMachine(f)}" aria-label="Connect ${esc(nameOf(f))}">Connect</button>`)).join('')
    + from.slice(0, 2).map((d) => near(picture(d.kind, 3), d.name, 'Runs Studio, and uses this one')).join('');
  return `<section class="panel quick" aria-label="Servers">
<h2 class="w">Servers</h2><p class="m quick-say">Studio and its apps run on these.</p>${machines.length > 1 ? machineTiles(machines, m, doing) : `<div class="one">${drawing(KINDS[kindOfMachine(m)][0], doing(m))}</div>`}${called(m, naming)}${others}
${m.off ? closed(m, here) + conditionLine(m, opened ?? true) : conditionLine(m, opened) + (rows || '<p class="m">Nothing to open on this one yet.</p>')}
${m.own || m.off ? '' : `<p class="m mach-say">These run on ${esc(theOne(m))} and open here.${m.kind === 'iphone' ? ' Keep Studio open on it.' : ''} ${m.status ? '' : esc(usedBy(m))}</p>${m.beside && here.here ? `<div class="opts"><button class="b q" data-do="takeoff" data-id="${esc(m.id)}" data-name="${esc(theOne(m))}">Take it off</button></div>` : ''}`}
</section>`;
}
