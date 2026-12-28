// How a new version of Studio shows, in a real browser: on Home, by Settings on every page, and with the button that looks for one.
//   node internal/hub/update.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'update')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-update-')), home = 'http://127.0.0.1:8099/';
const service = spawn(hub, ['--service', '--port', '8099', '--dir', dir], { stdio: 'ignore' });
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 80) throw e; await new Promise((r) => setTimeout(r, 100)); } }
  for (const [name, width, height] of [['computer', 1280, 800], ['pi', 800, 480], ['phone', 390, 844]]) {
    const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 }), asked = [];
    page.on('pageerror', (e) => { throw e; });
    // This hub wasn't put in by an installer, so what it would say of updates is said here.
    let update = { looked: true }, found = update;
    await page.route('**/api/state*', async (route) => {
      const response = await route.fetch();
      await route.fulfill({ response, json: { ...await response.json(), update } });
    });
    await page.route('**/api/update/look', (route) => { asked.push(route.request().postDataJSON()); update = found; return route.fulfill({ json: update }); });
    const shot = (n) => page.screenshot({ path: join(pictures, `${name}-${n}.png`) });
    const dot = page.locator('.ri i.fresh').locator('visible=true');
    const settings = async () => {
      if (name === 'phone') await page.locator('[data-do=more]').locator('visible=true').click();
      await page.locator('.nav [data-to=settings]').locator('visible=true').first().click();
      if (name === 'phone') await page.locator('.set-list button').first().click();
    };

    await page.goto(home);
    await page.waitForSelector('#showme .sm-card');
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.querySelector('.ri'));
    assert.deepEqual(asked, [{ opened: true }], `${name}: it looks when it is opened, once`);
    assert.equal(await dot.count() + await page.locator('.update').count(), 0, `${name}: nothing is new`);

    await settings();
    const line = page.locator('.set', { hasText: 'GORILLAGEAR Studio' }).first();
    await line.getByText('You have the newest version').waitFor();
    found = { looked: true, unsure: true };
    await line.getByText('Check now').click();
    await line.getByText('couldn’t check').waitFor();
    assert.deepEqual(asked.at(-1), {}, `${name}: the button looks now`);
    found = { looked: true, version: '99.0.0', notes: 'https://example.test/' };
    await line.getByText('Check now').click();
    await line.getByText('Update to 99.0.0').waitFor();
    await shot('settings');

    await page.locator('.nav [data-to=projects]').locator('visible=true').first().click();
    await page.waitForSelector('#projects');
    assert.equal(await dot.getAttribute('aria-label'), 'Studio 99.0.0 is ready', `${name}: the menu says so on another page`);
    await page.locator('.nav [data-to=home]').locator('visible=true').first().click();
    await page.getByText('Studio 99.0.0 is ready.').waitFor();
    await shot('home');
    await page.getByText('Later', { exact: true }).click();
    assert.equal(await page.locator('.update').count(), 0, `${name}: Later puts it off`);
    assert.equal(await dot.count(), 1, `${name}: and the menu still says so`);
    await page.evaluate(() => localStorage.setItem('later', `99.0.0 ${Date.now() - 25 * 3600e3}`));
    await page.getByText('Studio 99.0.0 is ready.').waitFor();
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name}: it fits`);
    await page.close();
  }
  console.log('ok');
} finally {
  await browser.close();
  service.kill();
  rmSync(dir, { recursive: true, force: true });
}
