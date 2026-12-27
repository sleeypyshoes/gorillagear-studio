// "Add a device", in a real browser: the PIN in large figures wherever it is pressed, that it goes again, and what the page that asks for it says.
//   node internal/hub/add-device.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'add-device')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-add-')), port = 8361, home = `http://127.0.0.1:${port}/`;
const send = (path, what) => fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) }).then((r) => assert.ok(r.ok, path));
const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { await fetch(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
  await send('api/pin', { on: false });
  await send('api/settings', { open_to_network: false });
  const open = async (width, height, at = home) => {
    const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
    page.errors = [];
    page.on('pageerror', (e) => page.errors.push(e.message));
    await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
    await page.goto(at);
    return page;
  };
  const press = (page) => page.locator('[data-do=adddevice]').locator('visible=true').first().click();

  // what is missing is put right from there: other devices let in, then a PIN
  const first = await open(1280, 800);
  await press(first);
  await first.getByRole('button', { name: 'Let them in' }).click();
  await first.getByText('No PIN needed').waitFor();
  assert.equal((await (await fetch(`${home}api/state`)).json()).open_to_network, true);
  await first.getByRole('button', { name: 'Use a PIN' }).click();
  await first.waitForSelector('.set-body h2:has-text("Wi-Fi and devices")');
  assert.equal(await first.locator('#adddevice').count(), 0);
  await send('api/pin', { pin: '48271903', on: true });

  for (const [name, width, height] of [['laptop', 1280, 720], ['ipad', 744, 1133], ['phone', 390, 844], ['small-phone', 320, 568], ['pi', 800, 480], ['wide', 1920, 1080]]) {
    const page = await open(width, height);
    await page.waitForSelector('#home');
    assert.ok(await page.locator('.top .add-home').isVisible(), `${name}: at the top of Home`);
    assert.ok(await page.evaluate(() => { const b = document.querySelector('.top .add-home'); return b.scrollWidth <= b.clientWidth && b.getBoundingClientRect().right <= innerWidth; }), `${name}: its words fit`);
    await page.screenshot({ path: join(pictures, `${name}-home.png`) });
    // and in the menu, whatever is open
    if (width <= 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-do=adddevice]').locator('visible=true').click();
    await page.waitForSelector('.add-pin');
    assert.equal(await page.locator('.add-pin').innerText(), '48271903');
    const box = await page.evaluate(() => { const d = document.querySelector('.add'), pin = d.querySelector('.add-pin').getBoundingClientRect(); return { wide: d.scrollWidth <= d.clientWidth, right: pin.right <= innerWidth, tall: pin.height }; });
    assert.ok(box.wide && box.right && box.tall >= 40, `${name}: ${JSON.stringify(box)}`);
    await page.screenshot({ path: join(pictures, `${name}.png`) });
    await page.keyboard.press('Escape');
    await page.waitForSelector('#adddevice', { state: 'detached' });
    assert.deepEqual(page.errors, []);
    await page.context().close();
  }

  // it goes again by itself, out of the page altogether, and comes back when asked
  const page = await (await browser.newContext({ viewport: { width: 1280, height: 720 } })).newPage();
  await page.clock.install();
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  await page.goto(home);
  await press(page);
  await page.waitForSelector('.add-pin');
  await page.clock.runFor(61000);
  await page.getByRole('button', { name: 'Show it again' }).waitFor();
  assert.ok(!(await page.locator('#adddevice').innerHTML()).includes('48271903'));
  await page.getByRole('button', { name: 'Show it again' }).click();
  await page.waitForSelector('.add-pin');

  // a device that isn't in is told where to look, and once in it can show the PIN to the next one
  const near = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address;
  if (near) {
    const phone = await open(390, 844, `http://${near}:${port}/`);
    await phone.getByText('press Add a device.').waitFor();
    await phone.screenshot({ path: join(pictures, 'asks.png') });
    assert.equal((await phone.request.get(`http://${near}:${port}/api/add-device`)).status(), 401);
    await phone.fill('#pin', '48271903');
    await phone.getByRole('button', { name: 'Go in' }).click();
    await phone.waitForSelector('#home');
    await press(phone);
    await phone.waitForSelector('.add-pin');
  }
  console.log('ok  ', near ? 'all of it' : 'all but another device: no network here');
} finally {
  await browser.close();
  service.kill();
  await new Promise((ok) => setTimeout(ok, 300));
  rmSync(dir, { recursive: true, force: true });
}
