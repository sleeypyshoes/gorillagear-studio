// Alt+Enter is full screen on every page of Studio, in a real browser: on its own pages, in a part shown in a frame, on the call screen and
// in the 3D room. It presses nothing else on the way.
//   node internal/hub/alt-enter.test.mjs <the hub, built>
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const me = fileURLToPath(import.meta.url);
if (process.argv[2] === 'stand-in') { // a part, whose page hands the keys on as in-studio.js does
  const [, , , id, port, pids] = process.argv;
  writeFileSync(pids, String(process.pid));
  createServer((q, r) => {
    if (q.url === '/api/ping') { r.setHeader('Content-Type', 'application/json'); r.end(JSON.stringify({ suite: 1, id, busy: [] })); return; }
    r.setHeader('Content-Type', 'text/html');
    r.end(`<input id="kept"><script>addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.altKey) { e.preventDefault(); parent.postMessage({ type: 'studio-full' }, '*'); } }, true);</script>`);
  }).listen(Number(port), '127.0.0.1');
} else {
  const { chromium } = createRequire(import.meta.url)('playwright');
  const dir = mkdtempSync(join(tmpdir(), 'hub-alt-enter-')), home = 'http://127.0.0.1:8387/', pids = join(dir, 'pid');
  mkdirSync(join(dir, 'apps'));
  writeFileSync(join(dir, 'apps', 'piprompter.json'), JSON.stringify({ id: 'piprompter', name: 'piprompter', kind: 'app', window: { desktop: true, none: true }, serves: { port: 8388, page: '/' }, launch: [process.execPath, me, 'stand-in', 'piprompter', '8388', pids] }));
  const service = spawn(process.argv[2], ['--service', '--port', '8387', '--dir', dir], { stdio: 'ignore' });
  const browser = await chromium.launch({ args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  try {
    const page = await browser.newPage({ viewport: { width: 1500, height: 850 } }), errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    for (let i = 0; ; i++) { try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
    const full = (on, what) => page.waitForFunction((x) => !!document.fullscreenElement === x, on, { timeout: 5000 }).catch(() => assert.fail(what));
    const whole = () => page.evaluate(() => document.fullscreenElement === document.documentElement);
    const inAndOut = async (where) => {
      await page.keyboard.press('Alt+Enter');
      await full(true, `${where}: in`);
      assert.ok(await whole(), `${where}: the whole page, not one part of it`);
      await page.keyboard.press('Alt+Enter');
      await full(false, `${where}: out`);
    };
    await page.waitForSelector('#showme .sm-card');
    await page.keyboard.press('Escape');
    await inAndOut('Home');

    await page.focus('.rail [data-to=settings]');
    await inAndOut('with a button chosen');
    assert.ok(await page.getByText('Where are your shoots?').isVisible(), 'the button is not pressed');
    await page.keyboard.press('Control+Alt+Enter');
    await page.keyboard.press('Shift+Alt+Enter');
    await page.waitForTimeout(300);
    assert.equal(await page.evaluate(() => !!document.fullscreenElement), false, 'only those two keys');

    await page.click('.rail [data-to=prompter]');
    const box = page.frameLocator('#frames iframe').locator('#kept');
    await box.click();
    await box.fill('two words');
    await inAndOut('typing in a part');
    assert.equal(await box.inputValue(), 'two words');

    await page.goto(`${home}interview.html`);
    await page.waitForTimeout(500);
    await inAndOut('the call screen');
    await page.goto(`${home}room/`);
    await page.waitForSelector('#set-save', { state: 'attached' });
    await page.waitForTimeout(1500);
    await inAndOut('the 3D room');
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    service.kill();
    try { process.kill(Number(readFileSync(pids, 'utf8'))); } catch { /* it never started */ }
    rmSync(dir, { recursive: true, force: true });
  }
}
