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
    // and in the menu, whatever is open. A screen as low as the Pi's has no room for it there since the Editor came, so there it is Home's
    if (width <= 600) await page.click('[data-do=more]');
    await page.locator(height <= 500 ? '.top .add-home' : '.nav [data-do=adddevice]').locator('visible=true').click();
    await page.waitForSelector('.add-pin');
    assert.equal(await page.locator('.add-pin').innerText(), '48271903');
    const box = await page.evaluate(() => { const d = document.querySelector('.add'), pin = d.querySelector('.add-pin').getBoundingClientRect(); return { wide: d.scrollWidth <= d.clientWidth, right: pin.right <= innerWidth, tall: pin.height }; });
    assert.ok(box.wide && box.right && box.tall >= 40, `${name}: ${JSON.stringify(box)}`);
    await page.screenshot({ path: join(pictures, `${name}.png`) });
    for (const kind of ['Phone', 'Tablet', 'Steam Deck', 'Computer', 'Raspberry Pi']) {
      await page.getByRole('button', { name: kind, exact: true }).click();
      const over = await page.evaluate(() => { const d = document.querySelector('.add'); return [...d.querySelectorAll('*')].filter((e) => !e.closest('svg') && e.getBoundingClientRect().right > innerWidth + 1).map((e) => e.outerHTML.slice(0, 80)); });
      assert.deepEqual(over, [], `${name}, ${kind}: fits`);
      if (kind === 'Computer') await page.screenshot({ path: join(pictures, `${name}-computer.png`) });
    }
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
    await phone.getByText('To see it, press Add a device').waitFor();
    await phone.screenshot({ path: join(pictures, 'asks.png') });
    assert.equal((await phone.request.get(`http://${near}:${port}/api/add-device`)).status(), 401);
    await phone.fill('#pin', '48271903');
    await phone.getByRole('button', { name: 'Go in' }).click();
    await phone.waitForSelector('#home');
    await press(phone);
    await phone.waitForSelector('.add-pin');

    // or it only asks: whoever is in sees its name and number, and one press lets it in
    const [own, ipad] = [await open(1280, 720), await open(744, 1133, `http://${near}:${port}/`)];
    await ipad.fill('#myname', 'Sam’s iPad');
    await ipad.screenshot({ path: join(pictures, 'ask-first.png') });
    await ipad.getByRole('button', { name: 'Ask to come in' }).click();
    const number = await ipad.locator('.door-number').innerText();
    await ipad.screenshot({ path: join(pictures, 'ask-waiting.png') });
    const card = own.locator('.asks', { hasText: 'Sam’s iPad asks to come in' });
    await card.waitFor();
    assert.equal(await card.locator('.asks-number').innerText(), number);
    await own.screenshot({ path: join(pictures, 'ask-card.png') });
    await phone.keyboard.press('Escape');
    await phone.waitForSelector('#adddevice', { state: 'detached' });
    await phone.locator('.asks', { hasText: 'Sam’s iPad' }).waitFor();
    await phone.screenshot({ path: join(pictures, 'ask-card-phone.png') });
    await card.getByRole('button', { name: 'Allow' }).click();
    await ipad.waitForSelector('#home');
    await own.locator('.devs .dev', { hasText: 'Sam’s iPad' }).waitFor();
    await own.screenshot({ path: join(pictures, 'devices.png'), fullPage: true });
    // Not now is a no, said plainly, and it can't ask straight again
    const guest = await open(390, 844, `http://${near}:${port}/`);
    await guest.getByRole('button', { name: 'Ask to come in' }).click();
    await own.locator('.asks').getByRole('button', { name: 'Not now' }).click();
    await guest.getByText('Someone pressed Not now.').waitFor();

    // a second Studio: this one asks it, and they are connected once somebody there says yes
    const dir2 = mkdtempSync(join(tmpdir(), 'hub-add-')), port2 = port + 1, there = `http://127.0.0.1:${port2}/`;
    const second = spawn(hub, ['--service', '--port', String(port2), '--dir', dir2, '--kind', 'pi', '--machine', 'autocue'], { stdio: 'ignore' });
    try {
      for (let i = 0; ; i++) { try { await fetch(there); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
      await fetch(`${there}api/pin`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"pin":"5150","on":true}' });
      const pi = await open(800, 480, there);
      await own.route('**/api/found', (r) => r.fulfill({ json: { studios: [{ name: 'autocue', kind: 'pi', address: `${near}:${port2}` }] } }));
      await own.reload();
      await own.locator('.quick .near', { hasText: 'On your Wi-Fi' }).waitFor();
      await own.screenshot({ path: join(pictures, 'found.png'), fullPage: true });
      await press(own);
      for (const kind of ['Tablet', 'Steam Deck', 'Computer', 'Raspberry Pi']) {
        await own.getByRole('button', { name: kind, exact: true }).click();
        await own.waitForTimeout(150);
        await own.screenshot({ path: join(pictures, `pick-${kind.replace(' ', '-')}.png`) });
      }
      await own.locator('#adddevice').getByRole('button', { name: 'Connect' }).first().click();
      const said = await own.locator('#adddevice .copy-num').innerText();
      await own.screenshot({ path: join(pictures, 'joining.png') });
      await pi.locator('.asks .copy-num').waitFor();
      assert.equal(await pi.locator('.asks .copy-num').innerText(), said);
      await pi.screenshot({ path: join(pictures, 'joining-pi.png') });
      await pi.locator('.asks').getByRole('button', { name: 'Allow' }).click();
      await own.locator('#adddevice').getByText('This one is set up').waitFor();
      assert.equal((await (await fetch(`${home}api/state`)).json()).linked, true);
      await own.keyboard.press('Escape');
      await own.locator('.mach-pick button', { hasText: 'Raspberry Pi' }).waitFor();
      await own.screenshot({ path: join(pictures, 'linked.png'), fullPage: true });
      // a phone or tablet goes from one Studio to the other at the top of Home, and each lets it in once
      await ipad.route('**/api/found', (r) => r.fulfill({ json: { studios: [new URL(r.request().url()).port === String(port) ? { name: 'autocue', kind: 'pi', address: `http://${near}:${port2}`, linked: true } : { name: 'laptop', kind: 'windows', address: `http://${near}:${port}` }] } }));
      await ipad.reload();
      const other = ipad.getByRole('navigation', { name: 'Which Studio' }).getByRole('link');
      await other.filter({ hasText: 'autocue' }).waitFor();
      assert.equal(await other.count(), 1, 'the app’s own places only show in the app');
      await ipad.screenshot({ path: join(pictures, 'switch.png') });
      await other.click();
      await ipad.waitForURL(`http://${near}:${port2}/`);
      await ipad.getByRole('button', { name: 'Ask to come in' }).click();
      await own.locator('.asks', { hasText: 'on autocue' }).getByRole('button', { name: 'Allow' }).click(); // the laptop shows the Pi's too
      await ipad.locator('.switch a', { hasText: 'laptop' }).click();
      await ipad.waitForURL(`http://${near}:${port}/`);
      await ipad.locator('.switch a', { hasText: 'autocue' }).click();
      await ipad.waitForURL(`http://${near}:${port2}/`);
      await ipad.waitForSelector('#home');
      const app = await (await browser.newContext({ viewport: { width: 390, height: 844 }, storageState: await phone.context().storageState(), userAgent: 'Mozilla/5.0 (iPhone) GorillaGearSwitch/1 (iPhone)' })).newPage();
      await app.goto(`http://${near}:${port}/`);
      assert.equal(await app.getByRole('link', { name: 'This iPhone' }).getAttribute('href'), 'gorillagear://here');
      assert.equal(await app.getByRole('link', { name: 'Other Studios' }).getAttribute('href'), 'gorillagear://studios');
      await app.screenshot({ path: join(pictures, 'switch-app.png') });
      for (const p of [own, ipad, phone, guest, pi]) assert.deepEqual(p.errors, []);
    } finally { second.kill(); rmSync(dir2, { recursive: true, force: true }); }
  }
  console.log('ok  ', near ? 'all of it' : 'all but another device: no network here');
} finally {
  await browser.close();
  service.kill();
  await new Promise((ok) => setTimeout(ok, 300));
  rmSync(dir, { recursive: true, force: true });
}
