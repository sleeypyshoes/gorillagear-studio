// The call screen with a camera that never starts, as another program's virtual one may not: Ready can be pressed without it, another
// choice works straight away, and a virtual camera isn't chosen by itself. And what a guest reads before they are let in.
//   node internal/hub/interview-stuck.test.mjs <the hub, built> [folder for pictures]
// The camera is a pipe that nobody writes to, so not on Windows.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { closeSync, constants, mkdirSync, mkdtempSync, openSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview-stuck')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-stuck-')), port = 8397, home = `http://127.0.0.1:${port}`, studio = join(dir, 'studio'), shoots = join(dir, 'shoots');
for (const d of [studio, shoots]) mkdirSync(d, { recursive: true });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const until = async (what, is, most = 25000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await wait(200); } };

const cam = join(dir, 'cam.y4m'), pipe = join(dir, 'pipe'), good = join(dir, 'good');
const [w, h] = [320, 240];
writeFileSync(good, Buffer.concat([Buffer.from(`YUV4MPEG2 W${w} H${h} F10:1 Ip A1:1 C420jpeg\n`), ...Array(10).fill(Buffer.concat([Buffer.from('FRAME\n'), Buffer.alloc(w * h * 1.5, 128)]))]));
assert.equal(spawnSync('mkfifo', [pipe]).status, 0);
const camera = (to) => { symlinkSync(to, `${cam}.new`); renameSync(`${cam}.new`, cam); };
camera(good);

const service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit', env: { ...process.env, STUDIO_GUEST_PAGE: `${home}/none/` } });
const browser = await chromium.launch({ args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', `--use-file-for-fake-video-capture=${cam}`] });
let glass;
try {
  await until('the hub answers', () => fetch(`${home}/api/ping`).then((r) => r.ok, () => false));
  const get = () => fetch(`${home}/api/interview`).then((r) => r.json());
  const post = async (path, json) => { const r = await fetch(`${home}/api/interview${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(json) }); if (!r.ok) throw new Error((await r.json()).error); };
  await post('/invite', { name: 'Test', host: 'Sam', guest: 'Jo', questions: [] });
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, permissions: ['camera', 'microphone'] });
  // The camera's name is made up. The list is remembered, as this pipe would hold up the looking for cameras too, which a real one doesn't.
  await context.addInitScript(() => {
    const real = MediaDevices.prototype.enumerateDevices;
    MediaDevices.prototype.enumerateDevices = async function () {
      const kept = sessionStorage.getItem('devices');
      if (kept) return JSON.parse(kept);
      const list = (await real.call(this)).map((d) => ({ kind: d.kind, deviceId: d.deviceId, label: d.kind === 'videoinput' ? 'OBS Virtual Camera' : d.label }));
      sessionStorage.setItem('devices', JSON.stringify(list));
      return list;
    };
  });
  glass = await context.newPage();
  await glass.goto(`${home}/interview.html`);
  await glass.waitForSelector('#go:not([disabled])');
  assert.equal(await glass.inputValue('#cam'), 'none', 'a virtual camera is only used when it is chosen');
  await glass.getByText('Only your voice is recorded here').waitFor();

  await glass.selectOption('#cam', { label: 'OBS Virtual Camera' });
  await glass.getByText('Your picture is recorded here too').waitFor();
  await until('its picture', () => glass.evaluate(() => document.getElementById('see').videoWidth > 0));
  await glass.selectOption('#cam', 'none');
  await glass.waitForSelector('#go:not([disabled])');

  camera(pipe);
  await glass.selectOption('#cam', { label: 'OBS Virtual Camera' });
  await glass.getByText('Starting the camera').waitFor();
  await glass.waitForSelector('#go[disabled]');
  await glass.screenshot({ path: join(pictures, '1-starting.png') });
  await glass.getByText('OBS Virtual Camera isn’t sending a picture').waitFor({ timeout: 15000 });
  await glass.waitForSelector('#go:not([disabled])');
  await glass.screenshot({ path: join(pictures, '2-without.png') });

  // As it was on 29 December: another choice while the camera is still being waited for
  await glass.reload();
  await glass.getByText('Starting the camera').waitFor();
  await glass.selectOption('#cam', 'none');
  await glass.waitForSelector('#go:not([disabled])', { timeout: 5000 });
  await glass.click('#go');
  await until('the call screen is ready', async () => (await get()).interview.screen);
  console.log(`A camera that never starts holds nothing up. Pictures are in ${pictures}`);
} catch (e) {
  await glass?.screenshot({ path: join(pictures, 'failed.png') }).catch(() => {});
  throw e;
} finally {
  const free = openSync(pipe, constants.O_RDWR | constants.O_NONBLOCK); // the browser may be waiting for it
  await Promise.race([browser.close(), wait(5000)]);
  closeSync(free);
  service.kill();
  rmSync(dir, { recursive: true, force: true });
}
process.exit();
