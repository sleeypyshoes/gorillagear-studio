// Devices coming in: what one sees before it is in, the card with Allow for those who are, and the devices themselves on Home.
import { icon, logo, px } from './art.js';
import { ofDevice, tell } from './condition.js';
import { draw, esc } from './page.js';

/** Each kind of device: its picture, what it is called, and what it can be used for. */
export const KINDS = {
  phone: ['phone', 'Phone', 'Remote or prompter screen'],
  tablet: ['tablet', 'Tablet', 'Remote or prompter screen'],
  handheld: ['handheld', 'Steam Deck', 'Remote or prompter screen'],
  computer: ['laptop', 'Computer', 'Remote or prompter screen'],
  pi: ['box', 'Raspberry Pi', 'Runs Studio'],
};
const PHONES = ['iphone', 'android'];
/** Whether a machine with Studio on it is a phone or tablet, with the Studio app. */
export const isPhone = (m) => PHONES.includes(m?.kind);
/** Which of KINDS a machine with Studio on it is. An iPad with an older app says so only by its name. */
export const kindOfMachine = (m) => m.kind === 'pi' ? 'pi' : !isPhone(m) ? 'computer' : m.form || (/ipad/i.test(m.name) ? 'tablet' : 'phone');
/** What to call one of its kind. */
export const typeOf = (m) => ({ pi: 'Raspberry Pi', computer: 'Computer', tablet: m.kind === 'iphone' ? 'iPad' : 'Android tablet', phone: m.kind === 'iphone' ? 'iPhone' : m.form ? 'Android phone' : 'Android' })[kindOfMachine(m)];
/** The name a person gave it, else its own. A phone's own name is only its model. */
export const nameOf = (m) => m.called || (isPhone(m) ? typeOf(m) : m.name);
export const pictureOf = (m, size) => picture(kindOfMachine(m), size);
// One from before devices said what they are has only its name to go by.
export const kindOf = (d) => d.kind || (/iphone|android/i.test(d.name) ? 'phone' : /ipad/i.test(d.name) ? 'tablet' : 'computer');
export const picture = (kind, size = 2) => px((KINDS[kind] || KINDS.computer)[0], size);

/** What this device is, as far as a browser lets on. An iPad says it is a Mac, but a Mac has no touch screen. */
export function thisDevice(nav = navigator, view = screen) {
  const ua = nav.userAgent, touch = nav.maxTouchPoints > 1;
  if (/iPhone|iPod/.test(ua)) return ['phone', 'iPhone'];
  if (/iPad/.test(ua) || /Macintosh/.test(ua) && touch) return ['tablet', 'iPad'];
  if (/Android/.test(ua)) return /Mobile/.test(ua) ? ['phone', 'Android phone'] : ['tablet', 'Android tablet'];
  if (/Windows/.test(ua)) return ['computer', 'Windows computer'];
  if (/Macintosh/.test(ua)) return ['computer', 'Mac'];
  if (/Linux/.test(ua) && touch && [view.width, view.height].sort((a, b) => a - b).join() === '800,1280') return ['handheld', 'Steam Deck'];
  return ['computer', 'Computer'];
}

const kept = (key, make) => { let v = ''; try { v = localStorage.getItem(key) || ''; if (!v && make) localStorage.setItem(key, v = make()); } catch { v ||= make?.() || ''; } return v; };
const ownName = () => kept('deviceName') || thisDevice()[1];

/** Says what this device is, once each time its page opens, so that Home can show it by name. */
let said = false;
export const ownId = () => kept('deviceId', () => btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32)))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, ''));
export function hello(call, here) {
  tell(call, here, ownId());
  if (said || here.here) return;
  said = true;
  call('/api/hello', { id: ownId(), name: ownName(), kind: thisDevice()[0] }).catch(() => {});
}

// ---- Before it is in

