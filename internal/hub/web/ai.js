// The AI page in Settings: each AI is added once, and every app can use it.
import { esc } from './page.js';

const KINDS = [['claude', 'Claude'], ['gemini', 'Gemini'], ['openai', 'OpenAI'], ['local', 'Local model'], ['other', 'Another one']];
const WHERE = {
  claude: 'Make a key at platform.claude.com.',
  gemini: 'Make a key at aistudio.google.com.',
  openai: 'Make a key at platform.openai.com.',
  local: 'For Ollama, LM Studio and others that run on your own machine or network. If it’s on another machine, your scripts cross the Wi-Fi unprotected.',
  other: 'Any service with an OpenAI-style address, such as OpenRouter.',
};

const row = (title, text, control) => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600">${title}</p><p class="m" style="font-size:14px">${text}</p></div>${control}</div>`;
const options = (list, now) => list.map(([id, name]) => `<option value="${esc(id)}"${id === now ? ' selected' : ''}>${esc(name)}</option>`).join('');
const part = (title, text) => `<div style="display:flex;flex-direction:column;gap:4px;margin-top:10px"><h2 style="font-size:21px">${title}</h2>${text ? `<p class="m">${text}</p>` : ''}</div>`;
const box = (inside) => `<div class="panel" style="padding:7px 0">${inside}</div>`;
const input = (id, label, hint, type = 'text') => `<label style="display:flex;flex-direction:column;gap:7px"><span style="font-weight:600">${label}</span><input class="field" id="${id}" type="${type}" placeholder="${hint}" autocomplete="off" spellcheck="false"></label>`;

export function aiPage(ai, ui) {
  if (!ai) return '';
  const can = ai.can_change;
  return `<p class="m" style="max-width:720px">Add an AI once and your apps can share it. It’s optional: everything else works without one. You pay the company directly, and a local model is free.</p>${can ? '' : '<p>You can change these on the machine itself.</p>'}`
    + (ai.providers.length ? box(ai.providers.map((p) => provider(p, ai, ui)).join('')) : '')
    + (ui.firstAI ? first(ai, ui) : '')
    + (can ? ui.addAI || !ai.providers.length ? add(ui) : '<div><button class="b" data-do="addai">Add another AI</button></div>' : '')
    + (ai.providers.length ? part('What uses it', 'Each one can use a different AI.') + box(ai.features.map((f) => feature(f, ai)).join('')) : '')
    + part('Sound services', 'These two do jobs an AI can’t take over yet, so they have keys of their own.') + box(ai.sound.map((s) => sound(s, can)).join(''))
    + '<p class="m" style="font-size:14px">Keys stay in a private file on this machine and are never shown again. Your apps still use their own keys until they’re updated.</p>';
}

function provider(p, ai, ui) {
  const list = ui.models[p.id];
  const models = (which, label) => `<label style="display:flex;align-items:center;gap:8px;min-width:0"><span class="m" style="font-size:14px">${label}</span><select class="field pick-one" data-model="${esc(p.id)}" data-which="${which}" id="${which}-${esc(p.id)}"${ai.can_change ? '' : ' disabled'}>${options((list?.includes(p[which]) ? list : [p[which], ...(list || [])]).map((m) => [m, m]), p[which])}</select></label>`;
  const text = [p.id === ai.default ? 'Your default' : '', p.key ? 'Key saved' : 'No key needed', p.url && p.id !== 'openai' ? p.url : ''].filter(Boolean).join(' · ');
  const open = /^http:/.test(p.url || '') && !/^http:\/\/(127\.|localhost|\[::1\])/.test(p.url);
  return `<div class="set" id="ai-${esc(p.id)}"><div style="flex:1 1 200px;min-width:0"><p style="font-weight:600">${esc(p.name)}</p><p class="m" style="font-size:14px;overflow-wrap:anywhere">${esc(text)}</p>${open ? '<p style="font-size:14px;color:var(--warn)">Scripts cross the Wi-Fi to it unprotected.</p>' : ''}</div><div class="opts" style="gap:12px;align-items:center">${models('best', 'Best')}${models('fast', 'Fast')}</div>${ai.can_change ? `<div class="opts">${p.id === ai.default ? '' : `<button class="b q" data-do="aidefault" data-id="${esc(p.id)}">Make default</button>`}<button class="b q" data-do="aitest" data-id="${esc(p.id)}">Test</button><button class="b q" data-do="airemove" data-id="${esc(p.id)}">Remove</button></div>` : ''}</div>`;
}

