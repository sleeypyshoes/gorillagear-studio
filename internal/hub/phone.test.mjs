// Studio as an app on an iPhone or iPad shows it: one window, so the script and the call screen take the page's own place, and
// lead back. A real browser stands in for the app.
//   node internal/hub/phone.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'phone')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-phone-')), port = 8387, home = `http://127.0.0.1:${port}/`;
const studio = join(dir, 'studio'), shoot = join(dir, 'Documents', 'Shoots', 'Bike review');
mkdirSync(shoot, { recursive: true });
mkdirSync(join(studio, 'apps'), { recursive: true });
symlinkSync(join(dir, 'Documents'), join(dir, 'Videos'));
writeFileSync(join(shoot, 'shoot.json'), JSON.stringify({ format: 'shoot', version: 1, id: 'a', name: 'Bike review', started: { ts: Date.now() }, takes: [], devices: [] }));
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [join(dir, 'Videos', 'Shoots')] }));
const prompter = createServer((q, r) => { r.setHeader('Content-Type', q.url === '/api/ping' ? 'application/json' : 'text/html'); r.end(q.url === '/api/ping' ? '{"suite":1,"id":"piprompter","busy":[]}' : `<h1>prompter ${q.url}</h1>`); }).listen(8388, '127.0.0.1');
writeFileSync(join(studio, 'apps', 'piprompter.json'), JSON.stringify({ id: 'piprompter', name: 'PiPrompter', kind: 'app', window: { desktop: true, none: true }, serves: { port: 8388, page: '/', remote: '/remote' }, launch: [], runs_on: ['iphone'], installed_at: '2026-12-27T00:00:00Z' }));
const env = { ...process.env, HOME: dir };
delete env.DISPLAY;
delete env.WAYLAND_DISPLAY;
const service = spawn(hub, ['--service', '--kind', 'iphone', '--port', String(port), '--dir', studio], { stdio: 'inherit', env });
const browser = await chromium.launch({ args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required'] });
try {
  const context = await browser.newContext({ viewport: { width: 1133, height: 744 }, hasTouch: true }), page = await context.newPage(); // an iPad mini
  page.setDefaultTimeout(12000);
  const errors = [], windows = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => d.accept());
  context.on('page', (p) => windows.push(p.url()));
  for (let i = 0; ; i++) { try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
  await page.waitForSelector('.job [data-do=shoot]');
  if (await page.$('#showme .sm-card')) await page.keyboard.press('Escape');
  assert.equal(await page.$('[data-do=full]'), null, 'it fills the screen already');
  await page.screenshot({ path: join(pictures, '1-home.png') });

  // On the way to another page, what Studio was just saying is cut off. That isn't a new version: Home would come back in the other page's place
  await page.evaluate(() => { window.before = true; });
  let cut = 0;
  await page.route('**/api/state?*', (r) => (cut++ ? r.continue() : r.fulfill({ contentType: 'application/json', body: '{"vers' })));
  for (let i = 0; cut < 3; i++) { assert.ok(i < 100, 'it asks again'); await page.waitForTimeout(100); }
  assert.equal(await page.evaluate(() => window.before), true, 'an answer that was cut off is no reason to start again');
  await page.unroute('**/api/state?*');

  // In the app this device's own Studio leads to the Pi's. In a browser on it there is no such app to switch
  assert.equal(await page.locator('.switch').count(), 0);
  const app = await (await browser.newContext({ viewport: { width: 744, height: 1133 }, hasTouch: true, userAgent: 'Mozilla/5.0 (iPad) GorillaGearSwitch/1 (iPad)' })).newPage();
  await app.route('**/api/found', (r) => r.fulfill({ json: { studios: [{ name: 'autocue', kind: 'pi', address: 'http://10.43.0.1:8070' }] } }));
  await app.goto(home);
  const which = app.getByRole('navigation', { name: 'Which Studio' });
  assert.equal(await which.getByRole('link', { name: 'autocue' }).getAttribute('href'), 'http://10.43.0.1:8070/');
  assert.equal(await which.getByRole('link', { name: 'Other Studios' }).getAttribute('href'), 'gorillagear://studios');
  assert.equal((await which.locator('[aria-current=page]').innerText()).trim(), 'This iPad');
  assert.equal(await which.getByRole('link').count(), 2, 'nothing leads to where it is already');
  await app.keyboard.press('Escape');
  await app.screenshot({ path: join(pictures, '1-home-app.png') });
  await app.close();

  const said = page.waitForResponse((r) => r.url().includes('/api/shoots/'));
  await page.click('[data-what=folder]');
  assert.match((await (await said).json()).url, /^shareddocuments:\/\/\/.*\/Documents\/Shoots\/Bike%20review$/);

  await page.click('[data-do=script]');
  await page.waitForURL('http://127.0.0.1:8388/');
  await page.goto(home);

  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'Winter rides');
  await page.fill('#iv-host', 'Sam');
  await page.fill('#iv-questions', 'How did it start?\nWhat would you pack?');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  await page.waitForSelector('[data-do=ivscreen]');
  assert.equal(await page.locator('[data-do=ivscreen]').count(), 1, 'no window to choose');
  await page.screenshot({ path: join(pictures, '2-interview.png') });
  await page.click('[data-do=ivscreen]');
  await page.waitForSelector('#go:not([disabled])');
  await page.screenshot({ path: join(pictures, '3-setup.png') });
  await page.click('#setup [data-do=leave]');
  await page.waitForSelector('.rail');
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=ivscreen]');
  await page.waitForSelector('#go:not([disabled])');
  await page.click('#go');
  await page.click('#bar [data-do=after]');
  await page.waitForFunction(() => document.getElementById('now').textContent === 'What would you pack?');
  await page.screenshot({ path: join(pictures, '4-call.png') });
  await page.click('#bar [data-do=before]');
  await page.waitForFunction(() => document.getElementById('now').textContent === 'How did it start?');
  assert.equal(await page.$('#bar [data-do=full]'), null);
  await page.click('#bar [data-do=leave]');
  await page.waitForSelector('.rail');
  assert.deepEqual([errors, windows], [[], []]);
  console.log('all of it opens in the one window');
} finally {
  await browser.close();
  service.kill();
  prompter.close();
  rmSync(dir, { recursive: true, force: true });
}