let asked = null; // { number, machine } while it waits
export function door({ el, call, refresh }, problem = '') {
  if (document.getElementById('signin') && !problem) return;
  const page = (inside) => draw(el, `<main class="main" id="signin" style="align-items:center;justify-content:center"><div class="panel door"><div class="brand">${logo}<span class="j">Studio</span></div>${inside}</div></main>`);
  const [kind] = thisDevice();
  if (asked) {
    page(`<h1 class="j">Waiting for a yes</h1><p>Press <b>Allow</b> on ${esc(asked.called || asked.machine)}, or on a device that’s already in. It shows this number:</p><output class="door-number" aria-label="Number ${esc(asked.number)}">${esc(asked.number)}</output><button class="b" id="stopasking">Enter the PIN instead</button>`);
    document.getElementById('stopasking').onclick = () => { asked = null; el.replaceChildren(); door({ el, call, refresh }); };
    return;
  }
  page(`<h1 class="j">Let this device in</h1>${problem ? `<p role="alert">${esc(problem)}</p>` : ''}
<form id="askform"><label for="myname"><span class="m">What to call it</span></label><div class="door-name">${picture(kind)}<input class="field" id="myname" maxlength="40" value="${esc(ownName())}" autocomplete="off"></div><button class="b p">Ask to come in</button></form>
<p class="m">Someone then presses Allow. It’s only needed once.</p>
<form data-ask="pin" id="pinform"><label for="pin"><b>Or enter the PIN.</b> <span class="m">To see it, press <b>Add a device</b> on the machine itself, or on a device that’s already in.</span></label><div class="door-name"><input class="field" id="pin" type="password" inputmode="numeric" pattern="[0-9]*" autocomplete="current-password"><button class="b">Go in</button></div></form>`);
  document.getElementById('askform').onsubmit = async (e) => {
    e.preventDefault(); e.stopPropagation();
    const name = document.getElementById('myname').value.trim();
    try { localStorage.setItem('deviceName', name); } catch { /* it asks for a name again another time */ }
    try {
      const got = await call('/api/ask', { name, kind });
      if (got.state === 'in') { refresh(); return; }
      asked = got;
      el.replaceChildren();
      door({ el, call, refresh });
      wait();
    } catch (err) { door({ el, call, refresh }, err.message); }
  };
  async function wait() {
    if (!asked) return;
    const mine = asked;
    let got;
    try { got = await call('/api/ask'); } catch { /* it asks again */ }
    if (asked !== mine) return;
    if (got?.state === 'in') { asked = null; el.replaceChildren(); refresh(); return; }
    if (got && got.state !== 'waiting') { asked = null; el.replaceChildren(); door({ el, call, refresh }, got.state === 'no' ? 'Someone pressed Not now.' : 'Nobody answered in time. Ask again, or enter the PIN.'); return; }
    if (got && got.number !== asked.number) { asked.number = got.number; el.replaceChildren(); door({ el, call, refresh }); }
    setTimeout(wait, 1500);
  }
}
export const sent = () => ({ name: ownName(), kind: thisDevice()[0] }); // along with a PIN

// ---- For those who are in

const answers = (a) => `<div class="opts"><button class="b p" data-do="letin" data-id="${esc(a.id)}" data-on="${a.on}" data-yes="true">Allow</button><button class="b" data-do="letin" data-id="${esc(a.id)}" data-on="${a.on}" data-yes="false">Not now</button></div>`;
export const waitingOnes = (here, others) => [...(here?.asks || []).map((a) => ({ ...a, on: 'this' })), ...others.flatMap((m) => (m.asks || []).map((a) => ({ ...a, on: m.id, where: m.called || (isPhone(m) ? `the ${m.label}` : m.name) })))];
/** The card on every page while a device waits. */
export const lettingIn = (list) => list.map((a) => `<section class="panel asks" role="alert"><span class="asks-pic">${picture(a.kind, 3)}</span><div style="flex:1 1 260px;min-width:0"><h2 style="font-size:21px;overflow-wrap:anywhere">${esc(a.name)} asks to come in${a.where ? ` on ${esc(a.where)}` : ''}</h2><p class="m">Allow it only if it shows the number <b class="asks-number">${esc(a.number)}</b>. It then stays in.</p></div>${answers(a)}</section>`).join('');

const ago = (t) => { const m = Math.max(0, Math.round((Date.now() - t) / 60000)); return m < 75 ? 'Here lately' : m < 36 * 60 ? `Last here ${Math.round(m / 60)} hours ago` : `Last here ${Math.round(m / 1440)} days ago`; };

