// Runs inside Claude's desktop app and passes each message on to GORILLAGEAR Studio's hub.
// It knows nothing about the suite itself: the hub says what there is and answers every message.
'use strict';
const http = require('node:http');
const readline = require('node:readline');

const key = process.env.STUDIO_KEY || '';
const META = 'io.modelcontextprotocol/protocolVersion';
const send = (m) => process.stdout.write(JSON.stringify(m) + '\n');

let address;
try {
  address = new URL(process.env.STUDIO_ADDRESS);
  if (address.protocol !== 'http:') throw new Error('not http');
} catch { console.error('The address of Studio is missing or wrong.'); process.exit(1); }

function pass(m) {
  const body = Buffer.from(JSON.stringify(m));
  const headers = { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: `Bearer ${key}`, 'Content-Length': body.length };
  const version = m.params?._meta?.[META];
  if (version) {
    headers['MCP-Protocol-Version'] = version;
    headers['Mcp-Method'] = m.method;
    if (m.params.name) headers['Mcp-Name'] = `=?base64?${Buffer.from(String(m.params.name)).toString('base64')}?=`;
  }
  return new Promise((resolve, reject) => {
    const req = http.request(address, { method: 'POST', headers, timeout: 130000 }, (res) => {
      const parts = [];
      res.on('data', (d) => parts.push(d));
      res.on('error', reject);
      res.on('end', () => resolve(Buffer.concat(parts).toString()));
    });
    req.on('timeout', () => req.destroy(new Error('took too long')));
    req.on('error', reject);
    req.end(body);
  });
}

// Claude's app has its list of tools from when it was opened, and an update of Studio brings new ones. Studio's version is
// looked at now and then, and the app is told when it is another. Whether it then asks again is up to the app.
const LOOKS = Number(process.env.STUDIO_LOOKS) || 60000;
let version = '', looking = null;
function look() {
  const req = http.get(new URL('/api/ping', address), { timeout: 5000 }, (res) => {
    const parts = [];
    res.on('data', (d) => parts.push(d));
    res.on('error', () => {});
    res.on('end', () => {
      let now = '';
      try { now = String(JSON.parse(Buffer.concat(parts).toString()).version || ''); } catch { return; }
      if (version && now && now !== version) send({ jsonrpc: '2.0', method: 'notifications/tools/list_changed' });
      version = now || version;
    });
  });
  req.on('timeout', () => req.destroy());
  req.on('error', () => {}); // closed, perhaps for the update
}

async function handle(line) {
  let m;
  try { m = JSON.parse(line); } catch { return; }
  if (!m || typeof m !== 'object') return;
  const wants = m.id !== undefined && m.id !== null;
  let why = 'Studio isn’t answering. Is it open, and is the machine on?';
  try {
    const text = await pass(m);
    if (!wants) return;
    const said = JSON.parse(text);
    if (said.jsonrpc) {
      const can = m.method === 'initialize' && said.result?.capabilities;
      if (can?.tools) {
        can.tools.listChanged = true;
        if (!looking) { look(); looking = setInterval(look, LOOKS); }
      }
      send(said);
      return;
    }
    why = said.error || why; // the hub's own words, such as a key that was removed
  } catch (e) { console.error(e.message); }
  if (wants) send({ jsonrpc: '2.0', id: m.id, error: { code: -32000, message: why } });
}

let open = 0, ended = false;
const leave = () => { if (ended && !open) process.exit(0); };
readline.createInterface({ input: process.stdin })
  .on('line', (line) => { open++; handle(line).finally(() => { open--; leave(); }); })
  .on('close', () => { ended = true; leave(); });
