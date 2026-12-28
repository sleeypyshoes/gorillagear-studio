// The call on a prompter's own screen, on a machine with no desktop, as a Raspberry Pi: Studio is a service that isn't told of
// the screen, the prompter fills it, and nobody is there to press anything. Linux only; needs cage.
//   node internal/hub/interview-prompter.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview-prompter')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const address = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address;
const dir = mkdtempSync(join(tmpdir(), 'hub-interview-')), port = 8389, home = `http://127.0.0.1:${port}`, studio = join(dir, 'studio'), shoots = join(dir, 'shoots'), run = join(dir, 'run'), bin = join(dir, 'bin');
for (const d of [join(studio, 'apps'), shoots, run, bin]) mkdirSync(d, { recursive: true, mode: 0o700 });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
writeFileSync(join(studio, 'hub.json'), JSON.stringify({ open_to_network: true }));
const until = async (what, is, most = 20000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await new Promise((ok) => setTimeout(ok, 200)); } };

// a prompter, which says when it is asked for its microphone
let busy = [], lent = [];
const prompter = createServer((q, r) => {
  let body = '';
  q.on('data', (d) => { body += d; }).on('end', () => {
    if (q.url === '/api/lend-microphone') lent.push(JSON.parse(body).seconds);
    r.setHeader('Content-Type', q.url.startsWith('/api/') ? 'application/json' : 'text/html');
    r.end(q.url === '/api/ping' ? JSON.stringify({ suite: 1, id: 'piprompter', name: 'PiPrompter', busy }) : q.url.startsWith('/api/') ? '{"free":true}' : '<body style="background:#060;color:#fff;font:90px sans-serif">The script');
  });
}).listen(0, '127.0.0.1');
await new Promise((ok) => prompter.once('listening', ok));
const script = `http://127.0.0.1:${prompter.address().port}/`;
writeFileSync(join(studio, 'apps', 'piprompter.json'), JSON.stringify({ id: 'piprompter', name: 'PiPrompter', kind: 'app', window: { none: true }, serves: { port: prompter.address().port, page: '/', remote: '/remote' }, launch: [], runs_on: ['linux', 'pi'], installed_at: '2026-12-27T00:00:00Z' }));

// the browser Studio finds, with a made-up camera and a way for this test to look in
writeFileSync(join(bin, 'chromium'), `#!/bin/sh\nexec '${chromium.executablePath()}' "$@" --no-sandbox --use-fake-device-for-media-stream --no-proxy-server --remote-debugging-port=9389\n`);
chmodSync(join(bin, 'chromium'), 0o755);
const env = { ...process.env, XDG_RUNTIME_DIR: run, PATH: `${bin}:${process.env.PATH}` };
delete env.DISPLAY;
delete env.WAYLAND_DISPLAY;
const cage = spawn('cage', ['-s', '--', chromium.executablePath(), '--kiosk', '--ozone-platform=wayland', '--no-sandbox', '--no-first-run', `--user-data-dir=${join(dir, 'kiosk')}`, script], { stdio: 'ignore', env: { ...env, WLR_BACKENDS: 'headless', WLR_RENDERER: 'pixman', WLR_LIBINPUT_NO_DEVICES: '1' } });
await until('the prompter’s screen', () => existsSync(join(run, 'wayland-0')));
const service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit', env });
const shot = (name) => execFileSync('grim', [join(pictures, name)], { env: { ...env, WAYLAND_DISPLAY: 'wayland-0' } });
const get = () => fetch(`${home}/api/interview`).then((r) => r.json());
const looking = () => fetch('http://127.0.0.1:9389/json').then((r) => r.ok, () => false);
const args = ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required', '--no-proxy-server'];
const theirs = await chromium.launch({ args }), errors = [];
try {
  await until('the hub answers', () => fetch(`${home}/api/ping`).then((r) => r.ok, () => false));
  const page = await (await theirs.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
  page.on('dialog', (d) => d.accept());
  page.on('pageerror', (e) => errors.push(e.message));
  page.setDefaultTimeout(15000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1')); // no offer of the guide
  await page.goto(home);
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'On the glass');
  await page.fill('#iv-host', 'Sam');
  await page.fill('#iv-questions', 'How did it start?');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  const link = (await page.textContent('#iv-link')).replace(address, '127.0.0.1');
  shot('1-the-script.png');

  busy = ['prompting']; // never over a read
  await page.click('text=On the prompter’s screen');
  await page.getByText('The prompter is in use').waitFor();
  await page.screenshot({ path: join(pictures, '2-refused.png') });
  assert.equal(await looking(), false);
  busy = [];
  await page.click('text=On the prompter’s screen');
  await until('the call screen', looking);
  const seen = await chromium.connectOverCDP('http://127.0.0.1:9389');
  const glass = await until('its page', () => seen.contexts()[0].pages().find((p) => p.url().includes('interview.html')));
  await glass.getByText('Starts by itself').waitFor();
  assert.ok(lent.length > 0 && lent[0] === 20);
  shot('3-it-counts.png');
  await page.getByText('The call screen is open').waitFor({ timeout: 20000 });

  const g = await (await theirs.newContext({ ignoreHTTPSErrors: true, viewport: { width: 390, height: 780 } })).newPage();
  g.setDefaultTimeout(15000);
  await g.goto(link);
  await g.fill('#name', 'Alex');
  await g.check('#agree');
  await g.click('#go');
  await page.click('text=Let them in');
  await glass.waitForFunction(() => document.getElementById('them').currentTime > 0.5);
  await page.getByRole('button', { name: 'Record', exact: true }).click();
  await until('all three come in', async () => (await get()).interview.recordings.filter((r) => r.have > 2).length === 3);
  shot('4-the-guest.png');
  await page.screenshot({ path: join(pictures, '5-the-remote.png') });
  await page.click('text=Stop recording');
  await page.click('text=End the interview');
  await g.getByText('has your whole recording').waitFor();
  await until('it goes by itself', async () => !(await looking()), 30000);
  shot('6-the-script-again.png');
  const [folder] = readdirSync(shoots);
  assert.deepEqual(['Guest', 'Host', 'Call copy'].map((d) => readdirSync(join(shoots, folder, d))), [['Guest 1.mp4'], ['Host 1.mp4'], ['Call copy 1.mp4']]);
  const asked = lent.length;
  await new Promise((ok) => setTimeout(ok, 9000));
  assert.equal(lent.length, asked, 'the prompter has its microphone back');
  assert.deepEqual(errors, []);
  console.log('ok');
} catch (e) {
  shot('failed.png');
  await theirs.contexts()[0]?.pages()[0]?.screenshot({ path: join(pictures, 'failed-page.png') });
  console.error(JSON.stringify(await fetch(`${home}/api/state`).then((r) => r.text()).catch(String)).slice(0, 1500));
  throw e;
} finally {
  await theirs.close();
  service.kill();
  cage.kill();
  prompter.close();
  await new Promise((ok) => setTimeout(ok, 1000));
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}
