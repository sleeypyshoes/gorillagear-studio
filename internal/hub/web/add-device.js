// "Add a device": bringing in another phone, tablet or computer, large enough to read across a room. It lies over the whole page, only
// ever after a press, and the PIN goes again by itself. Another Studio on the same network is found, and needs neither PIN nor address.
import { icon, px } from './art.js';
import { copyStep, copyWhich } from './copy-setup.js';
import { KINDS, isPhone, kindOfMachine, lettingIn, nameOf, picture, pictureOf } from './letin.js';
import { esc } from './page.js';

const SHOWN = 60; // seconds
const LOOK = 10; // seconds between two looks round the network

export const addButton = (look = 'b') => `<button class="${look}" data-do="adddevice">${icon.add}<span>Add a device</span></button>`;

/** here: this machine's state. linked: the names of both machines, once there are two. waiting(): the devices that ask to come in.
 *  answer(button): Allow or Not now. connect: the address of a Studio to ask at once. */
export function addDevice({ call, theme, here, linked, settings, waiting, answer, copies = () => '', does: hub = {}, done, connect = null, kind = 'phone' }) {
  const box = document.createElement('dialog');
  box.id = 'adddevice';
  box.className = 'add';
  box.dataset.ggTheme = theme;
  box.setAttribute('aria-label', 'Add a device');
  let what = kind, which = '', d = null, problem = '', left = 0, asked = 0;
  let found = null, foundAt = 0, looking = false, join = null, askers = '';
  const clock = setInterval(() => {
    if (left && d?.pin) {
      left -= 1;
      if (!left) { d.pin = ''; draw(); } else { const s = box.querySelector('.add-left'); if (s) s.textContent = leaving(); }
    }
    const now = lettingIn(waiting()) + copies();
    if (now !== askers) { askers = now; draw(); }
    if (could() && !looking && Date.now() - foundAt > LOOK * 1000) search();
  }, 1000);
  const leaving = () => `Hides in ${left} second${left === 1 ? '' : 's'}`;
  const runs = () => what === 'computer' || what === 'pi';
  const app = () => what === 'phone' || what === 'tablet'; // it only joins in, or runs a Studio of its own with the app
  const joined = () => join.called ? join.called : app() && join.name !== join.address ? `the ${join.name}` : join.machine; // a phone's own name is only its model
  const could = () => here.here && (runs() || app());

  const b = (does, words, look = 'b', more = '') => `<button class="${look}" data-add="${does}"${more}>${words}</button>`;
  const step = (n, title, inside) => `<section class="add-step"><h2>${n ? `<span class="add-n">${n}</span>` : ''}${title}</h2>${inside}</section>`;
  const orAsk = '<p class="m">Or press <b>Ask to come in</b> there, then <b>Allow</b> here. No PIN needed.</p>';

  function pinStep() {
    if (d.broken) return step(2, 'The PIN needs setting again', d.here ? `<p class="m">Until then no other device can get in.</p>${b('settings', 'Set a PIN')}` : '<p class="m">Do that in Settings, on the machine itself.</p>');
    if (!d.asks) return step(2, 'No PIN needed', `<p class="m">Anyone on this Wi-Fi can come in.</p>${d.here ? b('settings', 'Use a PIN') : ''}`);
    if (!d.pin) return step(2, 'Enter the PIN', `<p class="m">It’s hidden again, so that it isn’t left on show.</p>${b('again', 'Show it again', 'b p')}${orAsk}`);
    return step(2, 'Enter this PIN', `<output class="add-pin" style="--len:${d.pin.length}" aria-label="PIN ${d.pin.split('').join(' ')}">${esc(d.pin)}</output><p class="m add-left">${leaving()}</p>${orAsk}`);
  }

  function cannot() {
    if (problem) return `<div class="add-say"><p role="alert">${esc(problem)}</p>${b('again', 'Try again')}</div>`;
    if (!d) return '<div class="add-say"><p class="m" role="status">One moment</p></div>';
    if (!d.chosen && d.here) return `<div class="add-say"><h2>First, choose about a PIN</h2><p class="m">A PIN keeps out others on the same Wi-Fi. Each device enters it once, or asks to come in.</p><div class="add-row">${b('settings', 'Choose in Settings', 'b p')}</div></div>`;
    if (!d.open) return `<div class="add-say"><h2>Other devices can’t come in yet</h2><p class="m">${d.here ? 'Let phones, tablets and computers on this Wi-Fi open Studio.' : 'Turn on “Use from other devices” in Settings, on the machine itself.'}</p>${d.here ? b('open', 'Let them in', 'b p') : ''}</div>`;
    if (!d.address) return '<div class="add-say"><h2>This machine isn’t on a network</h2><p class="m">Join it to your Wi-Fi first, then try again.</p></div>';
    return '';
  }

  const code = () => { const n = Number(d.qr_size) + 6; return d.qr ? `<svg class="add-qr" viewBox="-3 -3 ${n} ${n}" role="img" aria-label="Code that opens Studio" shape-rendering="crispEdges"><path d="M-3-3h${n}v${n}h-${n}z" fill="#fff"/><path d="${esc(d.qr)}" fill="#000"/></svg>` : ''; };
  const typed = (say) => `<b class="add-at add-big">${esc(d.address)}</b><p class="m">${say}</p>`;

  // Something that joins in: it only needs a browser.
  function joins() {
    const no = cannot();
    if (no) return no;
    const first = what === 'handheld' ? step(1, 'Open this in its browser', typed('In Desktop Mode, on the same Wi-Fi.'))
      : what === 'computer' ? step(1, 'Open this in its browser', typed('It has to be on the same Wi-Fi.'))
        : step(1, `Scan this on the ${what}`, `${code()}<p>Or type <b class="add-at">${esc(d.address)}</b></p><p class="m">It has to be on the same Wi-Fi.</p>`);
    return `<div class="add-steps">${first}${pinStep()}</div>`;
  }

  // Something with a Studio of its own. The two find each other.
  function studios() {
    if (!here.here) return `<p class="m">Two Studios are connected on the machine itself, not from here.</p>`;
    if (join?.which) return `${copyWhich(joined(), nameOf(here.machine), 'copygo')}<div class="opts">${b('justjoin', 'Only connect them, copy nothing', 'b q')}</div>`;
    if (join?.copy?.get) return copyStep(join.copy);
    if (join?.copying) return '<p class="m" role="status">One moment</p>';
    if (join?.state === 'waiting') return `<div class="add-say"><h2>Press Allow on ${esc(joined())}</h2><p>On its screen, or on a device that’s already in there. It shows this number:</p><output class="add-pin add-num" style="--len:2">${esc(join.number)}</output>${b('stopjoin', 'Stop')}</div>`;
    if (join?.state === 'in') return `<div class="add-say">${px('tick', 5)}<h2>Connected to ${esc(joined())}</h2><p class="m">${join.beside ? 'It’s on Home, under Servers. Its projects and settings are its own: bring a shoot over with “Fetch from another device”, in Projects.' : 'Your projects and settings are the same on both.'}</p></div>`;
    const list = (found || []).filter((f) => isPhone(f) === app()).map((f) => `<li class="dev">${pictureOf(f, 3)}<div><b>${esc(nameOf(f))}</b><span class="m">${f.linked ? 'Connected' : isPhone(f) ? 'On your Wi-Fi' : KINDS[kindOfMachine(f)][1]}</span></div>${f.linked ? '' : b('join', 'Connect', 'b p', ` data-address="${esc(f.address)}" data-name="${esc(nameOf(f))}"`)}</li>`).join('');
    const none = !found ? '<p class="m" role="status">Looking on your Wi-Fi…</p>' : list ? '' : app() ? `<p class="m">Open the Studio app on the ${what} and choose Run Studio on it. There, press Add a device, then Let them in. It then shows here.</p>` : `<p class="m" role="status">None found yet. Studio has to be open on it, on the same Wi-Fi${what === 'computer' ? ', with “Use from other devices” turned on in its Settings' : ''}. Still looking.</p>`;
    const old = here.linked && !app() ? '<p class="m">This machine shares its projects and settings with one already. Another one keeps its own.</p>' : '';
    const pin = join?.pin ? `<label for="joinpin">The PIN of ${esc(join.name)}</label><div class="door-name"><input class="field" id="joinpin" inputmode="numeric" autocomplete="off">${b('joinpin', 'Connect', 'b p')}</div>` : '';
    return `${join?.error ? `<p role="alert">${esc(join.error)}</p>` : ''}${pin}${list ? `<ul class="add-found">${list}</ul>` : ''}${none}${old}<details${box.querySelector('details[open]') ? ' open' : ''}><summary>Type its address instead</summary><div class="door-name"><input class="field" id="joinat" placeholder="${what === 'pi' ? 'autocue.local' : '192.168.1.20'}" autocomplete="off" aria-label="Its address">${b('jointyped', 'Connect')}</div></details>`;
  }

  function draw() {
    const old = document.activeElement, held = box.contains(old) && (old.id || old.dataset.add), typing = Object.fromEntries([...box.querySelectorAll('input')].map((i) => [i.id, i.value]));
    const name = (m, words) => `<button data-add="which" data-to="${m}" aria-pressed="${which === m}">${esc(words)}</button>`;
    const two = runs() && (what === 'pi' ? `<section class="add-step add-one"><h2>Studio on your Wi-Fi</h2>${studios()}</section>` : `<section class="add-step add-one"><h2>With Studio on it</h2>${studios()}</section><h2 class="add-or">Or with only a browser</h2>`);
    box.innerHTML = `<header class="add-top"><h1 class="j">Add a device</h1>${b('close', 'Done')}</header>${lettingIn(waiting())}${copies()}
<div class="add-kinds" role="group" aria-label="What you’re adding">${Object.entries(KINDS).map(([k, [, words]]) => `<button class="b" data-add="what" data-to="${k}" aria-pressed="${what === k}">${picture(k)}<span>${words}</span></button>`).join('')}</div>
${linked && !runs() && !(app() && join) ? `<div class="seg two-up add-which" role="group" aria-label="To which machine"><span class="thumb" style="transform:translateX(${which ? 100 : 0}%)" aria-hidden="true"></span>${name('', linked.here)}${name('other', linked.other)}</div>` : ''}${two || ''}${what === 'pi' || app() && join ? '' : joins()}${app() && here.here ? `<section class="add-step add-one"><h2>${join ? 'With Studio running on it' : 'Or with Studio running on it'}</h2>${studios()}</section>` : ''}`;
    for (const [id, v] of Object.entries(typing)) { const i = box.querySelector(`#${id}`); if (i) i.value = v; }
    const again = held && (box.querySelector(`#${CSS.escape(held)}`) || box.querySelector(`[data-add="${held}"]${held === 'what' ? '[aria-pressed=true]' : ''}`));
    (again || box.querySelector('[data-add=close]')).focus();
  }

  async function look() {
    const mine = ++asked;
    d = null; problem = ''; left = 0;
    draw();
    try {
      const got = await call(`/api/add-device${which ? '?machine=other' : ''}`);
      if (mine !== asked) return;
      d = got; left = SHOWN;
    } catch (e) { if (mine !== asked) return; problem = which && /couldn't do that/.test(e.message) ? 'Studio on the other machine needs an update before its PIN can show here.' : e.message; }
    draw();
  }

  async function search() {
    if (!here.here) return;
    looking = true;
    try { found = (await call('/api/found')).studios; } catch { found ||= []; }
    looking = false; foundAt = Date.now();
    if (box.isConnected && could() && join?.state !== 'waiting') draw();
  }

  async function ask(address, name) {
    const mine = join = { address, name: name || address };
    draw();
    try {
      let got = await call('/api/join', { address, copy: true });
      if (join !== mine) return;
      if (got.copies) return await together(mine, got);
      await follow(mine, got);
    } catch (e) { if (join !== mine) return; mine.state = ''; mine.error = e.message; mine.pin = /PIN/.test(e.message); draw(); }
  }
  async function follow(mine, got) {
    while (join === mine) {
      Object.assign(mine, got);
      if (got.state === 'in') { done(); draw(); return; }
      if (got.state !== 'waiting') { mine.error = got.state === 'no' ? `Someone pressed Not now on ${mine.called || mine.machine}.` : 'Nobody answered in time. Press Connect to ask again.'; draw(); return; }
      if (mine.shown !== got.number) { mine.shown = got.number; draw(); }
      await new Promise((ok) => setTimeout(ok, 1500));
      if (join === mine) got = await call('/api/join');
    }
  }

  // Connecting is copying the set-up too, with one yes. Whichever of the two is set up is the one to go by. If both are, the person says.
  async function together(mine, got) {
    Object.assign(mine, got, { copying: true });
    if (got.set_up && got.here_set_up) { mine.which = true; draw(); } else await copyNow(!got.set_up && !!got.here_set_up);
    while (join === mine && box.isConnected && mine.copying) { // the other one only waits for as long as this one keeps asking
      await new Promise((ok) => setTimeout(ok, 1000));
      if (join !== mine || !mine.copying) return;
      try {
        if (mine.state === 'waiting') {
          const now = await call('/api/join');
          if (now.state === 'in') { Object.assign(mine, now); done(); } else if (now.state !== 'waiting' && mine.which) { mine.which = mine.copying = false; mine.error = 'Nobody answered in time. Press Connect to ask again.'; draw(); return; }
        }
        if (!mine.which) { const was = JSON.stringify(mine.copy?.get); mine.copy = await call('/api/copy'); if (was && !mine.copy.get) { mine.copying = false; done(); draw(); return; } if (JSON.stringify(mine.copy.get) !== was) draw(); }
      } catch { /* it asks again */ }
    }
  }
  async function copyNow(gives) {
    const mine = join;
    mine.which = false; draw();
    try { await call('/api/copy/start', { machine: mine.state === 'in' ? mine.id : '', gives, keep: true }); } catch (e) { mine.copying = false; mine.error = e.message; draw(); }
  }

  const does = {
    justjoin: async () => {
      const mine = join;
      mine.which = mine.copying = false;
      await call('/api/copy/notnow', { name: mine.machine }).catch(() => {}); // so it isn't offered on Home straight away
      if (mine.state === 'in') { done(); draw(); return; }
      try { await follow(mine, await call('/api/join', { address: mine.address })); } catch (e) { mine.error = e.message; draw(); }
    },
    close: () => box.close(),
    again: look,
    what: (b) => { what = b.dataset.to; if (which && runs()) { which = ''; look(); } else draw(); if (could() && !found && !looking) search(); },
    which: (b) => { which = b.dataset.to; look(); },
    settings: () => { box.close(); settings('devices', 'PIN'); },
    open: async () => { try { await call('/api/settings', { open_to_network: true }); await look(); } catch (e) { problem = e.message; draw(); } },
    join: (b) => ask(b.dataset.address, b.dataset.name),
    jointyped: () => ask(box.querySelector('#joinat').value.trim()),
    stopjoin: () => { join = null; draw(); },
    joinpin: async () => {
      const mine = join;
      try {
        const got = await call('/api/join', { address: mine.address, pin: box.querySelector('#joinpin').value.trim(), copy: true });
        mine.pin = false; mine.error = '';
        done();
        if (got.copies) return await together(mine, got);
        Object.assign(mine, got);
      } catch (e) { mine.error = e.message; }
      draw();
    },
  };
  box.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-add]'), yes = e.target.closest('[data-do=letin]');
    const copy = e.target.closest('[data-do^=copy],[data-do=usehere]');
    if (copy?.dataset.do === 'copygo') { await copyNow(copy.dataset.gives === 'true'); return; }
    if (copy) { await hub[copy.dataset.do](copy.dataset); if (join?.copying) join.copy = await call('/api/copy').catch(() => join.copy); if (join?.copy && !join.copy.get) join.copying = false; draw(); return; }
    if (yes) { await answer(yes.dataset); askers = lettingIn(waiting()); draw(); }
    if (b) does[b.dataset.add](b);
  });
  box.addEventListener('keydown', (e) => { const to = { joinat: 'jointyped', joinpin: 'joinpin' }[e.target.id]; if (e.key === 'Enter' && to) { e.preventDefault(); does[to](); } });
  const away = () => { if (document.hidden && d?.pin) { left = 0; d.pin = ''; draw(); } };
  document.addEventListener('visibilitychange', away);
  box.addEventListener('close', () => { clearInterval(clock); asked = -1; join = null; document.removeEventListener('visibilitychange', away); box.remove(); });
  document.body.append(box);
  box.showModal();
  look();
  if (connect) { what = connect.kind || 'pi'; ask(connect.address, connect.name); } else if (could()) search();
}
