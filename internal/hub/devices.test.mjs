// "Looking at" on Home, the remotes and prompter screens, in a real browser: a long list of sign-ins from testing, one entry for each device, names, and signing the old ones out.
//   node internal/hub/devices.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'devices')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-devices-')), port = 8391, home = `http://127.0.0.1:${port}/`, file = join(dir, 'devices.json');
const NOW = Date.now(), DAY = 24 * 3600e3;
let n = 0;
const row = (name, days, more = {}) => ({ id: `d${n}`, name, token_sha256: createHash('sha256').update(`t${n++}`).digest('hex'), via: 'pin', added: NOW - 3 * DAY, seen: NOW - days * DAY, ...more });
const laptop = { kind: 'computer', address: '192.168.1.20' };
const rows = [row('Windows computer', 0, laptop), row('suhail-laptop', 0, { ...laptop, studio: true }), row('Windows computer', 2, laptop), row('Android device', 2), row('Another hub', 2), ...[1, 2, 3, 4].map(() => row('Windows computer', 2)),
  row('Studio iPad', 0, { kind: 'tablet', address: '192.168.1.30' })];
writeFileSync(join(dir, 'pin.json'), JSON.stringify({ version: 1, pin: '4827' }));
writeFileSync(join(dir, 'security.json'), JSON.stringify({ version: 1, pin_required: true }));
writeFileSync(file, JSON.stringify({ version: 1, devices: rows, removed: [] }));
const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir, '--kind', 'pi', '--machine', 'autocue'], { stdio: 'ignore' });
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
  const open = async (width, height) => {
    const page = await (await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2 })).newPage();
    page.errors = [];
    page.on('pageerror', (e) => page.errors.push(e.message));
    await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
    await page.goto(home);
    await page.waitForSelector('.devs');
    return page;
  };
  const names = (page) => page.locator('.devs .dev b').allInnerTexts();
  const fits = (page) => page.evaluate(() => [...document.querySelectorAll('.devs *')].filter((e) => !e.closest('svg') && e.getBoundingClientRect().right > innerWidth + 1).map((e) => e.outerHTML.slice(0, 80)));
  for (const [size, width, height] of [['wide', 1280, 800], ['pi', 800, 480], ['phone', 390, 844], ['small-phone', 320, 568]]) {
    const page = await open(width, height);
    assert.deepEqual(await names(page), ['Studio iPad'], 'the iPad, and none of the old ones');
    assert.deepEqual(await page.locator('.quick .near b').allInnerTexts(), ['suhail-laptop'], 'one laptop, among what runs Studio');
    await page.locator('.devs').screenshot({ path: join(pictures, `${size}-home.png`) });
    await page.getByRole('button', { name: 'See 6 more' }).click();
    assert.equal((await names(page)).length, 8);
    assert.deepEqual(await fits(page), [], size);
    await page.locator('.devs').screenshot({ path: join(pictures, `${size}-all.png`) });
    assert.deepEqual(page.errors, []);
    await page.context().close();
  }

  const page = await open(1280, 800);
  await page.getByRole('button', { name: 'See 6 more' }).click();
  // its own name, which isn't lost while the page looks again
  await page.getByRole('button', { name: 'Rename Android device' }).click();
  await page.fill('#devname', 'Suhail’s phone');
  await page.waitForTimeout(2500);
  assert.equal(await page.inputValue('#devname'), 'Suhail’s phone');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.locator('.devs .dev', { hasText: 'Suhail’s phone' }).waitFor();
  // nothing goes without a yes
  const kept = () => JSON.parse(readFileSync(file, 'utf8')).devices.map((d) => d.name);
  page.once('dialog', (d) => d.dismiss());
  await page.getByRole('button', { name: 'Sign out all 6' }).click();
  await page.waitForTimeout(300);
  assert.equal(kept().length, 10);
  // one, then the rest
  page.once('dialog', (d) => d.accept());
  await page.getByRole('button', { name: 'Sign out: Another hub' }).click();
  let asked = '';
  page.once('dialog', (d) => { asked = d.message(); d.accept(); });
  await page.getByRole('button', { name: 'Sign out all 5' }).click();
  await page.locator('.dev-old').waitFor({ state: 'detached' });
  assert.match(asked, /Suhail’s phone, Windows computer/);
  assert.deepEqual(kept(), ['Windows computer', 'suhail-laptop', 'Windows computer', 'Studio iPad']);
  await page.getByRole('button', { name: 'Done' }).click();
  await page.locator('.devs').screenshot({ path: join(pictures, 'after.png') });

  // the same list in Settings
  await page.locator('[data-do=page][data-to=settings]').locator('visible=true').first().click();
  await page.locator('[data-do=entry][data-to=devices]').locator('visible=true').first().click();
  await page.locator('.dev-all .dev', { hasText: 'Studio iPad' }).waitFor();
  await page.screenshot({ path: join(pictures, 'settings.png'), fullPage: true });
  assert.deepEqual(page.errors, []);
  console.log(`One entry for each device. Pictures in ${pictures}`);
} finally {
  await browser.close();
  service.kill();
  rmSync(dir, { recursive: true, force: true });
}
