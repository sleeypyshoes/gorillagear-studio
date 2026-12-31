// Copy my setup (copysetup.go): one set-up on every device. It is part of connecting one. Here are the cards for that on both machines,
// and the page in Settings where somebody sees what is kept the same, stops it, or takes their accounts off.
import { nameOf, pictureOf } from './letin.js';
import { esc } from './page.js';

const TICK = '<svg class="okc" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>';
const PARTS = { cameras: 'Cameras and lights', after: 'After filming', accounts: 'Accounts and keys', plugins: 'Plug-ins', rooms: '3D rooms' };
const b = (does, words, look = 'b', more = '') => `<button class="${look}" data-do="${does}"${more}>${words}</button>`;
const number = (n) => `<output class="copy-num" aria-label="Number ${esc(n)}">${esc(n)}</output>`;
const card = (title, inside) => `<section class="panel copy-card"><h2>${title}</h2>${inside}</section>`;
const ticks = (list) => `<ul class="copy-list">${list.map((x) => `<li>${TICK}<span>${x}</span></li>`).join('')}</ul>`;
const listed = (names) => names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`;

/** On the machine that is asked: another one wants this set-up, or wants to set this one up. */
export const copyAsks = (here) => (here?.copies || []).map((a) => {
  const name = esc(a.name), keys = a.groups.includes('accounts') && (a.gives || a.accounts.length > 0);
  const title = a.gives ? `${a.joins ? `Let ${name} in, and set` : 'Set'} this device up the same way?` : a.joins ? `Let ${name} in, and give it your setup?` : `Give your setup to ${name}?`;
  const gets = a.groups.filter((g) => g !== 'accounts').map((g) => ({ cameras: 'cameras and lights', after: '“After filming” choices', plugins: 'plug-ins', rooms: '3D rooms' })[g]);
  const says = a.gives ? `What’s here stays, and ${name}’s cameras, choices and accounts are added. You can put it back afterwards.`
    : `It gets your ${listed(gets)}${keys ? `, and <b>${a.accounts.length === 1 ? 'your account' : `${a.accounts.length} accounts`} with ${a.accounts.length === 1 ? 'its key' : 'their keys'}</b>: ${esc(listed(a.accounts))}` : ''}.`;
  const d = ` data-id="${esc(a.id)}"`;
  return `<section class="panel asks" role="alert"><div style="flex:1 1 300px;min-width:0"><h2 style="font-size:21px;overflow-wrap:anywhere">${title}</h2><p>${says}${a.keep ? ' Both then stay the same.' : ''}</p>${number(a.number)}<p class="m">Allow it only if ${name} shows this number.</p></div><div class="opts">${b('copyallow', 'Allow', 'b p', `${d} data-yes="true" data-keys="true"`)}${keys && !a.gives ? b('copyallow', `${a.joins ? 'Connect' : 'Allow'} without my accounts`, 'b', `${d} data-yes="true"`) : ''}${b('copyallow', 'Not now', 'b', d)}</div></section>`;
}).join('');

/** On the machine that asked: how it is getting on. */
export function copyStep(copy) {
  const g = copy?.get;
  if (!g) return '';
  const name = esc(g.name);
  if (g.state === 'failed') return card('It wasn’t copied', `<p role="alert">${esc(g.error)}</p><div class="opts">${b('copystop', 'Close')}</div>`);
  if (g.state === 'done') {
    const got = g.got || { did: [], left: [] };
    const left = [...got.left.map((x) => esc(x)), ...(!g.gives && got.using ? [`${esc(got.using)} is still using the cameras, as one device controls them at a time. ${b('usehere', 'Use them here')}`] : [])];
    return card(g.gives ? `${name} is set up like this one` : 'This one is set up', `${got.did.length ? ticks(got.did.map(esc)) : '<p>There was nothing to copy yet.</p>'}${g.keep ? '<p class="m">Change something on either one and the other follows.</p>' : ''}${left.length ? `<h3>Left for you</h3><ul class="copy-left">${left.map((x) => `<li>${x}</li>`).join('')}</ul>` : ''}<div class="opts">${b('copystop', 'Finished', 'b p')}${g.gives || !copy.back ? '' : b('copyback', 'Put it back as it was', 'b q')}</div>`);
  }
  if (g.state === 'copying') return card(`Copying ${g.gives ? 'to' : 'from'} ${name}`, '<p class="m" role="status">This takes a minute at most. Leave both on.</p>');
  if (g.state === 'asking') return card(`Asking ${name}`, '<p class="m" role="status">One moment</p>');
  if (g.gives && !g.matched) return card(`Does ${name} show this number?`, `${number(g.number)}<p>Press Allow there too. Your accounts and keys only go once you’ve said here that the numbers match.</p><div class="opts">${b('copymatch', 'They match', 'b p', ' data-keys="true"')}${g.groups.includes('accounts') ? b('copymatch', 'They match, leave my accounts out') : ''}${b('copystop', 'Stop', 'b q')}</div>`);
  return card(`Press Allow on ${name}`, `${number(g.number)}<p>${g.gives ? 'It’s waiting for a yes there.' : 'On its screen, or on a device that’s already in there. Check that it shows this number.'}</p><div class="opts">${b('copystop', 'Stop', 'b q')}</div>`);
}

/** Both are set up already, so somebody has to say which one counts. */
export const copyWhich = (theirs, mine, does = 'copygo', more = '') => card('Which one should they both go by?', `<p>Cameras and lights from both are kept. For After filming and your accounts, the one you choose counts.</p><div class="opts">${b(does, esc(theirs), 'b p', more)}${b(does, `${esc(mine)}, this one`, 'b p', `${more} data-gives="true"`)}</div>`);

/** On Home, for two that were linked before Studio could do this. */
export const copyOffer = (copy) => !copy?.offer || copy.get ? '' : `<section class="panel asks"><div style="flex:1 1 300px;min-width:0"><h2 style="font-size:21px">Have the same setup on ${esc(copy.offer_called || copy.offer)} and here?</h2><p>Cameras, After filming, plug-ins and your accounts, on both. Cameras and lights from both are kept. Which one should the rest go by?</p></div><div class="opts">${b('copygo', esc(copy.offer_called || copy.offer), 'b p', ' data-machine="other"')}${b('copygo', 'This one', 'b p', ' data-machine="other" data-gives="true"')}${b('copynot', 'Not now', 'b q')}</div></section>`;

const row = (title, text, control = '') => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600">${title}</p>${text ? `<p class="m" style="font-size:14px">${text}</p>` : ''}</div>${control}</div>`;
const box = (title, rows) => (rows ? `<section class="panel card"><h2>${title}</h2>${rows}</section>` : '');

