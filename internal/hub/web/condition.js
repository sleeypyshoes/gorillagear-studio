// How a machine is doing, on Home and on every page: its power, heat, space and Wi-Fi, what it is doing, and who uses it. An AI is told
// the same (condition.go). What a machine doesn't say isn't shown.
import { icon } from './art.js';
import { inApp, isPhone, thisDevice } from './letin.js';
import { esc } from './page.js';

const GB = 1e9;
const has = (n) => n !== null && n !== undefined;
const clock = (t) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
const freeOf = (s) => (s.total < 1000 * GB ? `${Math.floor(s.free / GB)} of ${size(s.total)} free` : `${size(s.free)} of ${size(s.total)} free`);
/** At 21:40, and with the day once that isn't today. */
const when = (t) => new Date(t).toDateString() === new Date().toDateString() ? clock(t) : `${new Date(t).toLocaleDateString([], { day: 'numeric', month: 'short' })}, ${clock(t)}`;
const long = (n) => (n >= 60 ? `${Math.floor(n / 60)}h ${String(n % 60).padStart(2, '0')}m` : `${n} min`);
const size = (n) => (n >= 1000 * GB ? `${(n / 1000 / GB).toFixed(1)} TB` : `${Math.floor(n / GB)} GB`);

/** Its own battery and whether power comes in. A Studio from before it said so has the Pi's among the others. */
export function powerOf(s) {
  const pi = (s?.batteries || []).find((b) => b.name === 'Pi');
  const p = s?.power || (pi && { battery: pi.percent, mains: pi.charging, minutes_left: pi.minutes_left });
  if (!p || !has(p.battery) && !has(p.mains)) return null;
  const on = p.mains === false && has(p.battery);
  return { ...p, level: pi?.level || (on && p.battery <= 10 ? 'critical' : on && p.battery <= 20 ? 'low' : '') };
}

export const cell = (n) => `<span class="cell" aria-hidden="true"><i style="width:${Math.max(0, Math.min(100, n))}%"></i></span>`;
const bolt = (p) => (p.mains && has(p.battery) ? icon.bolt : '');
const tight = (s) => s.free < Math.max(20 * GB, s.total * 0.05);
const hot = (h) => !!h && (!!h.level || !!h.slowed);

function heatSays(h) {
  const c = has(h.celsius) ? `${Math.round(h.celsius)}°C` : '';
  if (h.slowed && c) return `${c}, slowed down`;
  return hot(h) ? c ? `${c}, too hot` : 'Too hot' : c || 'Fine';
}

function powerSays(p) {
  if (!has(p.battery)) return p.mains ? 'Mains' : '';
  return [`${p.battery}%`, p.mains ? p.battery >= 100 ? 'plugged in' : 'charging' : has(p.minutes_left) ? `about ${long(p.minutes_left)} left` : p.mains === false ? 'not charging' : ''].filter(Boolean).join(', ');
}

function wifiSays(w) {
  if (w.hotspot) return 'Its own hotspot';
  if (!w.connected) return 'Off';
  return [has(w.signal) ? `${w.signal}%` : 'On', w.note ? w.note.startsWith('Losing') ? 'unsteady' : w.note.toLowerCase() : w.band ? `${w.band} GHz` : ''].filter(Boolean).join(', ');
}

const DOES = { recording: 'Recording', prompting: 'Prompting' }, STEP = { ingest: 'Bringing in clips', clean: 'Cleaning the sound', enhance: 'Cleaning the sound', conform: 'Making the edit', sync: 'Syncing', deliver: 'Uploading' };
/** What it is in the middle of, in a few words. */
export function doesNow(m) {
  const busy = [...new Set((m.apps || []).flatMap((a) => a.busy || []))].map((b) => DOES[b] || b[0].toUpperCase() + b.slice(1));
  const s = (m.shoots || []).find((x) => x.status === 'working' && (x.machine || '').toLowerCase() === (m.name || '').toLowerCase());
  const step = s?.steps?.find((x) => x.state === 'running');
  if (s && !busy.length) busy.push(step ? `${STEP[step.step] || 'Working on a shoot'}${step.progress ? `, ${Math.round(step.progress * 100)}%` : ''}` : 'Working on a shoot');
  return busy.join(', ') || 'Nothing';
}

const row = (name, says, warn = false) => (says ? `<div class="cd-row"><dt>${name}</dt><dd${warn ? ' class="cd-warn"' : ''}>${esc(says)}</dd></div>` : '');

