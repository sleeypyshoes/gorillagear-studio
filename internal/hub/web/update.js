// Updating Studio: every part in one go, by one button, and never while one of them is in the middle of something.
import { px } from './art.js';
import { esc } from './page.js';

const button = (to, text, look = '') => `<button class="b${look}" data-do="update" data-to="${esc(to)}">${text}</button>`;
const news = (u) => `<a class="b q" href="${esc(u.notes)}" target="_blank" rel="noopener">What’s new</a>`;

/** The line in Settings. */
export function updateRow(here, row) {
  const u = here.update;
  if (!u) return '';
  const name = `GORILLAGEAR Studio ${esc(here.version)}`;
  if (u.doing) return row(name, 'Getting the update. You can carry on until it’s here.', `<span role="status">${u.percent || 0}%</span>`);
  const said = u.problem ? `<span role="alert" style="color:var(--error-text)">${esc(u.problem)}</span>` : u.version ? `${esc(u.version)} is ready. It updates the Prompter, Cameras, Lights and Sync too, and keeps your settings.` : 'You have the newest version. It updates every part together.';
  return row(name, said, `<div class="opts">${u.version ? `${news(u)}${button(u.version, `Update to ${esc(u.version)}`, ' p')}` : ''}${u.back ? `<button class="b q" data-do="goback" data-to="${esc(u.back)}">Go back to ${esc(u.back)}</button>` : ''}</div>`);
}

/** The line on Home, until it is done or put off. */
export function updateTile(here, ui) {
  const u = here.update;
  if (u?.done && ui.updateSeen !== u.done) return `<section class="panel update" role="status"><p><strong>Studio is now ${esc(u.done)}.</strong> Every part of it is up to date.</p><div class="opts"><button class="b" data-do="updateseen" data-to="${esc(u.done)}">OK</button></div></section>`;
  if (!u?.version || u.doing || localStorage.getItem('later') === u.version) return '';
  return `<section class="panel update"><p>${u.problem ? `<span role="alert">${esc(u.problem)}</span>` : `<strong>Studio ${esc(u.version)} is ready.</strong> It takes a few minutes, and keeps your settings.`}</p><div class="opts"><button class="b q" data-do="updatelater" data-to="${esc(u.version)}">Later</button>${news(u)}${button(u.version, 'Update', ' p')}</div></section>`;
}

/** What the page shows while the update goes in, when nothing else works. The hub ends partway, and another takes its place. */
export function updatingPage(here, lost) {
  if (here.update?.doing !== 'installing' && !(here.update?.doing && lost)) return null;
  return `<section class="sec-say" role="status">${px('parcel', 6)}<h1 class="j">Updating Studio.</h1><p class="m">This takes a few minutes. Studio comes back here by itself. If your computer asks for your password, that’s the update.</p></section>`;
}

export const updateActions = ({ ui, call, refresh, say, show }) => {
  const put = async (version) => {
    try { await call('/api/update', { version }); } catch (e) { say(e.message); }
    await refresh();
  };
  return {
    update: async (d) => { await put(d.to); if (ui.page === 'home') { ui.page = 'settings'; ui.set = 'machine'; ui.setOpen = true; show(); } },
    goback: (d) => { if (confirm(`Go back to Studio ${d.to}? Every part goes back with it. Your scripts, recordings and settings stay.`)) return put(d.to); },
    updatelater: (d) => { localStorage.setItem('later', d.to); show(); },
    updateseen: (d) => { ui.updateSeen = d.to; show(); },
  };
};
