// Sync used from another device: the real AnySync, reached through Studio with its PIN, on a phone and then on a laptop, in a real
// browser. The other device is this computer by its address on the network.
//   node internal/hub/sync-away.test.mjs <the hub, built> <AnySync's src/main/main.js> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { dirname, join } from 'node:path';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');
const [, , hub, anysync, pictures = join(tmpdir(), 'sync-away')] = process.argv;
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'studio-sync-away-')), shared = join(dir, 'studio'), videos = join(dir, 'Videos'), port = 8593;
const address = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal).address;
const home = `http://127.0.0.1:${port}/`, far = `http://${address}:${port}/`;
mkdirSync(join(shared, 'apps'), { recursive: true });
mkdirSync(videos);
await require(join(dirname(anysync), '..', 'engine', 'practice-shoot.js')).makePracticeShoot(videos);
renameSync(join(videos, 'Practice shoot'), join(videos, 'Bike review'));
writeFileSync(join(shared, 'apps', 'anysync.json'), JSON.stringify({ ...require(join(dirname(anysync), '..', '..', 'suite-app.json')), launch: [process.execPath, anysync] }));
const service = spawn(hub, ['--service', '--port', String(port), '--dir', shared, '--kind', 'pi', '--machine', 'autocue'], { stdio: 'inherit', env: { ...process.env, HOME: dir, GORILLAGEAR_STUDIO_DIR: shared, ANYSYNC_SETTINGS: join(dir, 'anysync') } });
const browser = await chromium.launch();
const errors = [], say = (what) => console.log(`ok   ${what}`);
let last;
const shot = (name) => last.screenshot({ path: join(pictures, `${name}.png`) });

/** Studio on a device, let in with the PIN, at Sync. */
async function device(viewport) {
  const page = last = await (await browser.newContext({ viewport })).newPage();
  page.on('pageerror', (e) => errors.push(e.message));
  assert.equal((await page.context().request.post(`${far}api/login`, { data: { pin: '0427', name: 'Phone', kind: 'phone' } })).status(), 200);
  await page.addInitScript(() => localStorage.setItem('anysync.showMeSeen', '1'));
  await page.goto(far);
  await page.waitForTimeout(500);
  if (await page.locator('#showme .sm-card').isVisible()) await page.keyboard.press('Escape');
  return page;
}
async function sync(page) {
  await page.evaluate(() => { const b = document.createElement('button'); b.dataset.do = 'page'; b.dataset.to = 'sync'; document.querySelector('.rail').append(b); b.click(); b.remove(); });
  const frame = await (await page.waitForSelector('#frames iframe[title=Sync]', { state: 'attached', timeout: 40000 })).contentFrame();
  await frame.waitForSelector('#btnScan', { state: 'attached' });
  return frame;
}

