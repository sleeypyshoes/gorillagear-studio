// Names for machines, which is the server and what looks at it, and putting the script on a chosen screen, in a real browser.
//   node internal/hub/names.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'names')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const near = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address;
assert.ok(near, 'this needs a network');
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const dirs = [], services = [], parts = [], opened = [];
let doing = 'stopped';
const problems = [];
async function machine(port, kind, name, appPort) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-names-'));
  dirs.push(dir);
  const s = createServer((q, a) => {
    const path = new URL(q.url, 'http://x').pathname, json = { '/api/ping': { id: 'piprompter', suite: 1, version: '0.48.0', busy: [], embed: true }, '/assist': { doing, screens: [], remotes: [] }, '/scripts': { scripts: [{ filename: 'Laptop test intro.md', title: 'Laptop test intro', source: 'saved', words: 40 }], projects: [] } }[path];
    if (path === '/scripts/open') opened.push(port);
    a.setHeader('Content-Type', json || q.method === 'POST' ? 'application/json' : 'text/html');
    a.end(json ? JSON.stringify(json) : q.method === 'POST' ? '{}' : '<title>Prompter</title><h1>The script</h1>');
  });
  await new Promise((ok) => s.listen(appPort, '0.0.0.0', ok));
  parts.push(s);
  mkdirSync(join(dir, 'apps'), { recursive: true });
  writeFileSync(join(dir, 'apps', 'piprompter.json'), JSON.stringify({ suite: 1, id: 'piprompter', name: 'PiPrompter', kind: 'app', version: '0.48.0', launch: [], window: { none: true }, serves: { port: appPort, ping: '/api/ping', page: '/', remote: '/remote' } }));
  services.push(spawn(hub, ['--service', '--port', String(port), '--dir', dir, '--kind', kind, '--machine', name], { stdio: 'ignore', env: { ...process.env, DISPLAY: '', WAYLAND_DISPLAY: '' } }));
  for (let i = 0; ; i++) { try { await fetch(`http://127.0.0.1:${port}/`); break; } catch (e) { if (i > 60) throw e; await wait(100); } }
}
const PC = 8511, PI = 8512, send = (port, path, what) => fetch(`http://127.0.0.1:${port}/api/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) });
const browser = await chromium.launch({ args: ['--no-proxy-server'] });
try {
  await Promise.all([machine(PC, 'windows', 'desktop-7f3k2', 8521), machine(PI, 'pi', 'autocue', 8522)]);
  await send(PC, 'settings', { open_to_network: true });
  await send(PC, 'pin', { on: false });
  await send(PI, 'pin', { pin: '5150', on: true });
  assert.ok((await send(PC, 'join', { address: `127.0.0.1:${PI}`, pin: '5150' })).ok);
  const errors = [];
  const open = async (at, name, width, height, more = {}) => {
    const page = await (await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2, ...more })).newPage();
    page.setDefaultTimeout(12000);
    page.on('pageerror', (e) => { errors.push(e.message); problems.push(e.stack); });
    page.on('dialog', (d) => d.accept());
    await page.addInitScript((n) => { localStorage.setItem('showMeSeen', '1'); if (n) localStorage.setItem('deviceName', n); }, name);
    await page.route('**/api/found', (r) => r.fulfill({ json: { studios: [] } }));
    await page.goto(at);
    await page.locator('.quick').waitFor();
    return page;
  };
  const page = await open(`http://127.0.0.1:${PC}/`, '', 1360, 960);
  const tile = (name) => page.locator('.mach-pick button', { hasText: name });

  // a name for this one, and for the Pi, which keeps it itself
  assert.equal(await page.locator('.quick h2').innerText(), 'Servers');
  const rename = async (to) => { await page.locator('[data-do=namemachine]').click(); await page.fill('#machname', to); await page.waitForTimeout(2300); assert.equal(await page.inputValue('#machname'), to); await page.locator('.mach-name').getByRole('button', { name: 'Save' }).click(); await tile(to).waitFor(); await page.locator('#machname').waitFor({ state: 'detached' }); };
  await rename('Desktop');
  await tile('Raspberry Pi').click();
  await rename('Studio Pi');
  assert.equal((await (await fetch(`http://127.0.0.1:${PI}/api/ping`)).json()).machine_called, 'Studio Pi');
  await page.locator('[data-do=namemachine]').click();
  await page.fill('#machname', 'desktop');
  await page.locator('.mach-name').getByRole('button', { name: 'Save' }).click();
  await page.getByText('Desktop is called that already').waitFor();
  await tile('Desktop').click();

  // what looks at it
  const laptop = await open(`http://${near}:${PC}/`, 'Laptop', 1280, 800);
  const tab = await open(`http://${near}:${PC}/`, 'Reading iPad', 1024, 768, { hasTouch: true, userAgent: 'Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1' });
  await laptop.getByText('You’re on Laptop, looking at Desktop').waitFor();
  assert.equal(await laptop.locator('.mach-pick button', { hasText: 'Desktop' }).locator('small').innerText(), 'On this page');
  const row = (name) => page.locator('.devs .dev', { hasText: name });
  await row('Reading iPad').getByText('On Home').waitFor();
  assert.equal(await page.locator('.devs h2').innerText(), 'Looking at Desktop');

  // the iPad is turned to the prompter from the desktop
  await row('Reading iPad').locator('.dev-dots').click();
  await page.waitForTimeout(250);
  await page.screenshot({ path: join(pictures, 'menu.png') });
  await page.getByRole('menuitem', { name: 'The prompter' }).click();
  await page.getByText('Reading iPad shows the prompter now').waitFor();
  await tab.frameLocator('#frames iframe:not([hidden])').getByText('The script').waitFor();
  await row('Reading iPad').getByText('Showing the prompter').waitFor();
  await laptop.locator('.quick').waitFor(); // and the other stays where it was

  // it isn't taken away while somebody reads from it
  doing = 'reading';
  await row('Reading iPad').locator('.dev-dots').click();
  await page.getByRole('menuitem', { name: 'Home', exact: true }).click();
  await page.getByText('The script is being read on Reading iPad').waitFor();
  doing = 'stopped';

  // which screens: the laptop in place of the iPad
  await page.locator('[data-do=page][data-to=prompter]').locator('visible=true').first().click();
  await page.locator('[data-do=whereto]').click();
  const sheet = page.locator('.where');
  assert.ok(await sheet.getByLabel('Reading iPad').isChecked(), 'the one that shows it is ticked');
  await sheet.getByLabel('Laptop').check();
  await sheet.getByLabel('Reading iPad').uncheck();
  await page.screenshot({ path: join(pictures, 'where.png') });
  await sheet.getByRole('button', { name: 'Show the script' }).click();
  await page.getByText('The script shows on Laptop').waitFor();
  await laptop.frameLocator('#frames iframe:not([hidden])').getByText('The script').waitFor();
  await tab.locator('.looking').waitFor();

  // asleep, it says so and offers nothing
  await tab.context().close();
  await page.locator('[data-do=page][data-to=home]').locator('visible=true').first().click();
  await row('Reading iPad').getByText('Asleep since').waitFor();
  await row('Reading iPad').locator('.dev-dots').click();
  await page.getByText('Studio can’t wake it: tap its screen.').waitFor();
  assert.equal(await page.getByRole('menuitem', { name: 'The prompter' }).count(), 0);
  await page.getByRole('menuitem', { name: 'Rename' }).click();
  await page.fill('#devname', 'Old iPad');
  await page.locator('.devs').getByRole('button', { name: 'Save' }).click();
  await row('Old iPad').waitFor();

  for (const [size, width, height] of [['wide', 1920, 1080], ['laptop', 1280, 720], ['ipad', 744, 1133], ['pi', 800, 480], ['phone', 390, 844], ['small-phone', 320, 568]]) {
    await page.setViewportSize({ width, height });
    await wait(150);
    const over = () => page.evaluate(() => [...document.querySelectorAll('.quick *,.devs *,#devmenu,.where *')].filter((e) => { const b = e.getBoundingClientRect(); return b.width && (b.right > innerWidth + 1 || b.left < -1); }).map((e) => e.outerHTML.slice(0, 90)));
    assert.deepEqual(await over(), [], size);
    await page.screenshot({ path: join(pictures, `home-${size}.png`), fullPage: true });
    await row('Laptop').locator('.dev-dots').click();
    assert.deepEqual(await over(), [], `${size}, the menu`);
    await page.waitForTimeout(250);
    const box = await page.locator('#devmenu').boundingBox();
    assert.ok(box.y >= 0 && box.y + box.height <= height + 1, `${size}: all of the menu is on the page`);
    if (size.endsWith('phone')) assert.ok(box.x === 0 && Math.round(box.width) === (await page.evaluate(() => innerWidth)), `${size}: the menu is a sheet at the bottom`);
    await page.screenshot({ path: join(pictures, `menu-${size}.png`) });
    await page.locator('.veil.menuv').click({ position: { x: 3, y: 3 } });
  }
  assert.deepEqual(errors, []);
  console.log(`Names, servers and screens. Pictures in ${pictures}`);
} catch (e) {
  console.log(problems);
  await Promise.all(browser.contexts().flatMap((c, i) => c.pages().map((p) => p.screenshot({ path: join(pictures, `failed-${i}.png`) }).catch(() => {}))));
  throw e;
} finally {
  await browser.close();
  services.forEach((s) => s.kill());
  parts.forEach((s) => { s.closeAllConnections(); s.close(); });
  dirs.forEach((d) => rmSync(d, { recursive: true, force: true }));
}
