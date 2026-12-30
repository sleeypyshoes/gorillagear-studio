// Letting an AI the person already uses, such as Claude, see and run the suite; and the questions it leaves for them.
import { behaveSay } from './behave.js';
import { esc } from './page.js';

// Each AI, and the places it can be used from. The first place is the easiest one.
export const AIS = {
  claude: ['Claude', [['desktop', 'On a computer'], ['web', 'On the web or phone'], ['code', 'Claude Code']]],
  chatgpt: ['ChatGPT', [['desktop', 'On a computer'], ['web', 'On the web']]],
  gemini: ['Gemini', [['desktop', 'Antigravity'], ['web', 'On the web or phone'], ['code', 'Gemini CLI']]],
  local: ['Local AI', [['desktop', 'LM Studio'], ['other', 'Another program']]],
  other: ['Another AI', [['other', 'Another AI']]],
};
const CAN = [['all', 'Do what I ask'], ['do', 'Ask me on screen first'], ['look', 'Only look']];
const OLD = ['record', 'Only record without asking'];      // no longer offered, kept for those who chose it

const row = (title, text, control) => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600;overflow-wrap:anywhere">${title}</p><p class="m" style="font-size:14px">${text}</p></div>${control}</div>`;
const box = (inside) => `<div class="panel" style="padding:7px 0">${inside}</div>`;
const pick = (id, now, extra, off) => `<select class="field pick-one" id="${id}" aria-label="What it may do" ${extra}${off ? ' disabled' : ''}>${(now === 'record' ? [OLD, ...CAN] : CAN).map(([v, name]) => `<option value="${v}"${v === now ? ' selected' : ''}>${name}</option>`).join('')}</select>`;
const sw = (what, on, name) => `<button class="sw" data-do="${what}" data-on="${!on}" aria-pressed="${on}" aria-label="${name}"><span class="track"></span><span class="swt">${on ? 'On' : 'Off'}</span></button>`;
const when = (ts) => new Date(ts).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
const upper = (text) => (text ? text[0].toUpperCase() + text.slice(1) : '');
const line = (text) => `<div class="copyline"><code>${esc(text)}</code><button type="button" class="b" data-do="copytext" data-text="${esc(text)}">Copy</button></div>`;
const steps = (list) => `<ol class="how">${list.map((s) => `<li>${s}</li>`).join('')}</ol>`;

export function connectPage(c, ui) {
  if (!c) return '';
  if (c.error) return `<p>${esc(c.error)}</p>`;
  const some = c.ais.length > 0;
  return `<div style="display:flex;flex-direction:column;gap:4px"><h2 style="font-size:21px">Use the AI you already have</h2><p class="m" style="max-width:720px">Connect Claude, ChatGPT, Gemini or an AI on your own computer. Then ask it, in its own app, to start a project, run a read, check a recording or start a sync. There’s no API key to buy. Projects and scripts it deletes can be put back.</p><p class="m" style="max-width:720px">With “Do what I ask”, asking it is enough: it records, uploads, moves your kit and deletes when you tell it to. Before it clears footage it checks with you in the chat. With “Ask me on screen first”, Studio and the prompter ask you before each of those.</p></div>${c.can_change ? '' : `<p>${esc(c.why)}</p>`}`
    + (some ? box(c.ais.map((a) => row(esc(a.name), a.seen ? `Last used ${when(a.seen)}` : 'Not used yet', `<div class="opts" style="align-items:center">${pick(`can-${esc(a.id)}`, a.can, `data-can="${esc(a.id)}"`, !c.can_change)}${c.can_change ? `<button class="b q" data-do="unconnect" data-id="${esc(a.id)}">Remove</button>` : ''}</div>`)).join('')
      + row('How Claude behaves', behaveSay(c.behave), `<button class="b" data-do="bhhow" aria-label="${c.can_change ? 'Change' : 'See'} how Claude behaves">${c.can_change ? 'Change' : 'See'}</button>`)
      + (c.can_change ? row('Connected AIs', c.on ? 'They can use the suite.' : 'Switched off. None of them can see or do anything.', sw('connector', c.on, 'Connected AIs')) : '')
      + (c.can_change ? row('See through the cameras', c.sees ? 'They can ask for a still picture from each camera, which goes to that AI’s own company.' : 'Switched off. No picture leaves this machine.', sw('sees', c.sees, 'See through the cameras')) : '')
      + (c.can_change && c.premiere !== undefined ? row('Editing in Premiere', c.premiere ? 'They can look at the project open in Premiere Pro. They only ever work on a copy of your timeline.' : 'Switched off. None of them can see Premiere Pro.', sw('premiere', c.premiere, 'Editing in Premiere')) : '')) : '')
    + (ui.newKey ? ready(c, ui) : c.can_change ? (some && !ui.connecting ? '<div><button class="b" data-do="connecting">Connect another</button></div>' : form(some, ui)) : '')
    + (c.did.length ? `<h2 style="font-size:21px;margin-top:10px">What they did lately</h2>${box(c.did.slice(0, 8).map((d) => row(esc(upper(d.what)), `${esc(d.by)}, ${when(d.at)}`, `<span class="m">${esc(d.how)}</span>`)).join(''))}` : '');
}

