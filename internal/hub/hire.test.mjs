// The links to GORILLAGEAR's hire, in a real browser: where they show, where they don't, and turning them off.
//   node internal/hub/hire.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'hire')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-hire-')), home = 'http://127.0.0.1:8098/';
const running = [spawn(standins, ['-dir', dir, '-scene', 'ready'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', '8098', '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).shoots.length) break; } catch (e) { if (i > 80) throw e; } if (i > 80) throw new Error('the stand-ins never showed'); await new Promise((r) => setTimeout(r, 100)); }
  // The stand-ins film with several cameras on a computer: change what is asked for in each case.
  const open = async (width, height, { cameras = 1, busy = [], kind = 'windows' } = {}) => {
    const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
    page.on('pageerror', (e) => { throw e; });
    await page.route('**/api/state*', async (route) => {
      const response = await route.fetch(), json = await response.json();
      json.machine.kind = kind;
      json.apps.forEach((a) => { a.busy = a.id === 'multicam' ? busy : []; });
      json.shoots.forEach((s) => { let n = 0; s.devices = s.devices.filter((d) => d.kind !== 'camera' || n++ < cameras); });
      await route.fulfill({ response, json });
    });
    await page.goto(home);
    await page.waitForSelector('.job h1');
    return page;
  };
  const picture = (page, name) => page.screenshot({ path: join(pictures, `${name}.png`) });
  const seen = (page, what) => page.locator(what).filter({ visible: true }).count();
  const fits = async (page) => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing runs off the side');

  let page = await open(1280, 800);
  await picture(page, '1-home');
  assert.equal(await seen(page, '.rail a.hire[href^="https://gorillagear.uk/"][target=_blank]'), 1);
  assert.equal(await seen(page, '.hint a[href^="https://gorillagear.uk/"]'), 1);
  assert.ok(await page.evaluate(() => { const r = document.querySelector('.rail'); return r.scrollHeight <= r.clientHeight; }), 'the menu fits');
  await page.click('[data-to=settings]');
  await page.click('[data-do=settab][data-to=about]');
  await picture(page, '2-about');
  assert.equal(await seen(page, '.main a[href^="https://gorillagear.uk/"]'), 1);
  // Hide on Home turns them all off, and Undo brings them back
  await page.click('.rail [data-to=home]');
  await page.click('.hint [data-do=hire]');
  await page.waitForSelector('.note [data-do=undo]');
  assert.equal(await seen(page, '.hire, .hint'), 0);
  await page.click('[data-do=undo]');
  await page.waitForSelector('.hint');
  await page.click('.hint [data-do=hire]');
  await page.waitForSelector('.hint', { state: 'detached' });
  await page.reload();
  await page.waitForSelector('.job h1');
  assert.equal(await seen(page, '.hire, .hint'), 0, 'still off');
  await page.click('[data-to=settings]');
  await page.click('[data-do=settab][data-to=about]');
  assert.equal(await seen(page, '.main a[href^="https://gorillagear.uk/"]'), 0);
  await page.click('.main [data-do=hire]');
  await page.waitForSelector('.rail .hire');
  await page.close();

  for (const [what, how] of [['recording', { busy: ['recording'] }], ['prompting', { busy: ['prompting'] }]]) {
    page = await open(1280, 800, how);
    assert.equal(await seen(page, '.hire, .hint'), 0, `nothing while ${what}`);
    await page.close();
  }
  page = await open(1280, 800, { cameras: 3 });
  assert.equal(await seen(page, '.hint'), 0, 'not for a shoot with more cameras');
  assert.equal(await seen(page, '.hire'), 1);
  await page.close();

  // A Pi's own small screen: no link out, and nothing pushed out of its menu
  page = await open(800, 480, { kind: 'pi' });
  await picture(page, '3-pi-home');
  await fits(page);
  assert.equal(await seen(page, '.rail .hire'), 0);
  assert.ok(await page.evaluate(() => { const r = document.querySelector('.rail'); return r.scrollHeight <= r.clientHeight; }), 'the menu fits');
  await page.click('[data-to=settings]');
  await page.click('[data-do=settab][data-to=about]');
  await picture(page, '4-pi-about');
  assert.equal(await seen(page, 'a[href*="gorillagear.uk"]'), 0);
  await page.click('.main [data-to=hire]');
  await page.waitForSelector('.qr');
  await picture(page, '5-pi-address');
  await fits(page);
  await page.close();

  for (const width of [390, 320]) {
    page = await open(width, 720);
    await fits(page);
    await page.click('.nav.low [data-do=more]');
    await picture(page, `6-phone-${width}`);
    assert.equal(await seen(page, '#more .hire'), 1);
    await fits(page);
    await page.click('#more [data-to=settings]');
    await page.click('[data-do=settab][data-to=about]');
    await picture(page, `7-phone-about-${width}`);
    await fits(page);
    await page.close();
  }
  console.log('ok');
} finally {
  await browser.close();
  for (const p of running) p.kill();
  rmSync(dir, { recursive: true, force: true });
}
