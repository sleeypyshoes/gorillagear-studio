// A plug-in that controls kit, being tried: its controls, working, with nothing connected. Multicam draws the real ones itself.
const make = (tag, attrs = {}, ...kids) => {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (v !== null && v !== undefined) e.setAttribute(k, v);
  e.append(...kids.filter((x) => x !== null && x !== undefined));
  return e;
};
// A light has the same controls as every light in Studio, so they aren't in its own list.
const LIGHT = (light) => [{ key: 'on', type: 'switch', label: 'On' }, ...(light.colour ? [{ key: 'mode', type: 'choice', label: 'Mode', options: ['white', 'colour'] }] : []),
  { key: 'brightness', type: 'range', label: 'Brightness', min: 0, max: 100, step: 1, unit: '%' },
  { key: 'kelvin', type: 'range', label: 'Warm to cool', min: light.kelvin[0], max: light.kelvin[1], step: 100, unit: 'K' },
  ...(light.colour ? [{ key: 'hue', type: 'range', label: 'Colour', min: 0, max: 360, step: 1, unit: '°' }, { key: 'saturation', type: 'range', label: 'Strength', min: 0, max: 100, step: 1, unit: '%' }] : [])];

let now = null; // { box, stop }

/** Fills the box for the plug-in being tried, once: after that it looks after itself, until another is tried or the page is left. */
export function tryKit(box, tried, call) {
  if (!box) { now?.stop(); now = null; return; }
  if (now?.box === box && now.id === tried.try) return;
  now?.stop();
  const light = tried.plugin.kit.light, state = light ? { on: true, mode: 'white', brightness: 50, kelvin: light.kelvin[0], hue: 0, saturation: 100 } : {};
  const path = `/api/try/${tried.try}/kit`, note = make('p', { class: 'm', role: 'status' }), wrong = make('p', { role: 'alert', style: 'color:var(--error-text)' });
  const list = make('div', { class: 'kit-controls' }), head = make('div', { class: 'opts' });
  box.replaceChildren(head, list, note, wrong);
  let shown = '', timer, held = '', gone = false;
  const send = async (what, more) => {
    try { await call(path, { do: what, with: more }); wrong.textContent = ''; } catch (e) { wrong.textContent = e.message; }
    look();
  };
  // Something that moves goes there at a calm speed. Multicam has its keyframes, its speed and the rest
  let axes = [], at = {};
  const move = (key, value) => {
    const a = axes.find((x) => x.key === key);
    return send('move', { to: { [key]: value }, seconds: Math.max(0.1, Math.abs(value - (at[key] ?? value)) / (a.fastest * 0.4)) });
  };
  const own = new Set();
  const use = (key, value) => {
    if (key.startsWith('axis ')) return move(key.slice(5), value);
    if (!own.has(key)) return send('set', { key, value });
    state[key] = value;
    return send('light', { state });
  };
  const control = (c) => {
    if (c.type === 'button') return make('button', { class: 'b', onclick: () => use(c.key, true) }, c.label);
    if (c.type === 'hold') {
      const end = () => { if (held === c.key) { held = ''; use(c.key, false); } };
      return make('button', { class: 'b', onpointerdown: () => { held = c.key; use(c.key, true); }, onpointerup: end, onpointerleave: end, onpointercancel: end }, c.label);
    }
    if (c.type === 'switch') return make('button', { class: 'sw', 'data-key': c.key, 'aria-pressed': 'false', 'aria-label': c.label, onclick: (e) => use(c.key, e.currentTarget.getAttribute('aria-pressed') !== 'true') }, make('span', { class: 'track' }), make('span', { class: 'swt' }, c.label));
    if (c.type === 'text') return make('p', { class: 'kit-text' }, make('span', { class: 'm' }, `${c.label}: `), make('span', { 'data-key': c.key }));
    if (c.type === 'choice') return make('label', { class: 'kit-row' }, make('span', { class: 'm' }, c.label), make('select', { class: 'field', 'data-key': c.key, onchange: (e) => use(c.key, e.target.value) }, ...c.options.map((o) => make('option', { value: o }, o))));
    const out = make('output', { 'data-for': c.key, 'data-unit': c.unit || '' });
    return make('label', { class: 'kit-row' }, make('span', { class: 'm' }, c.label), out, make('input', { type: 'range', min: c.min, max: c.max, step: c.step, 'data-key': c.key,
      oninput: (e) => { held = c.key; out.textContent = e.target.value + (c.unit || ''); }, onchange: (e) => { held = ''; use(c.key, Number(e.target.value)); } }));
  };
  const put = (st) => {
    axes = st.axes || []; at = st.at || {};
    const controls = [...axes.map((a) => ({ ...a, key: `axis ${a.key}`, type: 'range', step: 0.1 })), ...(light ? LIGHT(light) : []), ...st.controls], key = JSON.stringify([controls.map(({ value, ...c }) => c), st.can]);
    if (key !== shown) {
      shown = key;
      own.clear();
      if (light) for (const c of LIGHT(light)) own.add(c.key);
      head.replaceChildren(...[
        st.can.includes('record') ? make('button', { class: 'b', 'data-rec': '', onclick: (e) => send('record', { on: e.currentTarget.getAttribute('aria-pressed') !== 'true' }) }, 'Record') : null,
        st.can.includes('stop') ? make('button', { class: 'b p', onclick: () => send('stop') }, 'Stop') : null].filter(Boolean));
      const press = controls.filter((c) => c.type === 'button' || c.type === 'hold');
      list.replaceChildren(...controls.filter((c) => !press.includes(c)).map(control), ...(press.length ? [make('div', { class: 'opts' }, ...press.map(control))] : []));
      if (!controls.length) list.append(make('p', { class: 'm' }, 'It has no controls.'));
    }
    const values = { ...st.values, ...Object.fromEntries(Object.entries(at).map(([k, v]) => [`axis ${k}`, Math.round(v * 10) / 10])), ...(light ? state : {}) };
    for (const e of list.querySelectorAll('[data-key]')) {
      const v = values[e.dataset.key];
      if (v === undefined || held === e.dataset.key || e === document.activeElement && e.tagName === 'SELECT') continue;
      if (e.type === 'range') { e.value = v; e.previousSibling.textContent = `${v}${e.previousSibling.dataset.unit}`; } else if (e.classList.contains('sw')) e.setAttribute('aria-pressed', String(v === true)); else if (e.tagName === 'SELECT') e.value = v; else e.textContent = String(v);
    }
    const rec = head.querySelector('[data-rec]');
    if (rec) { rec.setAttribute('aria-pressed', String(st.recording)); rec.textContent = st.recording ? 'Stop recording' : 'Record'; }
    note.textContent = [st.note, st.battery === undefined ? '' : `Battery ${st.battery}%`].filter(Boolean).join(' · ');
    if (st.status === 'failed') { wrong.textContent = `It stopped: ${st.error}`; gone = true; }
  };
  const look = async () => {
    clearTimeout(timer);
    if (gone) return;
    try { put(await call(path)); } catch (e) { wrong.textContent = e.message; gone = true; }
    if (!gone && now?.box === box) timer = setTimeout(look, 300);
  };
  now = { box, id: tried.try, stop: () => { gone = true; clearTimeout(timer); } };
  if (tried.kit) put(tried.kit);
  look();
}