try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 50) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
  assert.equal((await fetch(`${home}api/pin`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"pin":"0427","on":true}' })).status, 200);
  const phone = await device({ width: 390, height: 844 });
  let f = await sync(phone);
  assert.match(f.url(), new RegExp(`^http://${address.replaceAll('.', '\\.')}:807\\d/`));
  say('Sync opens on a phone, through Studio');
  await f.waitForFunction(() => document.documentElement.classList.contains('away'));
  await f.evaluate(() => document.querySelector('#projectsPanel').classList.add('hidden'));
  await f.click('#btnScan');
  await f.getByText('Folders on ').waitFor();
  await f.click('.ch-places button:has-text("Videos")');
  await f.click('.ch-list button:has-text("Bike review")');
  await f.waitForFunction(() => document.querySelector('.ch-at .path').textContent.endsWith('Bike review'));
  await shot('1-choosing');
  await f.click('.chooser [data-yes]');
  await f.waitForFunction(() => state.devices.length === 3, null, { timeout: 30000 });
  say('a folder on the machine is chosen and read');
  await f.click('#btnSync');
  await f.waitForFunction(() => state.synced, null, { timeout: 60000 });
  await shot('2-synced');
  say('it syncs');
  await f.click('[data-tab="timeline"]');
  assert.equal(await f.evaluate(async () => { const v = document.createElement('video'); v.src = window.anysync.mediaUrl(state.devices.flatMap((d) => d.clips).find((c) => /A001/.test(c.path)).path); return new Promise((ok) => { v.onloadeddata = () => ok('plays'); v.onerror = () => ok(v.error.message); }); }).then((x) => /plays|supported|DEMUXER/i.test(x)), true);
  await f.click('#btnExport');
  await f.click('#btnExportGo');
  await f.waitForSelector('#exportResult a[data-file]', { timeout: 60000 });
  assert.equal(await f.locator('#exportResult a[data-open]').isVisible(), false, 'nothing that would open on the machine is offered');
  assert.ok(readdirSync(join(videos, 'Bike review'), { recursive: true }).some((n) => /\.xml$/.test(n)), 'the timelines are there');
  await shot('3-exported');
  say('it exports, there on the machine');

  // the laptop asks before it takes over, and the phone is told
  const laptop = await device({ width: 1280, height: 800 });
  const g = await sync(laptop);
  await g.getByText('Sync is open somewhere else').waitFor();
  assert.equal(await f.locator('.elsewhere').count(), 0);
  await shot('4-elsewhere');
  await g.click('.elsewhere button');
  await g.waitForFunction(() => document.querySelector('#projectsPanel:not(.hidden)')?.textContent.includes('Bike review'));
  await f.getByText('Sync is being used somewhere else').waitFor();
  say('one device at a time, and the shoot is there on the next');

  // the practice, and back
  await g.evaluate(() => { document.querySelector('#projectsPanel').classList.add('hidden'); });
  await g.click('#btnShowMe');
  const practice = async () => laptop.frames().find((x) => /[?&]back=/.test(x.url()));
  for (let i = 0; !(await practice()); i++) { assert.ok(i < 200, 'the practice opens'); await laptop.waitForTimeout(100); }
  const p = await practice();
  await p.waitForSelector('#coach:not(.hidden)');
  await p.click('#btnScan');
  await p.waitForFunction(() => state.devices.length === 3, null, { timeout: 60000 });
  await shot('5-practice');
  await p.click('#coachLeave');
  for (let i = 0; await practice(); i++) { assert.ok(i < 100, 'and closes'); await laptop.waitForTimeout(100); }
  say('Show me how works from there too');

  // on the phone again
  await f.click('.elsewhere button');
  await f.waitForFunction(() => document.querySelector('#projectsPanel:not(.hidden)')?.textContent.includes('Bike review'), null, { timeout: 15000 });
  say('and it goes back to the phone');

  // its settings, in Studio's, beside it
  last = laptop;
  await laptop.click('.rail [data-to=settings]');
  await laptop.locator('[data-to=sync], [data-entry=sync], [data-id=sync]').filter({ hasText: 'Sync and edit' }).first().click();
  const s = await (await laptop.waitForSelector('#setframes iframe[data-app=anysync]', { state: 'attached' })).contentFrame();
  await s.waitForSelector('#settingsPage #pxRes');
  await laptop.waitForTimeout(800);
  await shot('6-settings');
  assert.equal(await f.locator('.elsewhere').count(), 0, 'they take nothing from the page that is used');
  say('its settings open there as well');

  // with nobody signed in, none of it is there
  const door = new URL(f.url()).origin;
  assert.equal((await fetch(`${door}/`)).status, 401);
  assert.equal((await fetch(`${door}/media?path=${encodeURIComponent(join(videos, 'Bike review'))}`)).status, 401);
  say('and without the PIN, nothing does');
  assert.deepEqual(errors, []);
} catch (e) {
  await shot('failed').catch(() => {});
  throw e;
} finally {
  await browser.close();
  service.kill();
  await fetch(`http://127.0.0.1:8060/api/ping`).then((r) => r.json()).then((p) => { if (p.id === 'anysync') process.kill(p.pid); }).catch(() => {});
  await new Promise((ok) => setTimeout(ok, 500));
  if (existsSync(dir)) rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}
