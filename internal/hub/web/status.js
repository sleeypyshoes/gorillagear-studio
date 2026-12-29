// The top of every page: the time, the batteries, the Wi-Fi and the room left. Full screen hides the system's own.
import { icon } from './art.js';
import { esc } from './page.js';

const GB = 1e9;
const left = (m) => (m >= 60 ? `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m` : `${m}m`);
const room = (n) => (n >= 1000 * GB ? `${(n / 1000 / GB).toFixed(1)} TB` : `${Math.floor(n / GB)} GB`);

function part(name, text, drawing, level = '', more = '', whole = '') {
  return `<span class="st ${level}" title="${esc(`${name}: ${whole || text}${more && `, ${more}`}`)}">${drawing}<span class="st-name">${esc(name)}</span><span${whole && ' class="why"'}>${esc(text)}</span>${more ? `<span class="st-more">${esc(more)}</span>` : ''}</span>`;
}

function battery(b, more = '') {
  const known = b.percent !== null && b.percent !== undefined;
  const drawing = `<span class="cell" aria-hidden="true"><i style="width:${known ? Math.max(0, Math.min(100, b.percent)) : 0}%"></i></span>`;
  return part(b.name, known ? `${b.percent}%` : 'Not found', drawing + (b.charging ? icon.bolt : ''), (known ? b.level || '' : 'off') + more, b.minutes_left ? `about ${left(b.minutes_left)}` : '');
}

function wifi(w) {
  const lit = w.hotspot ? 4 : w.connected ? w.bars : 0;
  const bars = `<span class="bars" aria-hidden="true">${[1, 2, 3, 4].map((n) => `<i class="${n <= lit ? 'lit' : ''}"></i>`).join('')}</span>`;
  // A good signal can still be marked, for lost packets or no internet, so the reason is said instead of the signal
  const why = w.connected && w.level && w.note ? (w.note.startsWith('Losing') ? 'Unsteady' : w.note) : '';
  const text = w.hotspot ? 'Hotspot' : !w.connected ? 'Off' : why || (w.signal ? `${w.signal}%` : 'On');
  return part('Wi-Fi', text, bars, w.level || '', w.connected && w.band && !why ? `${w.band} GHz` : '', why ? w.note : '');
}

// Another machine's battery is up here only when it runs low, and says whose it is.
const farBatteries = (m) => (m.status?.batteries || []).filter((b) => b.level).map((b) => battery({ ...b, name: `${m.kind === 'pi' && !m.label.includes(',') ? 'Pi' : m.label}: ${b.name === 'Pi' ? 'own battery' : b.name}` }, ' far'));

/** How this machine is doing, and never another in its place. An older hub says nothing at all. */
export function statusBar(s, others = []) {
  const far = others.flatMap(farBatteries);
  const parts = !s ? far : [...s.batteries.map((b) => battery(b)), ...far, s.wifi ? wifi(s.wifi) : '',
    s.space ? part('Space', `${room(s.space.free)} free`, icon.drive, s.space.free < Math.max(20 * GB, s.space.total * 0.05) ? 'room low' : 'room') : ''];
  return `<div class="status" role="group" aria-label="This machine">${parts.join('')}<time>${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</time></div>`;
}

/** Another machine's batteries in one line, for its place on Home. */
export const batteriesOf = (m) => (m.status?.batteries || []).filter((b) => b.percent != null).map((b) => `${b.name === 'Pi' ? 'Its own battery' : b.name} ${b.percent}%${b.charging ? ', on power' : ''}`).join('. ');