export function copyPage({ here, ui }) {
  const c = here.copy;
  if (!c) return '<p>This is set on the machine itself, or on a device that’s signed in.</p>';
  const kept = c.kept.map((k) => row(esc(k.name), k.error ? esc(k.error) : esc(k.groups.filter((g) => g !== 'cameras').map((g) => PARTS[g]).join(', ')), b('copyunsame', 'Stop', 'b q', ` data-id="${esc(k.id)}" data-name="${esc(k.name)}"`))).join('');
  const from = c.from.filter((m) => !c.kept.some((k) => k.name === m.name));
  const could = !c.here ? '' : from.map((m) => row(esc(nameOf(m)), 'Which one should they both go by?', `<div class="opts">${b('copygo', esc(nameOf(m)), 'b', ` data-machine="${esc(m.id)}"`)}${b('copygo', 'This one', 'b', ` data-machine="${esc(m.id)}" data-gives="true"`)}</div>`)).join('');
  const off = [{ id: 'this', name: `${nameOf(here.machine)}${c.here ? ', this one' : ''}` }, ...(c.here ? c.from.map((m) => ({ id: m.id, name: nameOf(m) })) : [])];
  return `<div class="copy-page">${copyStep(c)}${box('Kept the same', kept || row('Nothing yet', c.from.length ? 'Choose a device below.' : 'Connect a device, and it’s set up like this one.', c.from.length || !c.here ? '' : b('adddevice', 'Add a device', 'b p')))}${box('Not kept the same', could)}
${c.back && !c.get ? box('The last copy', row(`From ${esc(c.back)}`, 'Puts back what was here before, and stops keeping the two the same.', b('copyback', 'Put it back'))) : ''}
${box('Hiring a device out, or giving it away?', `<p class="copy-say">Take your accounts off it first. Google Drive and the others are signed out there and their keys deleted. Cameras, looks, projects and recordings stay on it.</p>${off.map((m) => row(esc(m.name), '', b('copyoff', 'Take my accounts off', 'b', ` data-machine="${esc(m.id)}" data-name="${esc(m.name)}"`))).join('')}`)}
<details class="panel copy-more"${ui.copyMore ? ' open' : ''}><summary>What stays on each device</summary><p>Text size, margins and mirroring. Microphone and speakers. Folders and drives. The PIN, and who may use it. An AI that runs on that device. Deleting something: it’s never deleted on the others.</p><p class="m">Cameras and lights go along when you press Use them here, in Cameras and lights, as one device controls them at a time.</p></details>
<details class="panel copy-more"><summary>How your keys are kept safe</summary>${ticks(['<b>Only on your own network.</b> Never through us or the cloud.', '<b>Locked on the way.</b> Somebody else on the Wi-Fi can’t read them.', '<b>A yes for each new device,</b> with the same number on both screens, so you know it’s the right one.', '<b>Never shown.</b> Not on a page, and not to Claude or another AI.'])}<p>A device with your keys can use your accounts. If one is lost, change those keys and passwords at Google and the others, as Studio can’t reach a device that’s gone.</p></details></div>`;
}

export function copyActions({ call, say, refresh }) {
  const send = async (path, what, done) => { try { await call(`/api/copy/${path}`, what); if (done) say(done); } catch (e) { say(e.message); } await refresh(); };
  return {
    copyallow: (d) => send('allow', { id: d.id, yes: d.yes === 'true', keys: d.keys === 'true' }),
    copymatch: (d) => send('match', { keys: d.keys === 'true' }),
    copystop: () => send('stop', {}),
    copygo: (d) => send('start', { machine: d.machine, gives: d.gives === 'true', keep: true }),
    copynot: () => send('notnow', {}, 'It’s in Settings, Copy my setup, if you want it later'),
    copyback: () => { if (confirm('Put back what was here before the copy? Changes made since then to those settings are lost.')) return send('back', {}, 'It’s back as it was'); },
    copyunsame: (d) => { if (confirm(`Stop keeping this the same as ${d.name}? What was copied stays on both.`)) return send('unsame', { id: d.id }); },
    copyoff: (d) => { if (confirm(`Take your accounts off ${d.name}? Their keys are deleted there, and it stops following your other devices.`)) return send('off', { machine: d.machine }, `Your accounts are off ${d.name}`); },
  };
}