const seg = (name, what, all, now) => `<div class="seg" style="align-self:flex-start" role="group" aria-label="${name}">${all.map(([id, label]) => `<button type="button" class="b" data-do="${what}" data-to="${id}" aria-pressed="${now === id}">${label}</button>`).join('')}</div>`;

const form = (some, ui) => `<form class="panel" data-ask="connect" style="padding:26px;display:flex;flex-direction:column;gap:18px;max-width:720px"><h2 style="font-size:21px">Connect an AI</h2>${seg('Which AI', 'which', Object.entries(AIS).map(([id, [name]]) => [id, name]), ui.which)}<div class="opts" style="gap:14px"><label style="flex:1 1 220px;display:flex;flex-direction:column;gap:7px"><span style="font-weight:600">What to call it</span><input class="field" id="connect" value="${AIS[ui.which][0]}" maxlength="40" autocomplete="off"></label><label style="display:flex;flex-direction:column;gap:7px"><span style="font-weight:600">What it may do</span>${pick('cando', 'all', '')}</label></div><div class="opts"><button class="b p">Connect</button>${some ? '<button type="button" class="b q" data-do="connecting">Cancel</button>' : ''}</div></form>`;

const small = (text) => `<p class="m" style="font-size:14px">${text}</p>`;
const json = (v) => JSON.stringify(v);

/** The steps for one AI in one place. */
function stepsFor(c, ui, key, elsewhere) {
  const bearer = `Bearer ${key}`, to = `http://127.0.0.1:${c.away_port}`;
  // An AI on the internet comes in by its own door, through a tunnel, and signs in on a page of Studio's.
  const internet = (who, list, more = '') => `<p>${who} comes in from the internet, so this machine needs a secure address. Tailscale can give it one for free.</p>${steps([
    `Open the door for it: ${sw('away', c.away, 'Reach it from the internet')}`,
    `With Tailscale on this machine and Funnel allowed, run these two: ${line(`tailscale funnel --bg --set-path=/studio ${to}/studio`)}${line(`tailscale funnel --bg --set-path=/.well-known ${to}/.well-known`)}`,
    ...list,
    `A page of Studio’s opens. Paste this key there and press Allow: ${line(key)}`])}${small(`Only the connector can be reached that way, and only by someone with a key.${more}`)}`;
  const address = 'Its address is the one Tailscale shows, ending in /studio.';
  return {
    claude: {
      desktop: () => steps([
        '<a class="b" href="/api/connector/GORILLAGEAR-Studio.mcpb" download>Download the extension</a>',
        'In Claude’s desktop app, open Settings, then Extensions. Drag the file in and press Install.',
        `Paste this key when it asks: ${line(key)}`,
        `Check that the address there is this machine’s: ${line(c.address)}`])
        + small('If Claude already has the Studio extension, open its settings and change the key and the address together. A key only works with the machine that made it.') + elsewhere,
      code: () => `<p>Run this once:</p>${line(`claude mcp add --transport http --scope user studio ${c.address} --header "Authorization: ${bearer}"`)}${elsewhere}`,
      web: () => internet('Claude on the web and on your phone', [
        `On claude.ai, open Customize, then Connectors, and add a custom connector. ${address}`,
        'If it asks how to sign in, choose Sign in now, then Register automatically. Then press Connect.',
        'To use it by voice, set each of its tools to Always allow in that connector’s settings. You can’t say yes to those questions by voice.'], ' We haven’t tried Claude’s voice mode with it yet, and some people report that it misses connectors like this one on a phone.'),
    },
    chatgpt: {
      desktop: () => steps([
        `Open the file <b>.codex/config.toml</b> in your home folder, and add this at the end: ${line(`[mcp_servers.studio]\nurl = ${json(c.address)}\nhttp_headers = { Authorization = ${json(bearer)} }`)}`,
        'Restart ChatGPT’s desktop app. Type /mcp in it to see that Studio is there.']) + small('Codex in the terminal and in code editors uses the same file.') + elsewhere,
      web: () => internet('ChatGPT on the web', [
        `On chatgpt.com, open Plugins, press the plus and choose Add custom MCP server. ${address}`,
        'For the sign-in, choose OAuth. If it asks how to register, choose DCR.'], ' OpenAI decides which plans can add one, and on some it can only look.'),
    },
    gemini: {
      desktop: () => `<p>Antigravity is Google’s own app for Gemini on a computer.</p>${steps([
        `Open the file <b>.gemini/config/mcp_config.json</b> in your home folder, and put this in it: ${line(JSON.stringify({ mcpServers: { studio: { serverUrl: c.address, headers: { Authorization: bearer } } } }, null, 2))}`,
        'If there are other servers in the file, add only the “studio” part beside them. Then restart Antigravity.'])}${elsewhere}`,
      web: () => internet('Gemini on the web and on your phone', [
        `On gemini.google.com, open Settings, then Connected Apps, and choose Add a custom app. ${address}`], ' For now Google only allows this in the US, for people of 18 or over with a personal account.'),
      code: () => `<p>Run this once:</p>${line(`gemini mcp add --transport http --scope user --header "Authorization: ${bearer}" studio ${c.address}`)}${small('Gemini CLI needs a paid Gemini API key or a company licence. With an ordinary Google account, use Antigravity.')}${elsewhere}`,
    },
    local: {
      desktop: () => `<p>LM Studio runs an AI on your own computer. Nothing it’s told about your shoots leaves your network.</p>${steps([
        'In LM Studio, load a model that can use tools. It marks them with a hammer.',
        `<a class="b" href="${esc(`lmstudio://add_mcp?name=studio&config=${encodeURIComponent(btoa(json({ url: c.address, headers: { Authorization: bearer } })))}`)}">Add Studio to LM Studio</a>`,
        `If that does nothing, open Program, Install, Edit mcp.json, and put this inside “mcpServers”: ${line(`"studio": ${JSON.stringify({ url: c.address, headers: { Authorization: bearer } }, null, 2)}`)}`])}${small('Small models get muddled more often. Set it to Only look at first if you like.')}${elsewhere}`,
      other: () => `<p>Any program that runs a local AI and takes a remote MCP server can use this address and key.</p>${line(c.address)}<p>Key, sent as Authorization: Bearer</p>${line(key)}${elsewhere}`,
    },
    other: { other: () => `<p>Any AI that takes a remote MCP server with a key can use it.</p>${line(c.address)}<p>Key, sent as Authorization: Bearer</p>${line(key)}${elsewhere}` },
  }[ui.which][ui.how]();
}

