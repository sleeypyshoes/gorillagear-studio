// Devices coming in: what one sees before it is in, the card with Allow for those who are, and the devices themselves on Home.
import { icon, logo, px } from './art.js';
import { draw, esc } from './page.js';

/** Each kind of device: its picture, what it is called, and what it can be used for. */
export const KINDS = {
  phone: ['phone', 'Phone', 'Remote or prompter screen'],
  tablet: ['tablet', 'Tablet', 'Remote or prompter screen'],
  handheld: ['handheld', 'Steam Deck', 'Remote or prompter screen'],
  computer: ['laptop', 'Computer', 'Remote or prompter screen'],
  pi: ['box', 'Raspberry Pi', 'Runs Studio'],
};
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
export function hello(call, here) {
  if (said || here.here) return;
  said = true;
  const id = kept('deviceId', () => btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32)))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, ''));
  call('/api/hello', { id, name: ownName(), kind: thisDevice()[0] }).catch(() => {});
}

// ---- Before it is in

let asked = null; // { number, machine } while it waits
export function door({ el, call, refresh }, problem = '') {
  if (document.getElementById('signin') && !problem) return;
  const page = (inside) => draw(el, `<main class="main" id="signin" style="align-items:center;justify-content:center"><div class="panel door"><div class="brand">${logo}<span class="j">Studio</span></div>${inside}</div></main>`);
  const [kind] = thisDevice();
  if (asked) {
    page(`<h1 class="j">Waiting for a yes</h1><p>Press <b>Allow</b> on ${esc(asked.machine)}, or on a device that’s already in. It shows this number:</p><output class="door-number" aria-label="Number ${esc(asked.number)}">${esc(asked.number)}</output><button class="b" id="stopasking">Enter the PIN instead</button>`);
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
export const waitingOnes = (here, other) => [...(here?.asks || []).map((a) => ({ ...a, on: 'this' })), ...(other?.asks || []).map((a) => ({ ...a, on: 'other', where: other.machine?.name }))];
/** The card on every page while a device waits. */
export const lettingIn = (list) => list.map((a) => `<section class="panel asks" role="alert"><span class="asks-pic">${picture(a.kind, 3)}</span><div style="flex:1 1 260px;min-width:0"><h2 style="font-size:21px;overflow-wrap:anywhere">${esc(a.name)} asks to come in${a.where ? ` on ${esc(a.where)}` : ''}</h2><p class="m">Allow it only if it shows the number <b class="asks-number">${esc(a.number)}</b>. It then stays in.</p></div>${answers(a)}</section>`).join('');

const ago = (t) => { const m = Math.max(0, Math.round((Date.now() - t) / 60000)); return m < 75 ? 'Here lately' : m < 36 * 60 ? `Last here ${Math.round(m / 60)} hours ago` : `Last here ${Math.round(m / 1440)} days ago`; };
const tile = (kind, name, what, more = '') => `<li class="dev">${picture(kind, 3)}<div><b>${esc(name)}</b><span class="m">${what}</span>${more}</div></li>`;

/** What the phone app says of itself, if this is in it: it keeps a Studio of its own, and a list of those it was let in to. */
export const inApp = (nav = navigator) => { const m = /GorillaGearSwitch\/1(?: \(([^)]{1,20})\))?/.exec(nav.userAgent); return m && (m[1] || 'device'); };

/** On a phone, tablet or computer that only joins in: which Studio it is looking at, and the others it can go to. Each lets it in once. */
export function whichStudio(here, found) {
  const app = inApp();
  if (here.here || !found.length && !app) return '';
  const to = (href, drawn, name) => `<a class="b" href="${esc(href)}">${drawn}<span>${esc(name)}</span></a>`;
  return `<nav class="panel switch" aria-label="Which Studio"><span class="b p" aria-current="page">${picture(here.machine.kind)}<span>${esc(here.machine.name)}</span></span>${found.map((f) => to(`${f.address}/`, picture(f.kind), f.name)).join('')}${app ? to('gorillagear://here', picture(thisDevice()[0]), `This ${app}`) + to('gorillagear://studios', '', 'Other Studios') : ''}</nav>`;
}

/** The devices at the foot of Home: what runs Studio, and what joins in. */
export function devices(here, other, found) {
  const own = tile(here.machine.kind, here.machine.name, here.here ? 'Runs Studio. You’re on it' : 'Runs Studio');
  const linked = other?.machine ? tile(other.machine.kind, other.machine.name, 'Runs Studio. Connected') : '';
  const near = !here.linked && here.here ? found.filter((f) => !f.linked).map((f) => tile(f.kind, f.name, 'Found on your Wi-Fi', `<button class="b p" data-do="connectto" data-address="${esc(f.address)}" data-name="${esc(f.name)}">Connect</button>`)).join('') : '';
  const joined = (here.joined || []).filter((d) => !other?.machine || d.name !== other.machine.name).slice(0, 8);
  return `<section class="panel devs" aria-label="Your devices"><h2>Your devices</h2><ul>${own}${linked}${near}${joined.map((d) => tile(d.kind, d.name, `${(KINDS[d.kind] || KINDS.computer)[2]}. ${ago(d.seen)}`)).join('')}<li class="dev-add"><button class="b" data-do="adddevice">${icon.add}<span>Add a device</span></button></li></ul></section>`;
}
