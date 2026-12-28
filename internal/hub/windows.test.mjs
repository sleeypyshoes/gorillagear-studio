// Which window an AI turns to a page: one that is open is used, also in a browser, and another opens only if there is none.
//   node internal/hub/windows.test.mjs <the hub, built>
// Linux, with Xvfb: Studio's own window opens on a screen nobody sees.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-windows-')), home = 'http://127.0.0.1:8098/', bin = join(dir, 'bin'), opened = join(dir, 'opened');
mkdirSync(bin);
writeFileSync(join(bin, 'chromium'), `#!/bin/sh\necho "$@" >> '${opened}'\nexec '${chromium.executablePath()}' --no-sandbox "$@"\n`);
chmodSync(join(bin, 'chromium'), 0o755);
const count = () => existsSync(opened) ? readFileSync(opened, 'utf8').trim().split('\n').length : 0;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const screen = spawn('Xvfb', [':97', '-screen', '0', '1280x800x24'], { stdio: 'ignore' });
await sleep(1000);
const service = spawn(hub, ['--service', '--port', '8098', '--dir', dir], { stdio: 'ignore', env: { ...process.env, DISPLAY: ':97', HOME: dir, PATH: `${bin}:${process.env.PATH}` } });
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 80) throw e; await sleep(100); } }
  const post = async (path, data, key) => (await fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', ...key && { Authorization: `Bearer ${key}` } }, body: JSON.stringify(data) })).json();
  const { key } = await post('api/connector/ais', { name: 'An AI', can: 'all' });
  const open = async (args) => JSON.parse((await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'open_page', arguments: args } }, key)).result.content[0].text);
  const hide = (page, hidden) => page.evaluate((h) => { Object.defineProperty(document, 'hidden', { value: h, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); }, hidden);

  const page = await browser.newPage();
  page.on('pageerror', (e) => { throw e; });
  await page.goto(home);
  await page.keyboard.press('Escape');
  await page.waitForSelector('.nav [data-to=podcast]');
  await sleep(2500);

  let said = await open({ page: 'podcast' });
  assert.ok(said.showing && /open already/.test(said.window), JSON.stringify(said));
  assert.equal(count(), 0, 'a browser that has Studio open is used');

  await hide(page, true);
  await sleep(500);
  said = await open({ page: 'projects' });
  assert.ok(!said.showing && /in a browser/.test(said.window), JSON.stringify(said));
  assert.equal(count(), 0, 'also from another tab');
  await sleep(16000); // longer than a window that is in view may take
  await hide(page, false);
  await page.waitForSelector('#projects', { timeout: 5000 });

  await page.goto('about:blank');
  await sleep(500);
  said = await open({ page: 'settings' });
  assert.ok(said.showing && said.window === 'new', JSON.stringify(said));
  assert.equal(count(), 1, 'with none open, one opens');
  said = await open({ page: 'projects' });
  assert.ok(said.showing && /open already/.test(said.window), JSON.stringify(said));
  assert.equal(count(), 1, 'and that one is used from then on');
  console.log('ok');
} finally {
  await browser.close();
  service.kill();
  spawn('pkill', ['-f', join(dir, 'windows')]);
  await sleep(1000);
  screen.kill();
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
}
