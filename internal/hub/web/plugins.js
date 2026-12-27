// The plug-ins page: what's added, what's built in, and making a new one.
import { icon, px } from './art.js';
import { esc } from './page.js';

const APPS = [['multicam', 'Multicam'], ['piprompter', 'PiPrompter'], ['anysync', 'AnySync']];
const appName = (id) => APPS.find(([x]) => x === id)?.[1] || id;
const DEVICE = { camera: 'A camera', light: 'A light', slider: 'A slider', gimbal: 'A gimbal', other: 'A device' };
const kind = (p) => `${p.type === 'kit' ? DEVICE[p.kit.device] : p.type === 'pack' ? 'Settings' : 'A panel'} for ${p.for.map(appName).join(' and ')}`;
const pressed = (on) => `aria-pressed="${!!on}"`;
const toggle = (attrs, on, label) => `<button class="sw" ${attrs} data-on="${!on}" ${pressed(on)} aria-label="${esc(label)}"><span class="track"></span><span class="swt">${on ? 'On' : 'Off'}</span></button>`;
const heading = (title, text, side = '') => `<div style="display:flex;flex-wrap:wrap;align-items:flex-end;justify-content:space-between;gap:14px"><div class="titled">${px('plugins', 4)}<div style="display:flex;flex-direction:column;gap:6px"><h1 class="j" style="font-size:38px">${title}</h1><p class="m">${text}</p></div></div>${side}</div>`;
const wants = (list) => (list.length ? `<div style="display:flex;flex-direction:column;gap:8px"><h3 style="font-size:15px">It asks to</h3>${list.map((w) => `<p>${esc(w)}</p>`).join('')}</div>` : '<p>It doesn’t ask for anything.</p>');

// What a person should know before switching one on.
const limits = (p) => (p.type === 'pack' ? '' : p.type === 'kit' ? '<p>It can’t reach anything else: not your files, your other devices or the internet. It runs closed off, in a program of its own.</p>' : `<p>It can’t open your files or footage. A dishonest one could still leak small amounts of what the app tells it${'captions' in (p.uses || {}) ? ', and this one sees the words you say' : ''}.</p>`);
const warning = (text) => `<p class="dotrow"><span style="color:var(--warn);display:flex">${icon.warn}</span><span>${esc(text)}</span></p>`;

export function pluginsPage(data, ui, ai, here) {
  if (ui.step) return build(ui, ai, here);
  const tab = (id, name) => `<button class="b" data-do="tab" data-to="${id}" ${pressed(ui.tab === id)}>${name}</button>`;
  return heading('Plug-ins', 'Add what you need. Switch off what you don’t.')
    + `<div style="display:flex;flex-wrap:wrap;justify-content:space-between;gap:10px"><div class="seg" role="group" aria-label="Show">${tab('added', 'Added')}${tab('builtin', 'Built in')}</div><button class="b p" data-do="step" data-to="1">Build a plug-in with AI</button></div>`
    + (!data ? '' : ui.tab === 'builtin' ? builtIn(data.features) : added(data.plugins, ui.plug) + example(data));
}

// The plug-ins that come with Studio, until they are added.
const example = (data) => (data.examples.length ? `<section class="panel" style="padding:22px 26px;display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:16px"><div style="flex:1 1 320px;display:flex;flex-direction:column;gap:4px"><h2 style="font-size:17px">Plug-ins can add kit</h2><p class="m">Cameras, lights, sliders, gimbals and other devices. Try the ones for a DJI RS 4 or an iFootage Shark Slider Nano II, or one for kit that isn’t there. Nothing real moves while you try it here.</p></div><div class="opts">${data.examples.map((e) => `<button class="b" data-do="tryexample" data-to="${esc(e.id)}">Try the ${esc(e.name.replace(/^Pretend/, 'pretend'))}</button>`).join('')}</div></section>` : '');

