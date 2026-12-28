// The go-between that Claude's app runs: it passes messages on, and says when an update of Studio has brought other tools.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import http from 'node:http';
import { fileURLToPath } from 'node:url';

let version = '1.0.0', asked = [];
const studio = http.createServer((req, res) => {
  if (req.url === '/api/ping') return res.end(JSON.stringify({ version }));
  let body = '';
  req.on('data', (d) => { body += d; }).on('end', () => {
    const m = JSON.parse(body);
    asked.push([m.method, req.headers.authorization]);
    res.end(JSON.stringify({ jsonrpc: '2.0', id: m.id, result: m.method === 'initialize' ? { capabilities: { tools: {} } } : { tools: [] } }));
  });
});
await new Promise((ok) => studio.listen(0, '127.0.0.1', ok));
const child = spawn(process.execPath, [fileURLToPath(new URL('./extension/server.js', import.meta.url))],
  { env: { ...process.env, STUDIO_ADDRESS: `http://127.0.0.1:${studio.address().port}/mcp`, STUDIO_KEY: 'k', STUDIO_LOOKS: '50' } });
const said = [];
let rest = '';
child.stdout.on('data', (d) => { const lines = (rest + d).split('\n'); rest = lines.pop(); said.push(...lines.map((l) => JSON.parse(l))); });
const tell = (m) => child.stdin.write(JSON.stringify({ jsonrpc: '2.0', ...m }) + '\n');
const until = async (what, why) => { for (let i = 0; i < 100; i++) { if (what()) return; await new Promise((ok) => setTimeout(ok, 30)); } assert.fail(why); };

tell({ id: 1, method: 'initialize', params: {} });
await until(() => said.length === 1, 'no answer');
assert.equal(said[0].result.capabilities.tools.listChanged, true);
tell({ id: 2, method: 'tools/list' });
await until(() => said.length === 2, 'no list');
assert.deepEqual(asked, [['initialize', 'Bearer k'], ['tools/list', 'Bearer k']]);
await new Promise((ok) => setTimeout(ok, 300));
assert.equal(said.length, 2, 'the same Studio is no news');
version = '1.1.0';
await until(() => said.length === 3, 'an update is not told');
assert.deepEqual(said[2], { jsonrpc: '2.0', method: 'notifications/tools/list_changed' });
await new Promise((ok) => setTimeout(ok, 300));
assert.equal(said.length, 3, 'told once');
const gone = new Promise((ok) => child.on('exit', ok));
child.stdin.end();
assert.equal(await gone, 0, 'it leaves when the app does');
studio.close();
console.log('ok');