const first = (ai, ui) => `<section class="panel" style="padding:26px;display:flex;flex-direction:column;gap:16px"><h2 style="font-size:21px">${esc(ai.providers.find((p) => p.id === ui.firstAI)?.name)} is ready. What may use it?</h2>${ai.features.map((f) => `<p><span style="font-weight:600">${esc(f.name)}</span> <span class="m">in ${esc(f.app_name)} sends ${esc(lower(f.sends))}.</span></p>`).join('')}<div class="opts"><button class="b p" data-do="aifirst" data-all="true">Use it for everything</button><button class="b" data-do="aifirst" data-all="false">Pick one by one</button></div></section>`;

const lower = (text) => (text ? text[0].toLowerCase() + text.slice(1) : 'nothing it has told us about');

function add(ui) {
  const own = ui.kind === 'local' || ui.kind === 'other';
  const fields = (own ? input('ainame', 'Name', ui.kind === 'local' ? 'Local model' : 'OpenRouter') + input('aiurl', 'Address', ui.kind === 'local' ? 'http://127.0.0.1:11434/v1' : 'https://openrouter.ai/api/v1') : '')
    + input('aikey', own ? 'Key, if it needs one' : 'Your key', '', 'password');
  return `<form class="panel" data-ask="ai" id="add-${ui.kind}" style="padding:26px;display:flex;flex-direction:column;gap:18px;max-width:720px"><h2 style="font-size:21px">Add an AI</h2><div class="seg" style="align-self:flex-start" role="group" aria-label="Which AI">${KINDS.map(([id, name]) => `<button type="button" class="b" data-do="aikind" data-to="${id}" aria-pressed="${ui.kind === id}">${name}</button>`).join('')}</div><p class="m">${WHERE[ui.kind]}</p>${fields}<div class="opts"><button class="b p">${ui.adding ? 'Checking it' : 'Add it'}</button>${ui.addAI ? '<button type="button" class="b q" data-do="addai">Cancel</button>' : ''}</div></form>`;
}

function feature(f, ai) {
  const gone = f.uses && !ai.providers.some((p) => p.id === f.uses);
  const name = ai.providers.find((p) => p.id === ai.default)?.name;
  const list = [['', name ? `Default (${name})` : 'Default (none)'], ...(gone ? [[f.uses, 'One you removed']] : []), ...ai.providers.map((p) => [p.id, p.name])];
  const toggle = f.switch ? `<button class="sw" data-do="feature" data-app="${esc(f.app)}" data-id="${esc(f.feature)}" data-on="${!f.on}" aria-pressed="${f.on}" aria-label="${esc(f.name)}"><span class="track"></span><span class="swt">${f.on ? 'On' : 'Off'}</span></button>` : '';
  return row(esc(f.name), `${esc(f.app_name)}. Sends ${esc(lower(f.sends))}.${f.missing.length ? ` <span style="color:var(--warn)">Needs ${esc(f.missing.join(' and '))}.</span>` : ''}`, `<div class="opts" style="gap:14px;align-items:center"><select class="field pick-one" id="uses-${esc(f.id)}" data-feature="${esc(f.id)}" aria-label="AI for ${esc(f.name)}"${ai.can_change ? '' : ' disabled'}>${options(list, f.uses)}</select>${toggle}</div>`);
}

const USE = { assemblyai: 'An accurate transcript for subtitles. It’s sent the sound of each take and names from the script.', auphonic: 'Cleaner sound. It’s sent the sound.' };
const sound = (s, can) => row(esc(s.name), `${USE[s.id] || ''} ${s.key ? `Key saved${s.region ? `, ${s.region.toUpperCase()} account` : ''}.` : ''}`, !can ? '' : s.key ? `<button class="b q" data-do="soundremove" data-id="${esc(s.id)}">Remove</button>`
  : `<form class="ask" data-ask="sound-${esc(s.id)}"><input class="field" type="password" id="sound-${esc(s.id)}" aria-label="${esc(s.name)} key" placeholder="Key" autocomplete="off">${s.regions ? `<select class="field pick-one" style="height:48px" id="region-${esc(s.id)}" aria-label="Where your ${esc(s.name)} account is">${options([['', 'Region'], ...s.regions.map((r) => [r, r.toUpperCase()])], '')}</select>` : ''}<button class="b">Save</button></form>`);
