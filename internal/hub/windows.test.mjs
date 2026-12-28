// Which window an AI turns to a page: one that is open is used, also in a browser, and another opens only if there is none.
//   node internal/hub/windows.test.mjs <the hub, built>
// Its web links open in the person's own browser, and so do those of the parts in it, if their in-studio.js is given:
//   node internal/hub/windows.test.mjs <the hub, built> ../PiPrompter/src/autocue/static/in-studio.js
// Linux, with Xvfb: Studio's own window opens on a screen nobody sees.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, inStudio] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-windows-')), home = 'http://127.0.0.1:8098/', bin = join(dir, 'bin'), opened = join(dir, 'opened');
mkdirSync(bin);
writeFileSync(join(bin, 'chromium'), `#!/bin/sh\necho "$@" >> '${opened}'\nexec '${chromium.executablePath()}' --no-sandbox "$@"\n`);
chmodSync(join(bin, 'chromium'), 0o755);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const links = join(dir, 'links');
writeFileSync(join(bin, 'xdg-open'), `#!/bin/sh\necho "$1" >> '${links}'\n`, { mode: 0o755 });
const linked = async (n) => { for (let i = 0; i < 50; i++) { const all = existsSync(links) ? readFileSync(links, 'utf8').trim().split('\n') : []; if (all.length >= n) return all; await sleep(100); } throw new Error('no link opened'); };
// Multicam, as far as this goes: a program that Studio starts, whose page has links
writeFileSync(join(dir, 'part.mjs'), `import { createServer } from 'node:http'; import { readFileSync } from 'node:fs';
createServer((q, r) => { if (q.url === '/api/ping') { r.setHeader('Content-Type', 'application/json'); r.end('{"suite":1,"id":"multicam","busy":[]}'); return; }
r.setHeader('Content-Type', 'text/html'); r.end('<title>Multicam</title><script>' + readFileSync(process.argv[2]) + '</script><a id="a" target="_blank" href="https://example.com/a">A</a><button id="b" onclick="window.open(\\'https://example.com/b\\', \\'_blank\\')">B</button>'); }).listen(8099, '127.0.0.1');`);
mkdirSync(join(dir, 'apps'));
writeFileSync(join(dir, 'none.js'), '');
writeFileSync(join(dir, 'apps', 'multicam.json'), JSON.stringify({ id: 'multicam', name: 'Multicam', kind: 'app', window: { desktop: true, none: true }, serves: { port: 8099, page: '/' }, launch: [process.execPath, join(dir, 'part.mjs'), inStudio || join(dir, 'none.js')] }));
const count = () => existsSync(opened) ? readFileSync(opened, 'utf8').trim().split('\n').length : 0;
const screen = spawn('Xvfb', [':97', '-screen', '0', '1280x800x24'], { stdio: 'ignore' });
await sleep(1000);
const service = spawn(hub, ['--service', '--port', '8098', '--dir', dir], { stdio: 'ignore', env: { ...process.env, DISPLAY: ':97', HOME: dir, PATH: `${bin}:${process.env.PATH}` } });
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 80) throw e; await sleep(100); } }
  const post = async (path, data, key) => (await fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', ...key && { Authorization: `Bearer ${key}` } }, body: JSON.stringify(data) })).json();
  const { key } = await post('api/connector/ais', { name: 'An AI', can: 'all' });
  const use = async (name, args) => JSON.parse((await post('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }, key)).result.content[0].text);
  const open = (args) => use('open_page', args);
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

  // An app that isn't running yet: its page in the window that is open, and no window more
  said = await use('open_app', { app: 'multicam' });
  assert.ok(/open already/.test(said.window) && said.page === 'cameras', JSON.stringify(said));
  for (let i = 0; !said.showing && i < 5; i++) said = await open({ page: 'cameras' });
  assert.ok(said.showing, JSON.stringify(said));
  assert.equal(count(), 1, 'the prompter, the cameras and Sync have no window of their own');

  // Links, from Studio's own window
  const mine = await browser.newPage();
  mine.on('pageerror', (e) => { throw e; });
  const more = [];
  mine.context().on('page', (p) => more.push(p.url()));
  await mine.goto(`${home}?own=1`);
  await sleep(1000);
  await mine.keyboard.press('Escape');
  await open({ page: 'settings', settings: 'machine' });
  await mine.click('a[href="https://github.com/sleeypyshoes/gorillagear-studio"]');
  assert.deepEqual(await linked(1), ['https://github.com/sleeypyshoes/gorillagear-studio']);
  if (inStudio) {
    await open({ page: 'cameras' });
    const part = mine.frameLocator('#frames iframe');
    await part.locator('#a').click();
    await linked(2);
    await part.locator('#b').click();
    assert.deepEqual((await linked(3)).slice(1), ['https://example.com/a', 'https://example.com/b']);
  }
  assert.deepEqual(more, [], 'none opened beside it');
  // and a browser's page opens them as it always does
  await page.goto(home);
  await open({ page: 'settings', settings: 'machine' });
  const [beside] = await Promise.all([page.context().waitForEvent('page'), page.click('a[href="https://github.com/sleeypyshoes/gorillagear-studio"]')]);
  assert.ok(beside);
  assert.equal((await linked(1)).length, inStudio ? 3 : 1);
  console.log('ok');
} finally {
  await browser.close();
  service.kill();
  spawn('pkill', ['-f', join(dir, 'windows')]);
  spawn('pkill', ['-f', join(dir, 'part.mjs')]);
  await sleep(1000);
  screen.kill();
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
}
