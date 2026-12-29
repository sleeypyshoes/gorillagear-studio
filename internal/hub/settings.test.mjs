// The one Settings, in a real browser: a part's own settings in it, the search, the way back, and a part too old to have any.
// The parts are small stand-ins that say what README.md, "One Settings", asks of one.
//   node internal/hub/settings.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const me = fileURLToPath(import.meta.url);
// a part's page. As a section it keeps what it is told; with ?settings= it is as tall as its settings and says what it has
const part = (id) => `<!DOCTYPE html><title>${id}</title><body style="margin:0"><div id="box"></div><script>
  window.told = []; const tell = (m) => parent.postMessage(m, '*'), box = document.getElementById('box'), only = location.search.includes('settings=');
  addEventListener('message', (e) => { if (e.source !== parent) return; told.push(e.data); const m = e.data;
    if (!only || '${id}' === 'multicam' || m.type !== 'studio' || !m.shown) return;
    box.innerHTML = '<h3>' + m.settings + '</h3>'; box.style.height = m.settings === 'machine' ? '0' : '1500px'; tell({ type: 'studio-settings', height: box.offsetHeight });
    if (m.find) tell({ type: 'studio-settings', at: 1200 }); });
  if (only && '${id}' !== 'multicam') tell({ type: 'studio-settings', has: [{ entry: 'prompter', name: 'Eye-line marker', words: 'where to look' }] });
</script>`;
if (process.argv[2] === 'stand-in') {
  const [, , , id, port, pids] = process.argv;
  writeFileSync(pids, String(process.pid));
  createServer((q, r) => {
    if (q.url === '/api/ping') { r.setHeader('Content-Type', 'application/json'); r.end(JSON.stringify({ suite: 1, id, busy: [] })); return; }
    r.setHeader('Content-Type', 'text/html');
    r.end(part(id));
  }).listen(Number(port), '127.0.0.1');
} else {
  const { chromium } = createRequire(import.meta.url)('playwright');
  const [hub, pictures = join(tmpdir(), 'settings')] = process.argv.slice(2);
  mkdirSync(pictures, { recursive: true });
  const dir = mkdtempSync(join(tmpdir(), 'hub-settings-')), port = 8357, home = `http://127.0.0.1:${port}/`;
  mkdirSync(join(dir, 'apps'));
  const pids = (id) => join(dir, `${id}.pid`);
  const app = (id, at) => writeFileSync(join(dir, 'apps', `${id}.json`), JSON.stringify({ id, name: id, kind: 'app', window: { desktop: true, none: true }, serves: { port: at, page: '/' }, launch: [process.execPath, me, 'stand-in', id, String(at), pids(id)] }));
  app('piprompter', 8358);
  app('multicam', 8359);
  const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
  const browser = await chromium.launch();
  try {
    for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
    for (const [name, width, height] of [['laptop', 1280, 800], ['ipad', 1024, 768], ['ipad-upright', 744, 1133], ['phone', 390, 844], ['pi', 800, 480]]) {
      const page = await (await browser.newContext({ viewport: { width, height } })).newPage(), errors = [], small = name === 'phone';
      page.on('pageerror', (e) => errors.push(e.message));
      const shot = (n) => page.screenshot({ path: join(pictures, `${name}-${n}.png`) });
      const fits = async (what) => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name}: ${what} fits`);
      const menu = async (to) => { const b = page.locator(`.nav [data-to=${to}]`).locator('visible=true'); if (!(await b.count())) await page.locator('[data-do=more]').locator('visible=true').click(); await page.locator(`.nav [data-to=${to}], #more [data-to=${to}]`).locator('visible=true').first().click(); };
      const settingsFrame = (at) => page.frames().find((f) => f.url().includes(`:${at}/`) && f.url().includes('settings='));
      const tall = (h) => page.waitForFunction((x) => [...document.querySelectorAll('#setframes iframe')].some((f) => !f.hidden && f.offsetHeight === x), h);
      await page.goto(home);
      await page.waitForSelector('#showme .sm-card');
      await page.keyboard.press('Escape');

      // on its own it opens at the first entry, and on a phone at the list
      await menu('settings');
      if (small) { assert.equal(await page.locator('.set-body').isVisible(), false); await shot('1-list'); }
      assert.equal(await page.locator('.set-list button').count(), 11, 'eleven entries');
      await page.click('.set-list [data-to=prompter]');
      await tall(1500);
      await page.waitForFunction(() => document.querySelector('#setsay').textContent === '');
      await shot('2-prompter'); await fits('a part’s settings');

      // another entry of the same part is the same frame, told what to show
      const f = settingsFrame(8358);
      await f.evaluate(() => { window.same = true; });
      if (small) await page.click('.set-up');
      await page.click('.set-list [data-to=sound]');
      await f.waitForFunction(() => document.querySelector('h3').textContent === 'sound' && window.same);

      // the search finds what a part said it has, and goes to it
      await page.fill('#find', 'eye-line');
      await page.locator('#setfound button', { hasText: 'Eye-line marker' }).click();
      await f.waitForFunction(() => told.some((m) => m.find === 'Eye-line marker'));
      await page.waitForFunction(() => scrollY > 300);
      await f.waitForFunction(() => told.some((m) => m.type === 'studio-view' && m.top > 0));   // what lies over it can follow
      // and to what a press in the part's own page opened, with nothing looked for
      await page.evaluate(() => scrollTo(0, 0));
      await f.evaluate(() => parent.postMessage({ type: 'studio-settings', at: 1200 }, '*'));
      await page.waitForFunction(() => scrollY > 300);
      assert.equal(await page.inputValue('#find'), '');
      await page.fill('#find', 'zzzz'); await shot('3-nothing-found'); await fits('nothing found'); await page.fill('#find', '');

      // from a part: its own entry, and the way back. The part can ask for one too
      await menu('prompter');
      await page.waitForFunction(() => [...document.querySelectorAll('#frames iframe')].some((x) => !x.hidden));
      const section = await (async () => { for (;;) { const s = page.frames().find((x) => x.url().includes(':8358/') && !x.url().includes('settings=')); if (s) return s; await page.waitForTimeout(50); } })();
      await section.waitForFunction(() => window.told?.some((m) => m.settings === true));
      await section.evaluate(() => parent.postMessage({ type: 'studio-open', settings: 'sound', find: '' }, '*'));
      await page.waitForSelector('.set-body h2:has-text("Sound")');
      await shot('4-from-prompter'); await fits('the way back');
      await page.locator('[data-do=setback]').locator('visible=true').first().click();
      await page.waitForFunction(() => [...document.querySelectorAll('#frames iframe')].some((x) => !x.hidden));

      if (name === 'laptop') { // one too old to answer: said, with the way to where they are
        await menu('settings');
        await page.click('.set-list [data-to=cameras]');
        await page.getByText('Cameras needs an update before its settings can show here.').waitFor({ timeout: 20000 });
        await shot('5-old');
        await page.locator('.part-say').getByRole('button', { name: 'Open Cameras' }).click();
        await page.waitForFunction(() => [...document.querySelectorAll('#frames iframe')].some((x) => !x.hidden && x.src.includes(':8359/')));
      }
      assert.deepEqual(errors, []);
      await page.context().close();
      console.log('ok  ', name);
    }
  } finally {
    await browser.close();
    service.kill();
    for (const id of ['piprompter', 'multicam']) try { process.kill(Number(readFileSync(pids(id), 'utf8'))); } catch { /* it never started */ }
    rmSync(dir, { recursive: true, force: true });
  }
}
