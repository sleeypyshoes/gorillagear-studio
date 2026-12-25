// How an app is opened from Home: pick the machine, then press the app's pill.
import { icon, machine as drawing } from './art.js';
import { esc } from './page.js';

export function openApps({ machines, picked, doing, someMissing }) {
  const m = machines[picked];
  const switcher = machines.length > 1
    ? `<div class="seg two-up big" role="group" aria-label="Machine"><span class="thumb" style="transform:translateX(${picked * 100}%)" aria-hidden="true"></span>${machines.map((x, i) => `<button data-do="machine" data-to="${i}" aria-pressed="${i === picked}">${drawing(x.kind, doing(x))}<span>${esc(x.label)}</span></button>`).join('')}</div>`
    : `<div class="one">${drawing(m.kind, doing(m))}<span>${esc(m.label)}</span></div>`;
  const pills = m.apps.filter((a) => a.installed && (m.here || a.has_page)).map((a) => pill(a, m)).join('');
  const none = m.error || (pills ? '' : `No apps on this one yet.`);
  return `<section class="panel quick" aria-label="Open an app">
<div class="w" style="display:flex;flex-direction:column;gap:14px;padding-bottom:8px"><h2 style="font-size:17px">Open an app</h2>${switcher}</div>
${pills}${none ? `<p class="m">${esc(none)}</p>` : ''}
${someMissing ? '<button class="b q w" data-do="toapps">See all the apps</button>' : ''}
${m.here ? '' : '<p class="m w" style="margin-top:auto;font-size:14px">These open here in your browser.</p>'}
</section>`;
}

// The two ways into PiPrompter. Its own screen comes first on the machine it is on, and the remote from anywhere else.
function views(a, m, full) {
  const view = (id, name) => `<button data-do="open" data-app="${esc(a.id)}" data-mode="window" data-view="${id}" aria-label="Open the ${name.toLowerCase()}">${name}</button>`;
  const prompter = view('prompter', 'Prompter') + full, remote = view('remote', 'Remote');
  return `<div class="qrow views" role="group" aria-label="${esc(a.name)}"><span class="n"><span class="ai">${icon[a.id] || icon.other}</span><span class="j" style="font-size:20px">${esc(a.name)}</span></span><div class="ways">${m.here ? prompter + remote : remote + prompter}</div></div>`;
}

function pill(a, m) {
  const full = a.fullscreen && m.canFull
    ? `<button class="full" data-do="open" data-app="${esc(a.id)}" data-mode="fullscreen" aria-label="Open ${esc(a.name)} full screen" title="Open full screen">${icon.full}</button>` : '';
  if (a.remote) return views(a, m, full);
  return `<div class="qrow"><button class="n" data-do="open" data-app="${esc(a.id)}" data-mode="window"><span class="ai">${Object.hasOwn(icon, a.id) ? icon[a.id] : icon.other}</span><span class="j" style="font-size:20px">${esc(a.name)}</span></button>${full}</div>`;
}