/** The line under the machine that is picked, and what it opens to. One that is silent has what it said last, open from the start. */
export function conditionLine(m, open) {
  const from = m.off ? m.last && { ...m, status: m.last.status, apps: m.last.apps, shoots: m.last.shoots } : m;
  if (!from?.status) return '';
  const s = from.status, p = powerOf(s), h = s.heat, sp = s.space;
  const short = m.off ? `<span>Last heard at ${when(m.last.at)}</span>` : [
    p && (has(p.battery) ? `<span${p.level ? ' class="cd-warn"' : ''}>${cell(p.battery)}${bolt(p)}${p.battery}%</span>` : p.mains ? '<span>Mains</span>' : ''),
    h && has(h.celsius) ? `<span${hot(h) ? ' class="cd-warn"' : ''}>${Math.round(h.celsius)}°C</span>` : hot(h) ? '<span class="cd-warn">Too hot</span>' : '',
    sp && `<span${tight(sp) ? ' class="cd-warn"' : ''}>${size(sp.free)} free</span>`].filter(Boolean).join('');
  if (!short) return '';
  const others = (s.batteries || []).filter((b) => b.name !== 'Pi' && has(b.percent));
  const using = m.using || [];
  const rows = [
    p && row('Power', powerSays(p) + (h?.weak_power ? '. Its supply is too weak' : ''), !!p.level || !!h?.weak_power || !!m.off && dying(p)),
    ...others.map((b) => row(esc(b.name), `${b.percent}%${has(b.minutes_left) ? `, about ${long(b.minutes_left)}` : ''}`, !!b.level)),
    h && row('Heat', heatSays(h), hot(h)),
    sp && row('Space', freeOf(sp), tight(sp)),
    s.wifi && row('Wi-Fi', wifiSays(s.wifi), !!s.wifi.level),
    row(m.off ? 'Doing then' : 'Doing now', doesNow(from)),
    row('Open', (from.apps || []).filter((a) => a.running).map((a) => a.name.replace(/ Viewer$/, '')).join(', ') || 'No apps'),
    row('Used by', using.map((u) => (m.off ? `${u.name}, at ${clock(u.last)}` : `${u.name}, since ${clock(u.since)}`)).join('. ') || (m.off ? '' : 'Nobody')),
  ].filter(Boolean).join('');
  return `<div class="cd${open ? ' o' : ''}"><button class="cd-top" data-do="condition" aria-expanded="${!!open}" aria-label="How ${esc(m.own ? 'this one' : m.label)} is doing">${icon.open}<span class="cd-short">${short}</span></button>${open ? `<dl>${rows}</dl>` : ''}</div>`;
}

const dying = (p) => p.mains === false && has(p.battery) && p.battery <= 25;
/** Why one that doesn't answer may be silent, if its battery was running out. */
export function ranOut(m) {
  const p = m.last && powerOf(m.last.status);
  return p && dying(p) ? `It was at ${p.battery}% and not charging when last heard, so its battery may have run out.` : '';
}

/** On its tile, in place of "On": what it wants. */
export function wants(m) {
  const p = powerOf(m.status);
  return p?.level ? `${p.battery}%, plug it in` : hot(m.status?.heat) ? 'Too hot' : '';
}

const nameIn = (m) => m.called || (m.own ? isPhone(m) || m.kind === 'pi' ? `This ${m.kind === 'pi' ? 'Pi' : m.label}` : 'This computer' : m.label === m.name ? m.name : `The ${m.kind === 'pi' ? 'Pi' : m.label}`);

/** What to tell on every page. key: what it is about, so that "OK" lasts until it gets worse, or is over and starts again. */
export function troubles(list, devices = []) {
  const all = [...list.filter((m) => !m.off).map((m) => ({ who: nameIn(m), id: m.id, p: powerOf(m.status), h: m.status?.heat, own: m.own && !isPhone(m) && m.kind !== 'pi' })),
    ...devices.map((d) => ({ who: d.name, id: d.ids[0], p: powerOf(d), h: d.heat }))];
  return all.flatMap(({ who, id, p, h, own }) => [
    // A computer tells about its own battery itself
    p?.level && !own && { key: `${id} power ${p.level}`, title: has(p.minutes_left) ? `${who} has about ${long(p.minutes_left).replace(/ min$/, p.minutes_left === 1 ? ' minute' : ' minutes')} left` : `${who} is at ${p.battery}%`, text: `${has(p.minutes_left) ? `Its battery is at ${p.battery}% and nothing` : 'Nothing'} is charging it. Plug it in before the next take.` },
    h?.weak_power && { key: `${id} weak`, title: `${who} isn’t getting enough power`, text: 'It can stop in the middle of a take. Use its own charger, and unplug what it is charging.' },
    hot(h) && { key: `${id} hot`, title: `${who} is too hot`, text: `${has(h.celsius) ? `It’s at ${Math.round(h.celsius)}°C. ` : ''}It slows itself down like this. Give it air, or a rest before the next take.` },
  ].filter(Boolean));
}

const seen = new Set();
export const heardIt = (key) => seen.add(key);
/** The strip on every page, but never in the middle of a take on this screen: it would push the script down. */
export function troubleStrip(list, devices, quiet) {
  const all = troubles(list, devices), now = new Set(all.map((t) => t.key));
  for (const k of seen) if (!now.has(k) && !(k.endsWith(' low') && now.has(k.replace(/low$/, 'critical')))) seen.delete(k);
  const t = quiet ? null : all.find((x) => !seen.has(x.key));
  return t ? `<section class="panel cd-tell" role="alert">${icon.warn}<div><b>${esc(t.title)}</b><span class="m">${esc(t.text)}</span></div><button class="b" data-do="heardit" data-key="${esc(t.key)}">OK</button></section>` : '';
}

/** A device that joined in, in a few words: its battery, and whether it is too hot. */
export function ofDevice(d) {
  const p = powerOf(d);
  const says = [p && has(p.battery) ? `<span class="cd-dev${p.level ? ' cd-warn' : ''}">${cell(p.battery)}${bolt(p)}${p.battery}%</span>` : '', hot(d.heat) ? '<span class="cd-dev cd-warn">Too hot</span>' : ''].join('');
  return says && `<span class="cd-devs">${says}</span>`;
}

/** This device says how it is, once a minute, if its browser knows: Chrome does, on a safe address. The Studio app says it by itself. */
let told = 0;
export async function tell(call, here, id) {
  if (here.here || inApp() || !navigator.getBattery || Date.now() - told < 60e3) return;
  told = Date.now();
  const b = await navigator.getBattery().catch(() => null);
  // A desktop says that it is full and charging, for ever
  if (!b || b.level === 1 && b.charging && b.chargingTime === 0 && thisDevice()[0] === 'computer') return;
  call('/api/condition', { id, battery: Math.round(b.level * 100), charging: b.charging }).catch(() => {});
}