function ready(c, ui) {
  const { key, name } = ui.newKey, places = AIS[ui.which][1];
  // the address is the one this page was opened by, so from the machine's own page it is no use to another computer
  const own = /^http:\/\/(127\.|localhost|\[::1\])/.test(c.address);
  const elsewhere = own ? small('This is for an AI on this computer. For one on another computer, open Studio there and connect it from that page.') : '';
  return `<section class="panel" id="connected" style="padding:26px;display:flex;flex-direction:column;gap:18px"><h2 style="font-size:21px">Now tell ${esc(name)} where to find it</h2>${places.length > 1 ? seg('Where you use it', 'how', places, ui.how) : ''}${stepsFor(c, ui, key, elsewhere)}<p class="m">The key is only shown now. If you lose it, remove the connection and make a new one.</p><div class="opts"><button class="b p" data-do="keydone">Done</button></div></section>`;
}

/** What the AIs want a yes for, on this machine and the linked one. */
export function asking(here, other) {
  const all = [...(here.requests || []).map((r) => ({ ...r, on: 'this' })), ...(other?.requests || []).map((r) => ({ ...r, on: 'other', where: other.machine.called || other.machine.name }))];
  return all.map((r) => `<section class="panel asks" id="ask-${esc(r.id)}" role="alert"><div style="flex:1 1 300px;min-width:0"><h2 style="font-size:21px;overflow-wrap:anywhere">${esc(r.by)} wants to ${esc(r.what)}${r.where ? ` on ${esc(r.where)}` : ''}.</h2>${r.note ? `<p class="m">${esc(r.note)}</p>` : ''}</div><div class="opts"><button class="b p" data-do="reply" data-id="${esc(r.id)}" data-on="${r.on}" data-yes="true">Yes, do it</button>${r.always ? `<button class="b" data-do="reply" data-id="${esc(r.id)}" data-on="${r.on}" data-yes="true" data-always="true">Always do what I ask</button>` : ''}<button class="b" data-do="reply" data-id="${esc(r.id)}" data-on="${r.on}" data-yes="false">No</button></div></section>`).join('');
}
