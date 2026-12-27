// "Add a device": what another phone, tablet or computer needs to come in, large enough to read across a room. It lies over the whole
// page, only ever after a press, and the PIN goes again by itself.
import { icon, px } from './art.js';
import { esc } from './page.js';

const SHOWN = 60; // seconds

export const addButton = (look = 'b') => `<button class="${look}" data-do="adddevice">${icon.add}<span>Add a device</span></button>`;

export function addDevice({ call, theme, linked, settings }) {
  const box = document.createElement('dialog');
  box.id = 'adddevice';
  box.className = 'add';
  box.dataset.ggTheme = theme;
  box.setAttribute('aria-label', 'Add a device');
  let which = '', d = null, problem = '', left = 0, asked = 0;
  const clock = setInterval(() => {
    if (!left || !d?.pin) return;
    left -= 1;
    if (!left) { d.pin = ''; draw(); } else { const s = box.querySelector('.add-left'); if (s) s.textContent = leaving(); }
  }, 1000);
  const leaving = () => `Hides in ${left} second${left === 1 ? '' : 's'}`;

  const b = (what, words, look = 'b') => `<button class="${look}" data-add="${what}">${words}</button>`;
  const step = (n, title, inside) => `<section class="add-step"><h2><span class="add-n">${n}</span>${title}</h2>${inside}</section>`;

  function pinStep() {
    if (d.broken) return step(2, 'The PIN needs setting again', d.here ? `<p class="m">Until then no other device can get in.</p>${b('settings', 'Set a PIN')}` : '<p class="m">Do that in Settings, on the machine itself.</p>');
    if (!d.asks) return step(2, 'No PIN needed', `<p class="m">Anyone on this Wi-Fi can come in.</p>${d.here ? b('settings', 'Use a PIN') : ''}`);
    if (!d.pin) return step(2, 'Enter the PIN', `<p class="m">It’s hidden again, so that it isn’t left on show.</p>${b('again', 'Show it again', 'b p')}`);
    return step(2, 'Enter this PIN', `<output class="add-pin" style="--len:${d.pin.length}" aria-label="PIN ${d.pin.split('').join(' ')}">${esc(d.pin)}</output><p class="m add-left">${leaving()}</p>`);
  }

  function inside() {
    if (problem) return `<div class="add-say"><p role="alert">${esc(problem)}</p>${b('again', 'Try again')}</div>`;
    if (!d) return '<div class="add-say"><p class="m" role="status">One moment</p></div>';
    if (!d.chosen && d.here) return `<div class="add-say"><h2>First, choose about a PIN</h2><p class="m">A PIN keeps out others on the same Wi-Fi. Each device enters it once.</p><div class="add-row">${b('settings', 'Choose in Settings', 'b p')}</div></div>`;
    if (!d.open) return `<div class="add-say"><h2>Other devices can’t come in yet</h2><p class="m">${d.here ? 'Let phones, tablets and computers on this Wi-Fi open Studio.' : 'Turn on “Use from other devices” in Settings, on the machine itself.'}</p>${d.here ? b('open', 'Let them in', 'b p') : ''}</div>`;
    if (!d.address) return '<div class="add-say"><h2>This machine isn’t on a network</h2><p class="m">Join it to your Wi-Fi first, then try again.</p></div>';
    return `<div class="add-steps">${step(1, 'Scan this on the new device', `${d.qr ? `<svg class="add-qr" viewBox="-3 -3 ${Number(d.qr_size) + 6} ${Number(d.qr_size) + 6}" role="img" aria-label="Code that opens Studio" shape-rendering="crispEdges"><path d="M-3-3h${Number(d.qr_size) + 6}v${Number(d.qr_size) + 6}h-${Number(d.qr_size) + 6}z" fill="#fff"/><path d="${esc(d.qr)}" fill="#000"/></svg>` : ''}<p>Or type <b class="add-at">${esc(d.address)}</b></p><p class="m">It has to be on the same Wi-Fi.</p>`)}${pinStep()}</div>`;
  }

  function draw() {
    const held = box.contains(document.activeElement) && document.activeElement.dataset.add;
    const name = (m, words) => `<button data-add="which" data-to="${m}" aria-pressed="${which === m}">${esc(words)}</button>`;
    box.innerHTML = `<header class="add-top"><h1 class="j">${px(d?.machine?.kind === 'pi' ? 'box' : 'laptop', 2)}<span>Add a device</span></h1>${b('close', 'Done')}</header>
${linked ? `<div class="seg two-up add-which" role="group" aria-label="To which machine"><span class="thumb" style="transform:translateX(${which ? 100 : 0}%)" aria-hidden="true"></span>${name('', linked.here)}${name('other', linked.other)}</div>` : ''}${inside()}`;
    (box.querySelector(`[data-add="${held || 'close'}"]`) || box.querySelector('[data-add=close]')).focus();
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

  const does = {
    close: () => box.close(),
    again: look,
    which: (b) => { which = b.dataset.to; look(); },
    settings: () => { box.close(); settings('devices', 'PIN'); },
    open: async () => { try { await call('/api/settings', { open_to_network: true }); await look(); } catch (e) { problem = e.message; draw(); } },
  };
  box.addEventListener('click', (e) => { const b = e.target.closest('[data-add]'); if (b) does[b.dataset.add](b); });
  const away = () => { if (document.hidden && d?.pin) { left = 0; d.pin = ''; draw(); } };
  document.addEventListener('visibilitychange', away);
  box.addEventListener('close', () => { clearInterval(clock); asked = -1; document.removeEventListener('visibilitychange', away); box.remove(); });
  document.body.append(box);
  box.showModal();
  look();
}
