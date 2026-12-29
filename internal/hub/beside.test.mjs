// "Where Studio runs" on Home, in a real browser: a computer with a Pi linked, and an iPad and an Android phone beside it.
//   node internal/hub/beside.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'beside')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const near = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address; // a machine never has to ask itself
assert.ok(near, 'this needs a network');
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const FIRST = 8441, dirs = [], running = {}, parts = [];
// What each machine's prompter and cameras answer: enough to be listed, and to be opened.
async function part(dir, id, port) {
  const s = createServer((q, a) => { a.setHeader('Content-Type', q.url.startsWith('/api') ? 'application/json' : 'text/html'); a.end(q.url === '/api/ping' ? JSON.stringify({ id, suite: 1, version: '1', busy: [] }) : q.url.startsWith('/api') ? '{}' : `<title>${id} ${port}</title>`); });
  await new Promise((ok) => s.listen(port, '127.0.0.1', ok));
  parts.push(s);
  mkdirSync(join(dir, 'apps'), { recursive: true });
  writeFileSync(join(dir, 'apps', `${id}.json`), JSON.stringify({ suite: 1, id, name: id === 'multicam' ? 'Multicam' : 'PiPrompter', kind: 'app', version: '1', launch: [], serves: { port, ping: '/api/ping', page: '/', ...(id === 'piprompter' ? { remote: '/remote' } : {}) } }));
}
function start(name) {
  const m = running[name];
  m.process = spawn(hub, ['--service', '--port', String(m.port), '--dir', m.dir, '--kind', m.kind, '--machine', m.machine], { stdio: 'ignore', env: { ...process.env, GORILLAGEAR_DEVICE: m.device || '' } });
}
async function make(name, kind, machine, device) {
  const n = Object.keys(running).length, dir = mkdtempSync(join(tmpdir(), `hub-${name}-`)), port = FIRST + n;
  dirs.push(dir);
  running[name] = { kind, machine, device, dir, port, at: `http://127.0.0.1:${port}/` };
  await part(dir, 'piprompter', FIRST + 20 + n);
  await part(dir, 'multicam', FIRST + 40 + n);
  start(name);
}
const up = async (at) => { for (let i = 0; ; i++) { try { await fetch(at); return; } catch (e) { if (i > 60) throw e; await wait(100); } } };
const send = (at, path, what) => fetch(at + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) });

