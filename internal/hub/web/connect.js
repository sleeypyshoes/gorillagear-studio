// Letting an AI the person already uses, such as Claude, see and run the suite; and the questions it leaves for them.
import { esc } from './page.js';

const HOW = [['desktop', 'Claude on a computer'], ['web', 'Claude on the web or phone'], ['code', 'Claude Code'], ['other', 'Another AI']];
const CAN = [['do', 'Look and do things'], ['look', 'Only look']];

const row = (title, text, control) => `<div class="set"><div style="flex:1 1 260px;min-width:0"><p style="font-weight:600;overflow-wrap:anywhere">${title}</p><p class="m" style="font-size:14px">${text}</p></div>${control}</div>`;
const box = (inside) => `<div class="panel" style="padding:7px 0">${inside}</div>`;
const pick = (id, now, extra, off) => `<select class="field pick-one" id="${id}" aria-label="What it may do" ${extra}${off ? ' disabled' : ''}>${CAN.map(([v, name]) => `<option value="${v}"${v === now ? ' selected' : ''}>${name}</option>`).join('')}</select>`;
const sw = (what, on, name) => `<button class="sw" data-do="${what}" data-on="${!on}" aria-pressed="${on}" aria-label="${name}"><span class="track"></span><span class="swt">${on ? 'On' : 'Off'}</span></button>`;
const when = (ts) => new Date(ts).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
const upper = (text) => (text ? text[0].toUpperCase() + text.slice(1) : '');
const line = (text) => `<div class="copyline"><code>${esc(text)}</code><button type="button" class="b" data-do="copytext" data-text="${esc(text)}">Copy</button></div>`;
const steps = (list) => `<ol class="how">${list.map((s) => `<li>${s}</li>`).join('')}</ol>`;

export function connectPage(c, ui) {
  if (!c) return '';
  if (c.error) return `<p>${esc(c.error)}</p>`;
  const some = c.ais.length > 0;
  return `<div style="display:flex;flex-direction:column;gap:4px"><h2 style="font-size:21px">Use the AI you already have</h2><p class="m" style="max-width:720px">Connect Claude, then ask it in its own app to check a shoot, add a script or start a sync. It uses your own Claude account, so there’s no API key to buy. Before it records or uploads anything, it asks you here. It can’t delete anything.</p></div>${c.can_change ? '' : `<p>${esc(c.why)}</p>`}`
    + (some ? box(c.ais.map((a) => row(esc(a.name), a.seen ? `Last used ${when(a.seen)}` : 'Not used yet', `<div class="opts" style="align-items:center">${pick(`can-${esc(a.id)}`, a.can, `data-can="${esc(a.id)}"`, !c.can_change)}${c.can_change ? `<button class="b q" data-do="unconnect" data-id="${esc(a.id)}">Remove</button>` : ''}</div>`)).join('')
      + (c.can_change ? row('Connected AIs', c.on ? 'They can use the suite.' : 'Switched off. None of them can see or do anything.', sw('connector', c.on, 'Connected AIs')) : '')
      + (c.can_change && c.premiere !== undefined ? row('Editing in Premiere', c.premiere ? 'They can look at the project open in Premiere Pro. They ask you before working, and only on a copy of your timeline.' : 'Switched off. None of them can see Premiere Pro.', sw('premiere', c.premiere, 'Editing in Premiere')) : '')) : '')
    + (ui.newKey ? ready(c, ui) : c.can_change ? (some && !ui.connecting ? '<div><button class="b" data-do="connecting">Connect another</button></div>' : form(some)) : '')
    + (c.did.length ? `<h2 style="font-size:21px;margin-top:10px">What they did lately</h2>${box(c.did.slice(0, 8).map((d) => row(esc(upper(d.what)), `${esc(d.by)}, ${when(d.at)}`, `<span class="m">${esc(d.how)}</span>`)).join(''))}` : '');
}