/** What the phone app says of itself, if this is in it: it keeps a Studio of its own, and a list of those it was let in to. */
export const inApp = (nav = navigator) => { const m = /GorillaGearSwitch\/1(?: \(([^)]{1,20})\))?/.exec(nav.userAgent); return m && (m[1] || 'device'); };

/** Which Studio this device is looking at, and the others it can go to: on one that only joins in, and in the phone app, whose own
 *  Studio has no other way over to the Pi. Each lets it in once. */
export function whichStudio(here, found) {
  const app = inApp();
  if (!app && (here.here || !found.length)) return '';
  const own = here.here; // the app looks at this device's own Studio
  const to = (href, drawn, name) => `<a class="b" href="${esc(href)}">${drawn}<span>${esc(name)}</span></a>`;
  return `<nav class="panel switch" aria-label="Which Studio"><span class="b p" aria-current="page">${pictureOf(here.machine)}<span>${own ? `This ${esc(app)}` : esc(nameOf(here.machine))}</span></span>${found.map((f) => to(`${f.address}/`, pictureOf(f), nameOf(f))).join('')}${app && !own ? to('gorillagear://here', picture(thisDevice()[0]), `This ${app}`) : ''}${app ? to('gorillagear://studios', '', 'Other Studios') : ''}</nav>`;
}

const lately = (d) => d.you || Date.now() - d.seen < 24 * 3600e3;

/** The devices that join in, with a machine that has a place of its own on the page left out. */
const joinedTo = (here, other) => (here.joined || []).filter((d) => !other?.machine || d.name !== other.machine.name);
/** Those that only join in and say how they are, but not the ones that are machines here already, nor this very one. */
export const joinedNow = (here, list) => (here.joined || []).filter((d) => (d.power || d.heat) && !d.you && !d.studio && !list.some((m) => m.at && m.at === d.address));
/** Those that haven't been here for a day. Another Studio isn't one of them: signing it out would undo the link. */
export const oldOnes = (here, other) => joinedTo(here, other).filter((d) => !lately(d) && !d.studio);

const nameForm = (d) => `<form class="dev-name" data-ask="devname" data-ids="${esc(d.ids.join(' '))}"><input class="field" id="devname" maxlength="40" aria-label="Name for ${esc(d.name)}" value="${esc(d.name)}" autocomplete="off"><button class="b p">Save</button></form>`;

/** Every device that joins in, each with a name of the person's own choosing, and a way out. */
export function allDevices(here, other, ui) {
  const list = joinedTo(here, other), old = oldOnes(here, other), out = here.signed_in ? 'Sign out' : 'Take off the list';
  if (!list.length) return '<p class="m">No device has joined in yet.</p>';
  const one = (d) => {
    const id = d.ids[0], ids = esc(d.ids.join(' '));
    const more = [shows(d), d.address].filter(Boolean).join(' · ');
    const does = ui.naming === id
      ? nameForm(d)
      : `<span class="dev-does"><button class="b q" data-do="namedevice" data-id="${esc(id)}" aria-label="Rename ${esc(d.name)}">Rename</button><button class="b q" data-do="signout" data-ids="${ids}" data-name="${esc(d.name)}" aria-label="${out}: ${esc(d.name)}">${out}</button></span>`;
    return `<li class="dev">${picture(kindOf(d), 2)}<div><b>${esc(d.name)}</b><span class="m">${d.studio ? 'Runs Studio · ' : ''}${esc(more)}</span></div>${does}</li>`;
  };
  return `<div class="dev-all">${old.length > 1 ? `<div class="dev-old"><p class="m">${old.length} haven’t been here for a day or more.</p><button class="b" data-do="signoutold">${here.signed_in ? `Sign out all ${old.length}` : `Take all ${old.length} off the list`}</button></div>` : ''}<ul>${list.map(one).join('')}</ul></div>`;
}

/** A Studio that connected to this one from its own side. It is a machine, not a remote. */
export const studiosIn = (here, list) => (here.joined || []).filter((d) => d.studio && !list.some((m) => m.name === d.name));

