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
  const check = `<button class="b" data-do="updatelook">Check now</button>`;
  const said = u.problem ? `<span role="alert" style="color:var(--error-text)">${esc(u.problem)}</span>` : u.version ? `${esc(u.version)} is ready. It updates the Prompter, Cameras, Lights and Sync too, and keeps your settings.` : u.unsure ? 'Studio couldn’t check for a new version. Is this machine on the internet?' : u.looked ? 'You have the newest version. It updates every part together.' : 'Looking for a new version.';
  return row(name, said, `<div class="opts">${u.version ? `${news(u)}${button(u.version, `Update to ${esc(u.version)}`, ' p')}` : check}${u.back ? `<button class="b q" data-do="goback" data-to="${esc(u.back)}">Go back to ${esc(u.back)}</button>` : ''}</div>`);
}

// Later is a day later. The dot in the menu stays.
const DAY = 24 * 3600e3;
const putOff = (version) => { const [v, at] = (localStorage.getItem('later') || '').split(' '); return v === version && Date.now() - Number(at || 0) < DAY; };

/** What the dot by Settings says, on every page. */
export const updateReady = (here) => here.update?.version && !here.update.doing ? `Studio ${here.update.version} is ready` : '';

// Studio looks now and then by itself. It also does when somebody comes back to it, as it may have been running all along.
let seen = 0;
export function opened(here, call) {
  const back = Date.now() - seen > 60e3;
  seen = Date.now();
  if (back && here.update) call('/api/update/look', { opened: true }).catch(() => { /* Settings says so */ });
}

/** The line on Home, until it is done or put off. */
export function updateTile(here, ui) {
  const u = here.update;
  if (u?.done && ui.updateSeen !== u.done) return `<section class="panel update" role="status"><p><strong>Studio is now ${esc(u.done)}.</strong> Every part of it is up to date.</p><div class="opts"><button class="b" data-do="updateseen" data-to="${esc(u.done)}">OK</button></div></section>`;
  if (!u?.version || u.doing || putOff(u.version)) return '';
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
    updatelook: async () => {
      say('Checking for a new version');
      try {
        const u = await call('/api/update/look', {});
        say(u.unsure ? 'Studio couldn’t check. Is this machine on the internet?' : u.version ? `Studio ${u.version} is ready` : 'You have the newest version');
      } catch (e) { say(e.message); }
      await refresh();
    },
    update: async (d) => { await put(d.to); if (ui.page === 'home') { ui.page = 'settings'; ui.set = 'machine'; ui.setOpen = true; show(); } },
    goback: (d) => { if (confirm(`Go back to Studio ${d.to}? Every part goes back with it. Your scripts, recordings and settings stay.`)) return put(d.to); },
    updatelater: (d) => { localStorage.setItem('later', `${d.to} ${Date.now()}`); show(); },
    updateseen: (d) => { ui.updateSeen = d.to; show(); },
  };
};