const form = (some) => `<form class="panel" data-ask="connect" style="padding:26px;display:flex;flex-direction:column;gap:18px;max-width:720px"><h2 style="font-size:21px">Connect an AI</h2><div class="opts" style="gap:14px"><label style="flex:1 1 220px;display:flex;flex-direction:column;gap:7px"><span style="font-weight:600">What to call it</span><input class="field" id="connect" value="Claude" maxlength="40" autocomplete="off"></label><label style="display:flex;flex-direction:column;gap:7px"><span style="font-weight:600">What it may do</span>${pick('cando', 'do', '')}</label></div><div class="opts"><button class="b p">Connect</button>${some ? '<button type="button" class="b q" data-do="connecting">Cancel</button>' : ''}</div></form>`;

function ready(c, ui) {
  const { key, name } = ui.newKey;
  // the address is the one this page was opened by, so from the machine's own page it is no use to another computer
  const own = /^http:\/\/(127\.|localhost|\[::1\])/.test(c.address);
  const elsewhere = own ? '<p class="m" style="font-size:14px">This is for an AI on this computer. For one on another computer, open Studio there and connect it from that page.</p>' : '';
  const how = {
    desktop: steps([
      '<a class="b" href="/api/connector/GORILLAGEAR-Studio.mcpb" download>Download the extension</a>',
      'In Claude’s desktop app, open Settings, then Desktop app, then Manage beside Extensions. Drag the file in and press Install.',
      `Paste this key when it asks: ${line(key)}`]) + elsewhere,
    code: `<p>Run this once${own ? '' : ', on a computer on the same network'}:</p>${line(`claude mcp add --transport http --scope user studio ${c.address} --header "Authorization: Bearer ${key}"`)}${elsewhere}`,
    web: `<p>Claude on the web and on your phone comes in from the internet, so this machine needs a secure address. Tailscale can give it one for free.</p>${steps([
      `Open the door for it: ${sw('away', c.away, 'Reach it from the internet')}`,
      `With Tailscale on this machine and Funnel allowed, run: ${line(`tailscale funnel --bg --set-path=/studio http://127.0.0.1:${c.away_port}/mcp`)}`,
      'On claude.ai, open Customize, then Connectors, and add a custom connector. Its address is the one Tailscale shows, ending in /studio.',
      `For the sign-in, choose API key, sent as Authorization: Bearer, and paste: ${line(key)}`])}<p class="m" style="font-size:14px">Only the connector can be reached that way, and only with this key.</p>`,
    other: `<p>Any AI that takes a remote MCP server with a key can use it.</p>${line(c.address)}<p>Key, sent as Authorization: Bearer</p>${line(key)}<p class="m" style="font-size:14px">ChatGPT’s own site and app can’t yet: they need a kind of sign-in Studio doesn’t have.</p>${elsewhere}`,
  }[ui.how];
  return `<section class="panel" id="connected" style="padding:26px;display:flex;flex-direction:column;gap:18px"><h2 style="font-size:21px">Now tell ${esc(name)} where to find it</h2><div class="seg" style="align-self:flex-start" role="group" aria-label="Where you use it">${HOW.map(([id, label]) => `<button class="b" data-do="how" data-to="${id}" aria-pressed="${ui.how === id}">${label}</button>`).join('')}</div>${how}<p class="m">The key is only shown now. If you lose it, remove the connection and make a new one.</p><div class="opts"><button class="b p" data-do="keydone">Done</button></div></section>`;
}

/** What the AIs want a yes for, on this machine and the linked one. */
export function asking(here, other) {
  const all = [...(here.requests || []).map((r) => ({ ...r, on: 'this' })), ...(other?.requests || []).map((r) => ({ ...r, on: 'other', where: other.machine.name }))];
  return all.map((r) => `<section class="panel asks" id="ask-${esc(r.id)}" role="alert"><div style="flex:1 1 300px;min-width:0"><h2 style="font-size:21px;overflow-wrap:anywhere">${esc(r.by)} wants to ${esc(r.what)}${r.where ? ` on ${esc(r.where)}` : ''}.</h2>${r.note ? `<p class="m">${esc(r.note)}</p>` : ''}</div><div class="opts"><button class="b p" data-do="reply" data-id="${esc(r.id)}" data-on="${r.on}" data-yes="true">Yes, do it</button><button class="b" data-do="reply" data-id="${esc(r.id)}" data-on="${r.on}" data-yes="false">No</button></div></section>`).join('');
}
