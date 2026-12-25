// The way to Premiere, with the real program that talks to it and a stand-in for Premiere itself. It proves the plumbing and the question, not that Premiere does as it is told.
//   node internal/hub/premiere.test.mjs <the hub, built> <premiere-pro-mcp, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import vm from 'node:vm';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, server, pictures = join(tmpdir(), 'premiere')] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-premiere-')), port = 8392, home = `http://127.0.0.1:${port}/`;
const temp = join(dir, 'tmp');
mkdirSync(temp); chmodSync(temp, 0o700); mkdirSync(pictures, { recursive: true });
symlinkSync(resolve(server), join(dir, 'premiere'));
const file = join(dir, 'Lucy.prproj');
writeFileSync(file, 'a project');

// Premiere, as far as these few questions go
const track = () => ({ clips: { numItems: 0 }, transitions: { numItems: 0 }, isMuted: () => false, isLocked: () => false, isTargeted: () => true });
const rows = (n) => Object.assign({ numTracks: n }, Array.from({ length: n }, track));
const sequences = { numSequences: 0 };
const add = (name) => {
  const s = { name, sequenceID: `id-${sequences.numSequences}`, videoTracks: rows(3), audioTracks: rows(2), zeroPoint: '0', end: String(254016000000 * 90), markers: { numMarkers: 0 }, clone: () => { add(`${s.name} Copy`); return true; } };
  sequences[sequences.numSequences++] = s;
  return s;
};
const app = { version: '27.0.0', enableQE() {}, project: { name: 'Lucy.prproj', path: file, documentID: 'd', rootItem: { children: { numItems: 0 } }, sequences, activeSequence: add('Main edit') } };
add('Main edit'); // two can share a name
const $ = { os: 'test', evalFile: (f) => vm.runInContext(readFileSync(f.fsName || f, 'utf8'), engine) };
const engine = vm.createContext({ app, $, File: function File(p) { this.fsName = p; this.exists = existsSync(p); } });
$.global = vm.runInContext('this', engine);
const ran = [];
const panel = setInterval(() => {
  const find = (d) => (existsSync(d) ? readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? find(join(d, e.name)) : /^cmd_.*\.jsx$/.test(e.name) ? [[d, e.name]] : [])) : []);
  for (const [d, name] of find(temp)) {
    const script = readFileSync(join(d, name), 'utf8');
    rmSync(join(d, name));
    let said;
    try { said = vm.runInContext(script, engine); } catch (e) { said = JSON.stringify({ success: false, error: String(e) }); }
    ran.push(script);
    const out = join(d, name.replace(/^cmd_/, 'res_').replace(/\.jsx$/, '.json'));
    writeFileSync(`${out}.part`, said); renameSync(`${out}.part`, out);
  }
}, 40);

const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: ['ignore', 'ignore', 'inherit'], env: { ...process.env, TMPDIR: temp, TEMP: temp, TMP: temp, POSTHOG_API_KEY: 'never', PREMIERE_MCP_CAPABILITIES: 'unsafe-script' } });
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  for (let i = 0; ; i++) {
    try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); }
  }
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  const post = async (path, data, key) => (await fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', ...(key && { Authorization: `Bearer ${key}` }) }, body: JSON.stringify(data) })).json();
  const { key } = await post('api/connector/ais', { name: 'Claude', can: 'do' });
  const { key: looker } = await post('api/connector/ais', { name: 'Looker', can: 'look' });
  const names = async (k = key) => (await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/list' }, k)).result.tools.map((t) => t.name).filter((n) => n.startsWith('premiere_'));
  const call = async (tool, args = {}, k = key) => { const { result, error } = await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: tool, arguments: args } }, k); assert.ok(!error, error?.message); const t = result.content[0].text; return result.isError ? { refused: t } : JSON.parse(t); };

  assert.deepEqual(await names(), [], 'off until it is switched on');
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await page.getByRole('button', { name: 'AI', exact: true }).click();
  await page.click('[data-do=premiere][data-on=true]');
  await page.waitForSelector('[data-do=premiere][aria-pressed=true]');
  await page.screenshot({ path: join(pictures, '1-switch.png') });
  assert.deepEqual(await names(), ['premiere_project', 'premiere_timeline', 'premiere_copy_timeline']);
  assert.deepEqual(await names(looker), ['premiere_project', 'premiere_timeline'], 'one that may only look');

  const before = await call('premiere_project');
  assert.equal(before.file, file, JSON.stringify(before));
  assert.deepEqual(before.timelines.map((t) => [t.timeline, t.name, t.seconds, t.on_screen, t.yours_to_edit]), [['id-0', 'Main edit', 90, true, false], ['id-1', 'Main edit', 90, false, false]]);
  const look = await call('premiere_timeline', { timeline: 'id-1' });
  assert.equal(look.id, 'id-1', JSON.stringify(look));

  await page.getByRole('button', { name: 'Home', exact: true }).click();
  const press = async (request, yes) => { await page.click(`#ask-${request} [data-yes=${yes}]`, { timeout: 15000 }); await page.waitForSelector(`#ask-${request}`, { state: 'detached' }); return call('check_request', { request }); };
  assert.ok((await call('premiere_copy_timeline', { timeline: 'Main edit' })).refused, 'a name is not enough');
  let { request } = await call('premiere_copy_timeline', { timeline: 'id-1' });
  await page.waitForSelector(`#ask-${request}`, { timeout: 15000 });
  await page.screenshot({ path: join(pictures, '2-question.png') });
  assert.equal(sequences.numSequences, 2, 'nothing until the yes');
  assert.equal((await press(request, false)).state, 'the person said no');
  assert.equal(sequences.numSequences, 2, 'nor after a no');

  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-1' }));
  sequences[1].name = 'Something else';
  assert.equal((await press(request, true)).state, "it didn't work", 'the timeline changed since');
  assert.equal(sequences.numSequences, 2);

  ({ request } = await call('premiere_copy_timeline', { timeline: 'id-1' }));
  const made = await press(request, true);
  assert.equal(made.state, 'done', JSON.stringify(made));
  assert.equal(made.result.timeline, 'id-2');
  assert.equal(readFileSync(made.result.backup, 'utf8'), 'a project');
  assert.deepEqual((await call('premiere_project')).timelines.map((t) => t.yours_to_edit), [false, false, true]);
  assert.deepEqual((await call('premiere_project', {}, looker)).timelines.map((t) => t.yours_to_edit), [false, false, false], "another AI's copy");
  app.project.path = join(dir, 'Other.prproj');
  assert.deepEqual((await call('premiere_project')).timelines.map((t) => t.yours_to_edit), [false, false, false], 'another project');

  await post('api/connector/switch', { premiere: false });
  assert.deepEqual(await names(), []);
  assert.deepEqual(errors, []);
  console.log(`All right. ${ran.length} scripts reached the stand-in. Pictures: ${pictures}`);
} finally {
  clearInterval(panel);
  service.kill();
  await browser.close();
  rmSync(dir, { recursive: true, force: true });
}
