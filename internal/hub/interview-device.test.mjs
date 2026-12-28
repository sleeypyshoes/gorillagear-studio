// An interview run from another device than Studio's own, on a machine with no screen, as a Raspberry Pi with only the remote in
// use: the call screen opens on the device in hand, records there, and everything ends up on Studio's machine.
//   node internal/hub/interview-device.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview-device')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const address = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address;
assert.ok(address, 'this needs a network, to come from another address than the machine’s own');
const dir = mkdtempSync(join(tmpdir(), 'hub-interview-')), port = 8387, home = `http://${address}:${port}`, studio = join(dir, 'studio'), shoots = join(dir, 'shoots');
mkdirSync(studio, { recursive: true });
mkdirSync(shoots, { recursive: true });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
writeFileSync(join(studio, 'hub.json'), JSON.stringify({ open_to_network: true }));
const env = { ...process.env };
delete env.DISPLAY;
delete env.WAYLAND_DISPLAY;
const service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit', env });
const until = async (what, is, most = 15000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await new Promise((ok) => setTimeout(ok, 200)); } };
const near = (link) => link.replace(address, '127.0.0.1'); // https by a way that no proxy is in: the call's door is the same one
const get = () => fetch(`http://127.0.0.1:${port}/api/interview`).then((r) => r.json());
const args = ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required', '--no-proxy-server'], errors = [];
const watch = (page, who) => { page.setDefaultTimeout(12000); page.on('dialog', (d) => d.accept()); page.on('pageerror', (e) => errors.push(`${who}: ${e.message}`)); page.on('console', (m) => m.type() === 'error' && /Content Security/.test(m.text()) && errors.push(`${who}: ${m.text()}`)); return page; };
const mine = await chromium.launch({ args }), theirs = await chromium.launch({ args });
try {
  await until('the hub answers', () => fetch(`http://127.0.0.1:${port}/api/ping`).then((r) => r.ok, () => false));
  // the certificate is this machine's own: a person goes past the browser's warning, which is what ignoreHTTPSErrors stands for
  const laptop = await mine.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1280, height: 800 } });
  const page = watch(await laptop.newPage(), 'studio');
  await page.goto(home);
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'From the remote');
  await page.fill('#iv-host', 'Sam');
  await page.fill('#iv-questions', 'How did it start?\nWhat next?');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  const link = await page.textContent('#iv-link');
  await page.screenshot({ path: join(pictures, '1-your-side.png') });
  const way = page.getByText('Open it on this device');
  assert.equal(await way.getAttribute('target'), '_blank');
  const screen = watch(await laptop.newPage(), 'call screen'); // a tab opened by a click would begin before ignoreHTTPSErrors holds in it
  await screen.goto(near(await way.getAttribute('href')));
  assert.match(screen.url(), /^https:.*\/studio\/interview\.html#[A-Z2-7]{26}$/);
  await screen.waitForSelector('#go:not([disabled])');
  await screen.screenshot({ path: join(pictures, '2-setup.png') });
  await screen.click('#go');
  await page.getByText('The call screen is open').waitFor();

  const g = watch(await (await theirs.newContext({ ignoreHTTPSErrors: true, viewport: { width: 390, height: 780 } })).newPage(), 'guest');
  await g.goto(near(link));
  await g.fill('#name', 'Alex');
  await g.check('#agree');
  await g.click('#go');
  await screen.click('text=Let them in');
  const moving = (p) => p.waitForFunction(() => { const v = document.getElementById('them'); return v.videoWidth > 0 && v.currentTime > 0.5 && getComputedStyle(v).visibility === 'visible'; });
  await Promise.all([moving(screen), moving(g)]);
  await screen.keyboard.press('PageDown');
  await screen.waitForFunction(() => document.getElementById('now').textContent === 'What next?');
  await screen.mouse.move(200, 200);
  await screen.click('text=Mirror');
  await screen.waitForSelector('#glass.flip');
  await screen.click('text=Mirror');
  await screen.click('#bar >> text=Record');
  await until('all three come in', async () => (await get()).interview.recordings.filter((r) => r.have > 2).length === 3);
  await screen.screenshot({ path: join(pictures, '3-call.png') });
  await screen.mouse.move(300, 300);
  await screen.click('text=Stop recording');
  await screen.click('#bar >> text=End');
  await g.getByText('has your whole recording').waitFor();
  await until('everything is here', async () => (await get()).interview.waiting === 0);
  await g.close();
  await screen.getByText('Everything is saved').waitFor({ timeout: 25000 });
  assert.equal(await screen.locator('text=Open the recording').count(), 0, 'the folder is on the other machine');
  const [folder] = readdirSync(shoots);
  assert.deepEqual(['Guest', 'Host', 'Call copy'].map((d) => readdirSync(join(shoots, folder, d))), [['Guest 1.mp4'], ['Host 1.mp4'], ['Call copy 1.mp4']]);

  // the next interview has another key: this page's stops working
  const old = screen.url();
  await screen.keyboard.press('Escape'); // it closes, or says that it can be closed if the browser won't let it
  await until('the call screen has closed', async () => screen.isClosed() || screen.getByText('You can close this tab.').isVisible().catch(() => screen.isClosed()));
  await page.click('text=New recording');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'Another');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  await page.getByText('Open it on this device').waitFor();
  const late = watch(await laptop.newPage(), 'an old call screen');
  await late.goto(old);
  await late.waitForSelector('#go:not([disabled])');
  await late.click('#go');
  await late.getByText('This call screen has stopped working').waitFor();
  assert.deepEqual(errors, []);
  console.log('ok');
} catch (e) {
  for (const [i, p] of [...mine.contexts(), ...theirs.contexts()].flatMap((c) => c.pages()).entries()) await p.screenshot({ path: join(pictures, `failed-${i}.png`) }).catch(() => {});
  console.error(errors.join('\n'), JSON.stringify((await get().catch(() => ({}))).interview));
  throw e;
} finally {
  await mine.close();
  await theirs.close();
  service.kill();
  rmSync(dir, { recursive: true, force: true });
}