// Where it turns up once it is on.
const WHERE = { camera: 'To add your camera, open Cameras, press Cameras at the top and pick this under Type.', light: 'To add your light, open Lights.' };
const where = (p) => (p.type !== 'kit' ? `It shows up once ${esc(p.for.map(appName).join(' and '))} can take plug-ins. That’s still to come.`
  : !p.on ? 'Switch it on, and Multicam can use it.' : WHERE[p.kit.device] || 'To add your device, open Cameras and press Kit at the top.');

function added(list, picked) {
  if (!list.length) return `<section class="panel" style="padding:32px;display:flex;flex-direction:column;gap:8px"><h2 style="font-size:21px">Nothing added yet.</h2><p class="m">Describe something you wish an app did, and have an AI make it.</p></section>`;
  const p = list.find((x) => x.id === picked) || list[0];
  const rows = list.map((x) => `<div style="display:flex;align-items:center;gap:8px"><button class="b pick" data-do="plug" data-to="${esc(x.id)}" ${pressed(x === p)}><span style="font-size:16px">${esc(x.name)}</span><span class="m" style="font-weight:400;font-size:14px">${esc(x.what || (x.for.length ? kind(x) : 'Not working yet'))}</span></button>${toggle(`data-do="switch" data-id="${esc(x.id)}"`, x.on, x.name)}</div>`).join('');
  return `<div class="two"><div style="display:flex;flex-direction:column;gap:8px">${rows}</div><section class="panel" style="padding:26px;display:flex;flex-direction:column;gap:18px"><div style="display:flex;flex-direction:column;gap:5px"><h2 style="font-size:21px">${esc(p.name)}</h2><p class="m">${esc(p.for.length ? kind(p) : 'Not working yet')}</p></div>${p.fix ? '' : wants(p.wants)}${p.refused ? warning(`${p.refused}.`) : p.asks_more ? warning('It’s off because it now asks for more than you agreed to. Switch it on again if that’s fine.') : ''}${p.fix ? '<div><button class="b" data-do="fixadded" data-id="' + esc(p.id) + '">Copy a message for your AI</button></div>' : limits(p)}${p.mine ? `<p class="dotrow" style="gap:10px"><span style="color:var(--ok);display:flex">${icon.tick}</span><span>Made by you. It’s only on this machine.</span></p>` : ''}${p.fix ? '' : `<p class="m" style="font-size:14px">${where(p)}</p>`}<div class="opts">${(p.mine || p.type === 'kit') && !p.fix ? `<button class="b" data-do="tryadded" data-id="${esc(p.id)}">Try it</button>` : ''}<button class="b q" data-do="remove" data-id="${esc(p.id)}">Remove</button></div></section></div>`;
}