const PAGES = { home: 'Home', projects: 'Projects', scripts: 'Scripts', cameras: 'Cameras', lights: 'Room', looks: 'Looks', podcast: 'Podcast', sync: 'Sync', editor: 'Editor', clips: 'Clips', rescue: 'Rescue', settings: 'Settings' };
const time = (t) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
/** What a device has on its screen, in a few words. */
export function shows(d) {
  if (!d.awake && !d.you) return d.slept ? `Asleep since ${time(d.slept)}` : ago(d.seen);
  const [page, way] = (d.on || '').split('.');
  const what = page === 'prompter' ? way === 'remote' ? 'Using the remote' : 'Showing the prompter' : PAGES[page] ? `On ${PAGES[page]}` : d.you ? '' : 'Awake';
  return d.you ? ['This one', what && what[0].toLowerCase() + what.slice(1)].filter(Boolean).join(', ') : what;
}

/** On a device that only looks in: which one it is, and which Studio does the work. */
export function lookingAt(here) {
  if (here.here) return '';
  const you = (here.joined || []).find((d) => d.you), at = esc(nameOf(here.machine));
  return `<section class="panel looking">${picture(you ? kindOf(you) : thisDevice()[0], 3)}<div><b>You’re on ${esc(you?.name || ownName())}, looking at ${at}</b><span class="m">The apps run on ${at}. This is only a window onto it.</span></div></section>`;
}

/** The menu of one device: what to show on it, its name, and the way out. */
export function deviceMenu(here, ui) {
  const m = ui.devMenu, d = m && (here.joined || []).find((x) => x.ids.includes(m.id));
  if (!d) return '';
  const item = (does, name, more = '') => `<button role="menuitem" data-do="${does}" data-id="${esc(d.ids[0])}" ${more}><span>${name}</span></button>`;
  const to = (page, name) => item('showon', name, `data-page="${page}"`);
  const say = d.awake ? `<p>Show on ${esc(d.name)}</p>${to('prompter', 'The prompter')}${to('remote', 'The remote')}${to('cameras', 'Cameras')}${to('home', 'Home')}` : `<p class="wake">Asleep, so nothing can be shown on it. Studio can’t wake it: tap its screen.</p>`;
  return `<button class="veil menuv" data-do="devshut" aria-label="Shut the menu" tabindex="-1"></button><div class="menu" id="devmenu" role="menu" aria-label="${esc(d.name)}" style="right:${m.right}px;bottom:${m.bottom}px">${say}<hr>${item('namedevice', 'Rename')}${item('signout', here.signed_in ? 'Sign out' : 'Take off the list', `data-ids="${esc(d.ids.join(' '))}" data-name="${esc(d.name)}"`)}</div>`;
}

/** The devices at the foot of Home that join in. Those not here today are counted, not shown. What runs Studio is beside the shoot. */
export function devices(here, other, list, ui) {
  const all = joinedTo(here, other), joined = all.filter((d) => lately(d) && !d.studio).slice(0, 8), rest = all.filter((d) => !d.studio).length - joined.length;
  const more = rest || ui.devices ? `<button class="b q" data-do="alldevices" aria-expanded="${!!ui.devices}">${ui.devices ? 'Done' : `See ${rest} more`}</button>` : '';
  const runsToo = (d) => list.some((m) => m.at && m.at === d.address);
  const one = (d) => `<li class="dev">${picture(kindOf(d), 3)}<div>${ui.naming === d.ids[0] ? nameForm(d) : `<b>${esc(d.name)}</b><span class="m">${shows(d)}${runsToo(d) ? '. Also runs Studio' : ''}</span>${ofDevice(d)}`}</div>${ui.naming === d.ids[0] ? '' : `<button class="dev-dots" data-do="devmenu" data-id="${esc(d.ids[0])}" aria-haspopup="menu" aria-expanded="${ui.devMenu?.id === d.ids[0]}" aria-label="More for ${esc(d.name)}">${icon.more}</button>`}</li>`;
  const at = `Looking at ${nameOf(here.machine)}`;
  return `<section class="panel devs" aria-label="${esc(at)}"><div class="devs-top"><div><h2>${esc(at)}</h2><p class="m">Screens and remotes. Nothing runs on them.</p></div>${more}</div>${ui.devices ? allDevices(here, other, ui) : `<ul>${joined.map(one).join('')}<li class="dev-add"><button class="b" data-do="adddevice">${icon.add}<span>Add a device</span></button></li></ul>`}</section>`;
}
