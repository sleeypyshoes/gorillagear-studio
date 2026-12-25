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
${someMissing ? '<button class="b q w" data-do="page" data-to="apps">See all the apps</button>' : ''}
${m.here ? '' : '<p class="m w" style="margin-top:auto;font-size:14px">These open here in your browser.</p>'}
</section>`;
}

function pill(a, m) {
  const full = a.fullscreen && m.canFull
    ? `<button class="full" data-do="open" data-app="${esc(a.id)}" data-mode="fullscreen" aria-label="Open ${esc(a.name)} full screen" title="Open full screen">${icon.full}</button>` : '';
  return `<div class="qrow"><button class="n" data-do="open" data-app="${esc(a.id)}" data-mode="window"><span class="ai">${Object.hasOwn(icon, a.id) ? icon[a.id] : icon.other}</span><span class="j" style="font-size:20px">${esc(a.name)}</span></button>${full}</div>`;
}
