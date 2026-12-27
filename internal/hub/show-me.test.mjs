// Show me how in a real browser: the offer, every step at four sizes, and that the practice never calls the hub.
//   node internal/hub/show-me.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'show-me')] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-show-me-')), port = 8390, home = `http://127.0.0.1:${port}/`;
mkdirSync(pictures, { recursive: true });
const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
const kept = () => readdirSync(dir, { recursive: true }).map((f) => join(dir, f)).filter((f) => statSync(f).isFile() && !/running/.test(f)).sort().map((f) => [f, readFileSync(f, 'utf8')]);
const browser = await chromium.launch();

async function practise(name, width, height, touch) {
  const page = await browser.newPage({ viewport: { width, height }, hasTouch: touch, isMobile: touch && width < 600 });
  const errors = [], calls = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  const shot = (n) => page.screenshot({ path: join(pictures, `${name}-${n}.png`) });
  await page.goto(home);
  await page.waitForSelector('#showme .sm-card');
  await page.waitForTimeout(200);
  await shot('0-welcome');
  assert.equal(await page.evaluate(() => document.activeElement.dataset.do), 'showme', 'the keyboard starts on the main button');
  await page.keyboard.press('Escape');
  await page.waitForSelector('#showme', { state: 'detached' });
  await page.reload();
  await page.waitForSelector('.sm-open');
  await page.waitForTimeout(400);
  assert.equal(await page.locator('#showme').count(), 0, 'offered once');
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the button fits');
  await shot('1-button');
  await page.click('.sm-open');
  await page.waitForSelector('#coach');
  page.on('request', (r) => { if (/\/api\/|\/try\//.test(r.url())) calls.push(r.url()); });

  const count = (n) => page.waitForFunction((x) => document.querySelector('#coach small')?.textContent === `${x} of 4`, n, { timeout: 15000 });
  // the marked control is on screen, not covered, and pressed where a person would press it
  const press = async (what) => {
    const b = page.locator('.sm-want').and(page.locator(what)).locator('visible=true').first();
    await b.waitFor({ timeout: 15000 });
    await page.waitForTimeout(100);
    assert.ok(await b.evaluate((x) => { const r = x.getBoundingClientRect(), hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2); return x.contains(hit); }), `${name}: ${what} can be seen without scrolling`);
    await b.click();
  };
  // on a phone it is behind More
  const toPage = async (page) => { await press(`[data-to=${page}], [data-do=more]`); if (!(await page_is(page))) await press(`.more [data-to=${page}]`); };
  // Settings opens at the part they came from: on a phone the list is then a step back
  const inSettings = async (to) => { await press(`.set-list [data-to=${to}], .set-up`); if (!(await page.locator(`.set-list [data-to=${to}][aria-current=page]`).count())) await press(`.set-list [data-to=${to}]`); };
  const page_is = (id) => page.evaluate((x) => !!document.getElementById(x), id);
  const fits = async () => assert.deepEqual(await page.evaluate(() => { const c = document.querySelector('#coach').getBoundingClientRect(); return [document.documentElement.scrollWidth <= innerWidth, c.bottom <= innerHeight + 1, [...document.querySelectorAll('#coach *')].every((x) => x.getBoundingClientRect().right <= innerWidth + 1)]; }), [true, true, true], `${name}: the strip fits`);
  await count(1); await page.waitForTimeout(700); await fits(); await shot('2-working');
  await press('[data-what=edit]');
  await count(2); await fits(); await shot('3-app');
  await press('[data-to=prompter]');
  await count(3); await toPage('settings'); await inSettings('plugins'); await page.waitForSelector('[data-do=switch].sm-want'); await fits(); await shot('4-plugin');
  await press('[data-do=switch]');
  await count(4); await inSettings('devices'); await page.waitForSelector('[data-do=net].sm-want'); await fits(); await shot('5-phone');
  await press('[data-do=net]');
  await page.waitForSelector('#showme .sm-card'); await page.waitForTimeout(200); await shot('6-end');
  // looking around: colours change here only, and what would reach outside is refused
  await page.click('#showme [data-do=smclose]');
  const entry = async (to) => { if (await page.locator('.set-up').isVisible()) await page.click('.set-up'); await page.click(`.set-list [data-to=${to}]`); };
  await entry('machine');
  await page.click('[data-do=theme][data-to=light]');
  await page.waitForFunction(() => document.querySelector('#hub').dataset.ggTheme === 'light');
  await entry('storage');
  await page.fill('#shoots', '/tmp'); await page.keyboard.press('Enter');
  await page.waitForFunction(() => /Not in the practice/.test(document.querySelector('.note')?.textContent));
  await shot('7-around');
  assert.deepEqual(calls, [], 'the practice never calls the hub');
  await page.click('#coach [data-do=smleave]');
  await page.waitForSelector('.sm-open');
  assert.equal(await page.evaluate(() => document.querySelector('#hub').dataset.ggTheme), 'midnight', 'the real colours are as they were');
  assert.deepEqual(errors, []);
  await page.context().close();
  console.log('ok  ', name);
}

try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 50) throw e; await new Promise((r) => setTimeout(r, 100)); } }
  const before = kept();
  await Promise.all([practise('computer', 1280, 800, false), practise('pi', 800, 480, true), practise('phone', 390, 780, true), practise('small-window', 1000, 640, false)]);
  assert.deepEqual(kept(), before, 'nothing the hub keeps has changed');
  console.log('ok   nothing the hub keeps has changed');
} finally {
  await browser.close();
  service.kill();
  rmSync(dir, { recursive: true, force: true });
}