await make('pc', 'windows', 'studio-pc');
await make('pi', 'pi', 'autocue');
await make('ipad', 'iphone', 'ipad', 'iPad');
await make('android', 'android', 'sm-s921b', 'phone');
const { pc, pi, ipad, android } = running;
const browser = await chromium.launch();
try {
  await Promise.all(Object.values(running).map((m) => up(m.at)));
  for (const m of [pi, ipad, android]) await send(m.at, 'api/pin', { pin: '5150', on: true });
  await send(ipad.at, 'api/settings', { open_to_network: true });
  await send(pc.at, 'api/pin', { on: false });
  assert.ok((await send(pc.at, 'api/join', { address: `127.0.0.1:${pi.port}`, pin: '5150' })).ok);
  const page = await (await browser.newContext({ viewport: { width: 1360, height: 860 }, deviceScaleFactor: 2 })).newPage();
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => d.accept());
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  const studios = () => [{ name: 'autocue', kind: 'pi', address: `http://127.0.0.1:${pi.port}`, linked: true }, { name: 'ipad', kind: 'iphone', form: 'tablet', address: `http://${near}:${ipad.port}`, linked: joined }];
  let joined = false;
  await page.route('**/api/found', (r) => r.fulfill({ json: { studios: studios() } }));
  await page.goto(pc.at);
  const tile = (name) => page.locator('.mach-pick button', { hasText: name });
  const tiles = async () => (await page.locator('.mach-pick button').allInnerTexts()).map((x) => x.replace(/\s*\n+\s*/g, ': '));

  // the iPad is offered though a Pi is linked, and is let in on its own screen
  const row = page.locator('.quick .near', { hasText: 'iPad' });
  await row.waitFor();
  assert.deepEqual(await tiles(), ['Raspberry Pi: On', 'Computer: This one']);
  await page.screenshot({ path: join(pictures, 'found.png') });
  await row.getByRole('button', { name: 'Connect iPad' }).click();
  const number = await page.locator('#adddevice .copy-num').innerText();
  await page.screenshot({ path: join(pictures, 'joining.png') });
  const { copies } = await (await fetch(`${ipad.at}api/state`)).json();
  assert.equal(copies[0].number, number);
  joined = true;
  await send(ipad.at, 'api/copy/allow', { id: copies[0].id, yes: true });
  await page.locator('#adddevice').getByText('This one is set up').waitFor();
  await page.screenshot({ path: join(pictures, 'joined.png') });
  await page.keyboard.press('Escape');
  await tile('iPad').waitFor();
  assert.deepEqual(await tiles(), ['Raspberry Pi: On', 'Computer: This one', 'iPad: On']);
  assert.equal(await row.count(), 0, 'no longer offered');

  // what opens is the iPad's
  await tile('iPad').click();
  await page.getByText('These run on the iPad and open here. Keep Studio open on it.').waitFor();
  await page.getByRole('button', { name: 'Its cameras' }).waitFor();
  await page.screenshot({ path: join(pictures, 'home.png') });
  const asked = page.waitForRequest((q) => q.url().endsWith('/api/apps/piprompter/open'));
  await page.route('**/api/apps/piprompter/open', (r) => r.fulfill({ json: {} }));
  await page.getByRole('button', { name: 'Its prompter, from here' }).click();
  const { beside } = await (await fetch(`${pc.at}api/state`)).json();
  assert.equal((await asked).postDataJSON().machine, beside[0].id);

  // an Android phone too, by its PIN
  assert.ok((await send(pc.at, 'api/join', { address: `127.0.0.1:${android.port}`, pin: '5150' })).ok);
  await tile('Android phone').waitFor();
  assert.equal(await tiles().then((x) => x.length), 4);
  assert.equal(await page.locator('.link').getAttribute('title'), '3 machines connected');
  for (const [size, width, height] of [['wide', 1920, 1080], ['laptop', 1280, 720], ['ipad', 744, 1133], ['pi', 800, 480], ['phone', 390, 844], ['small-phone', 320, 568]]) {
    await page.setViewportSize({ width, height });
    await wait(150);
    const over = await page.evaluate(() => [...document.querySelectorAll('.quick *')].filter((e) => { const b = e.getBoundingClientRect(); return b.width && (b.right > innerWidth + 1 || e.matches('span:not([class]),small') && e.scrollWidth > e.clientWidth + 1); }).map((e) => e.outerHTML.slice(0, 90)));
    assert.deepEqual(over, [], size);
    assert.ok(await tile('iPad').isVisible(), `${size}: the machines can be picked`);
    await page.screenshot({ path: join(pictures, `four-${size}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1360, height: 860 });

  // a device that asks on the iPad can be let in from here
  const guest = await (await send(`http://${near}:${ipad.port}/`, 'api/ask', { name: 'Sam’s phone', kind: 'phone' })).json();
  assert.equal(guest.state, 'waiting');
  await page.locator('.asks', { hasText: 'Sam’s phone asks to come in on the iPad' }).getByRole('button', { name: 'Allow' }).click();
  await page.locator('.asks').waitFor({ state: 'detached' });

  // put away, and back again by itself
  ipad.process.kill();
  await page.getByText('Studio isn’t open on the iPad').waitFor({ timeout: 15000 });
  await page.getByText('Run Studio on this iPad').waitFor();
  await page.screenshot({ path: join(pictures, 'closed.png') });
  start('ipad');
  await page.getByRole('button', { name: 'Its cameras' }).waitFor({ timeout: 15000 });
  // the Pi off: it stays in its place
  pi.process.kill();
  await tile('Raspberry Pi').filter({ hasText: 'Studio closed' }).waitFor({ timeout: 15000 });
  await tile('Raspberry Pi').click();
  await page.getByText('Studio isn’t open on the Raspberry Pi').waitFor();
  await page.screenshot({ path: join(pictures, 'studio-closed.png') });

  // busy with somebody else's work, off, and in use while it answers: each says so, and by whom
  const pis = (answer) => page.route('**/api/state?machine=other', answer);
  const since = new Date().setHours(21, 40, 0, 0), using = [{ name: 'Claude on studio-pc', since, last: since + 60e3 }];
  await pis((r) => r.fulfill({ status: 502, json: { error: 'The other machine is on, but too busy to answer just now.', away: 'busy', using } }));
  await tile('Raspberry Pi').filter({ hasText: 'Busy' }).waitFor();
  await page.getByText(/too busy to answer just now\. Claude on studio-pc has been using it since/).waitFor();
  assert.equal(await page.locator('.link').getAttribute('title'), 'Other machine busy');
  await page.screenshot({ path: join(pictures, 'busy.png') });
  await page.unroute('**/api/state?machine=other');
  await pis((r) => r.fulfill({ status: 502, json: { error: "The other machine isn't answering.", away: 'off', using } }));
  await tile('Raspberry Pi').filter({ hasText: 'Not answering' }).waitFor();
  await page.getByText('Claude on studio-pc was using it at').waitFor();
  await page.unroute('**/api/state?machine=other');
  start('pi');
  await tile('Raspberry Pi').filter({ hasText: 'On' }).waitFor({ timeout: 15000 });
  // its batteries say whose they are, and are at the top of this computer's page only when low
  const batteries = [{ name: 'V-lock', percent: 82, charging: false }, { name: 'Pi', percent: 9, charging: false, level: 'critical' }];
  await pis(async (r) => { const response = await r.fetch(), json = await response.json(); json.using = using; json.status.batteries = batteries; await r.fulfill({ response, json }); });
  await page.locator('.status .st.far').waitFor();
  assert.deepEqual(await page.locator('.status .cell').locator('..').evaluateAll((all) => all.map((x) => x.title)), ['Pi: own battery: 9%']);
  await tile('Raspberry Pi').filter({ hasText: 'In use' }).waitFor();
  await page.getByText('V-lock 82%. Its own battery 9%').waitFor();
  await page.screenshot({ path: join(pictures, 'in-use.png') });
  for (const width of [1280, 1024, 800, 390]) {
    await page.setViewportSize({ width, height: 800 });
    await wait(100);
    const over = await page.evaluate(() => { const all = [...document.querySelectorAll('.top .brand, .status > *, .tools .b')].map((x) => x.getBoundingClientRect()).filter((r) => r.width); return all.some((r) => r.right > innerWidth + 1) || all.some((r, i) => all.slice(i + 1).some((q) => r.left < q.right - 1 && q.left < r.right - 1 && r.top < q.bottom - 1 && q.top < r.bottom - 1)); });
    await page.screenshot({ path: join(pictures, `far-battery-${width}.png`) });
    assert.ok(!over, `${width} wide: the top fits`);
  }
  await page.setViewportSize({ width: 1360, height: 860 });
  await page.unroute('**/api/state?machine=other');

  // Settings lists them, and takes one off
  await page.locator('[data-do=page][data-to=settings]').locator('visible=true').first().click();
  await page.locator('[data-do=entry][data-to=devices]').locator('visible=true').first().click();
  await page.getByRole('button', { name: 'Take Android phone off' }).waitFor();
  await page.screenshot({ path: join(pictures, 'settings.png'), fullPage: true });
  await page.getByRole('button', { name: 'Take Android phone off' }).click();
  await page.getByRole('button', { name: 'Take Android phone off' }).waitFor({ state: 'detached' });
  assert.equal((await (await fetch(`${pc.at}api/state`)).json()).beside.length, 1);

  // Add a device, Tablet: the browser way, and one with a Studio of its own
  await page.locator('[data-do=page][data-to=home]').locator('visible=true').first().click();
  await page.locator('.top .add-home').click();
  await page.getByRole('button', { name: 'Tablet', exact: true }).click();
  await page.getByRole('heading', { name: 'Or with Studio running on it' }).waitFor();
  await page.screenshot({ path: join(pictures, 'add-tablet.png') });
  assert.deepEqual(errors, []);

  // and the iPad's own Home
  const own = await (await browser.newContext({ viewport: { width: 1133, height: 744 }, deviceScaleFactor: 2 })).newPage();
  await own.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  await own.goto(ipad.at);
  await own.locator('.quick .near', { hasText: 'studio-pc' }).waitFor();
  await own.screenshot({ path: join(pictures, 'on-the-ipad.png') });
  console.log(`A Pi, a computer, an iPad and an Android phone. Pictures in ${pictures}`);
} finally {
  await browser.close();
  for (const m of Object.values(running)) m.process.kill();
  for (const s of parts) s.close();
  await wait(300);
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
}