function builtIn(list) {
  if (!list.length) return '<section class="panel" style="padding:32px"><p>Your apps don’t list any features that can be switched off yet.</p></section>';
  return `<div class="panel" style="padding:7px 0">${list.map((f) => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600">${esc(f.name)}</p><p class="m" style="font-size:14px">Part of ${esc(f.app_name)}</p></div>${toggle(`data-do="feature" data-app="${esc(f.app)}" data-id="${esc(f.id)}"`, f.on, f.name)}</div>`).join('')}</div><p class="m" style="font-size:14px">Switch one off and it disappears from the screens and stops using memory. Its settings are kept.</p>`;
}

// ---- Build a plug-in

const area = (id, value, hint) => `<textarea id="${id}" data-keep="${id}" rows="${id === 'want' ? 4 : 6}" placeholder="${hint}" spellcheck="false" style="width:100%;border-radius:12px;border:1px solid var(--line);background:var(--bg);color:var(--text);padding:14px 16px;font:inherit;resize:vertical">${esc(value)}</textarea>`;

function build(ui, ai, here) {
  const steps = ['Describe it', 'Make it', 'Try it'].map((name, i) => `<button class="b q" data-do="step" data-to="${i + 1}"${ui.step === i + 1 ? ' aria-current="page"' : ''}${i === 2 && !ui.tried ? ' disabled' : ''}><span>${i + 1}</span><span>${name}</span></button>`).join('');
  return heading('Build a plug-in', 'No coding. Say what you want and let an AI make it.', '<button class="b" data-do="step" data-to="0">Back to plug-ins</button>')
    + `<div class="seg" style="align-self:flex-start">${steps}</div>` + [describe, make, tryIt][ui.step - 1](ui, ai, here);
}

const describe = (ui) => `<section class="panel" style="padding:28px;display:flex;flex-direction:column;gap:24px;max-width:820px"><div style="display:flex;flex-direction:column;gap:10px"><label for="want" style="font-weight:600">What should it do?</label>${area('want', ui.want, 'A big clock with how long this take has been running. Turn it orange after nine minutes. Or: control my slider, a Brand Model 2.')}</div><div style="display:flex;flex-direction:column;gap:10px"><p style="font-weight:600">Which app is it for?</p><div class="seg" style="align-self:flex-start" role="group" aria-label="App">${APPS.map(([id, name]) => `<button class="b" data-do="forapp" data-to="${id}" ${pressed(ui.forApp === id)}>${name}</button>`).join('')}</div></div><div><button class="b p" data-do="step" data-to="2">Next</button></div></section>`;

const card = (title, text, inside) => `<section class="panel" style="padding:28px;display:flex;flex-direction:column;gap:18px;max-width:820px"><div style="display:flex;flex-direction:column;gap:6px"><h2 style="font-size:19px">${title}</h2><p class="m">${text}</p></div>${inside}</section>`;

function make(ui, ai, here) {
  return own(ui, ai) + card(ai?.build ? 'Or use an AI chat' : 'Use an AI chat', 'Any of them will do. There’s nothing to set up here.', `<div style="display:flex;flex-direction:column;gap:10px"><p>Copy the brief and paste it into your chat. It has your idea and the rules a plug-in must follow. Your scripts and footage are never in it.</p><div><button class="b${ai?.build ? '' : ' p'}" data-do="brief" style="min-width:160px">${ui.copied === 'chat' ? 'Copied' : 'Copy the brief'}</button></div></div><div style="display:flex;flex-direction:column;gap:10px"><label for="answer">Then paste what it gives you back here.</label>${area('answer', ui.answer, 'Paste its whole answer')}${ui.problem ? `<div role="status" class="dotrow"><span style="color:var(--warn);display:flex">${icon.warn}</span><div style="display:flex;flex-direction:column;align-items:flex-start;gap:12px"><p><strong style="font-weight:600">That one won’t work yet.</strong> The hub says: ${esc(ui.problem.problem)}.</p><p>Copy this message to your AI, then paste its new answer above.</p><button class="b" data-do="fix">Copy the message</button></div></div>` : ''}<div><button class="b" data-do="check">Try it</button></div></div>`)
    + (here ? card('Or use a coding agent on this machine', 'For agents that save files themselves, such as Claude Code.', `<p>Copy its brief and give it to your agent. The plug-in turns up under Added, switched off, for you to try.</p><div><button class="b" data-do="brief" data-files="true" style="min-width:160px">${ui.copied === 'files' ? 'Copied' : 'Copy its brief'}</button></div>`) : '');
}

// Making it here, with an AI the person has added.
function own(ui, ai) {
  if (!ai || ai.error) return '';
  if (!ai.build) return ai.can_change ? card('Make it here', 'Add your own AI once, and the hub can make plug-ins for you.', '<div><button class="b" data-do="toai">Add an AI</button></div>') : '';
  const seconds = ui.making ? Math.floor((Date.now() - ui.making.since) / 1000) : 0;
  const inside = ai.no_build ? `<p>${esc(ai.no_build)}</p>`
    : ui.making ? `<div class="titled">${px('connect', 4, true)}<p role="status">${esc(ai.build)} is making it. ${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}</p></div><div><button class="b" data-do="stop">Stop</button></div>`
      : `${ui.said ? `<div role="status" class="dotrow"><span style="color:var(--warn);display:flex">${icon.warn}</span><p style="white-space:pre-line;overflow-wrap:anywhere">${esc(ui.said)}</p></div>` : ''}<div><button class="b p" data-do="make">Make it with ${esc(ai.build)}</button></div>`;
  return card('Make it here', `Your description and the rules for plug-ins go to ${esc(ai.build)}, and nothing else. Any charge goes on your account with them.`, inside);
}

const tile = (name, bg, left) => `<div style="position:relative;background:${bg};border-radius:8px;overflow:hidden"><div style="position:absolute;left:${left}%;bottom:-12%;width:26%;height:62%;border-radius:48% 48% 0 0;background:#0C0B14"></div><div style="position:absolute;left:${left + 6}%;bottom:42%;width:14%;aspect-ratio:1;border-radius:50%;background:#0C0B14"></div><span style="position:absolute;left:10px;top:8px;font-size:13px;font-weight:600;color:#fff">${name}</span></div>`;

function tryIt({ tried: t, plays }) {
  const frame = `<iframe id="tryframe" title="${esc(t.plugin.name)}" sandbox="allow-scripts" src="/try/${esc(t.try)}?${plays}" style="width:100%;height:100%;border:0;border-radius:8px;background:#161424"></iframe>`;
  const preview = t.plugin.type === 'kit'
    ? '<div class="panel" id="trykit"></div><p class="m" style="font-size:14px">Nothing is connected. The plug-in is only pretending, so none of your kit moves or changes.</p>'
    : t.plugin.type === 'pack'
    ? `<pre class="panel" style="margin:0;padding:22px;overflow:auto;max-height:420px">${esc(JSON.stringify(t.plugin.pack, null, 2))}</pre>`
    : `<div style="background:#000;border-radius:16px;padding:10px;aspect-ratio:16/10;display:grid;gap:6px;${t.plugin.for.includes('multicam') ? 'grid-template:repeat(2,minmax(0,1fr))/repeat(2,minmax(0,1fr))' : ''}">${t.plugin.for.includes('multicam') ? tile('Wide', '#4A5578', 37) + tile('Close', '#6B4F63', 12) + tile('Top', '#3F6169', 58) : ''}${frame}</div><div style="display:flex;flex-wrap:wrap;align-items:center;gap:14px"><button class="b" data-do="replay">Play it again</button><p class="m" style="font-size:14px">A made-up shoot. Your real cameras and scripts aren’t touched.</p></div>`;
  return `<div class="two"><section style="display:flex;flex-direction:column;gap:12px">${preview}</section><section class="panel" style="padding:26px;display:flex;flex-direction:column;gap:20px"><div style="display:flex;flex-direction:column;gap:5px"><h2 style="font-size:21px">${esc(t.plugin.name)}</h2><p class="m">${esc(kind(t.plugin))}, made by ${t.plugin.id.startsWith('mine.') ? 'you' : esc(t.plugin.by || 'someone else')}</p></div>${wants(t.wants)}${limits(t.plugin)}<div style="display:flex;flex-wrap:wrap;gap:8px"><button class="b p" data-do="add">Switch it on</button>${t.plugin.id.startsWith('mine.') ? '<button class="b" data-do="step" data-to="1">Change something</button>' : ''}</div></section></div>`;
}

// Plays the made-up shoot to the plug-in, the way an app would.
let timers = [];
export function play(frame, samples) {
  timers.forEach(clearTimeout);
  let at = 0;
  const css = getComputedStyle(document.getElementById('hub'));
  const colours = Object.fromEntries(['panel', 'text', 'muted', 'accent', 'warn'].map((c) => [c, css.getPropertyValue(`--${c}`).trim()]));
  timers = samples.map(({ after, event, data }) => setTimeout(() => frame.contentWindow?.postMessage({ suite: 1, event, data: event === 'hello' ? { ...data, colours } : data }, '*'), at += after));
}

// Browsers only offer the clipboard on this machine or over https.
export async function copy(text) {
  try { await navigator.clipboard.writeText(text); return true; } catch { /* the older way, below */ }
  const box = Object.assign(document.createElement('textarea'), { value: text });
  box.style.cssText = 'position:fixed;opacity:0';
  document.body.append(box);
  box.select();
  const ok = document.execCommand('copy');
  box.remove();
  return ok;
}
