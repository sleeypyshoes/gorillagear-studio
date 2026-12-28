// An interview with a guest who comes by the meeting point: the real one (internal/meet/worker.js), run here as Cloudflare runs it.
// They get in, talk, are recorded, and the recording goes straight across to the call screen, also after the call, with the call
// screen closed and opened again.
//   node internal/hub/interview-away.test.mjs <the hub, built> [folder for pictures]      It needs: npm install miniflare@4, and MINIFLARE to say in which folder
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const need = createRequire(process.env.MINIFLARE ? join(process.env.MINIFLARE, 'x.js') : import.meta.url), { Miniflare } = need('miniflare');
const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview-away')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-away-')), port = 8391, home = `http://127.0.0.1:${port}`, meetPort = 8392, SECRET = 'a-secret-of-this-studio';
const studio = join(dir, 'studio'), shoots = join(dir, 'shoots');
for (const d of [join(studio, 'interviews'), shoots]) mkdirSync(d, { recursive: true });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
writeFileSync(join(studio, 'interviews', 'meeting.json'), JSON.stringify({ url: `http://127.0.0.1:${meetPort}`, secret: SECRET, name: 'x', account: 'Sam’s account', account_id: 'x' }));

const point = new Miniflare({ port: meetPort, host: '127.0.0.1', modules: [{ type: 'ESModule', path: 'worker.js', contents: readFileSync(new URL('../meet/worker.js', import.meta.url), 'utf8') }],
  compatibilityDate: '2026-01-01', durableObjects: { ROOMS: { className: 'Room', useSQLite: true } }, bindings: { SECRET } });
await point.ready;
const there = `http://127.0.0.1:${meetPort}`;
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const until = async (what, is, most = 20000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await wait(200); } };
const service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit' });
await until('the hub answers', () => fetch(`${home}/api/ping`).then((r) => r.ok, () => false));
const get = () => fetch(`${home}/api/interview`).then((r) => r.json());
const post = async (path, json) => { const r = await fetch(`${home}/api/interview${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(json) }); if (!r.ok) throw new Error((await r.json()).error); };
const errors = [];
const watch = (page, who) => { page.setDefaultTimeout(15000); page.on('dialog', (d) => d.accept()); page.on('pageerror', (e) => errors.push(`${who}: ${e.message}`)); page.on('console', (m) => /Content Security|across|call /.test(m.text()) && m.type() !== 'log' && errors.push(`${who}: ${m.text()}`)); return page; };
const picture = (page, name) => page.screenshot({ path: join(pictures, `${name}.png`) });
const browser = await chromium.launch({ args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required'] });
try {
  // The meeting point by itself
  const nobody = `${there}/i/${'A'.repeat(20)}`;
  assert.equal((await fetch(nobody)).status, 503);
  assert.match(await (await fetch(nobody)).text(), /Studio isn’t there yet/);
  assert.equal((await fetch(`${nobody}/welcome`)).status, 503);
  assert.equal((await fetch(`${there}/api/state`)).status, 404);
  assert.equal((await fetch(`${there}/studio-line/${'A'.repeat(20)}`, { headers: { Authorization: 'Bearer wrong' } })).status, 403);

  const page = watch(await browser.newPage({ viewport: { width: 1280, height: 900 } }), 'studio');
  await page.goto(home);
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await page.click('[data-do=ivmeet]');
  await page.waitForSelector('#iv-key');
  await picture(page, '1-set-up');
  await page.click('[data-do=ivmeetback]');
  await page.fill('#iv-name', 'Winter rides');
  await page.fill('#iv-host', 'Sam');
  await page.click('[data-do=ivaway][data-on=false]');
  await page.waitForSelector('[data-on=false][aria-pressed=true]');
  await page.click('[data-do=ivaway][data-on=true]');
  assert.equal(await page.inputValue('#iv-name'), 'Winter rides', 'what was typed is still there');
  await picture(page, '2-new');
  await page.click('text=Make the link');
  const link = await page.textContent('#iv-link');
  assert.match(link, new RegExp(`^${there}/i/[A-Z2-7]{20}$`));
  await until('the line is open', async () => (await fetch(`${link}/welcome`)).ok);
  await picture(page, '3-link');

  // Only the guest's side can be asked for there
  const key = link.split('/').at(-1), json = { 'Content-Type': 'application/json' };
  for (const path of ['/studio/interview.html', '/host/state', `/i/${'B'.repeat(20)}/studio/guest.js`]) assert.notEqual((await fetch(there + path)).status, 200, path);
  assert.notEqual((await fetch(`${link}/pieces/guest-1-abcdef/0`, { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: 'x' })).status, 200);
  assert.equal((await fetch(`${link}/news?page=x`)).status, 403);
  assert.equal((await fetch(`${link}/join`, { method: 'POST', headers: json, body: JSON.stringify({ name: 'x'.repeat(200000) }) })).status, 413);
  assert.equal((await fetch(`${link}/join`, { method: 'POST', headers: { ...json, Origin: 'https://evil.example' }, body: JSON.stringify({ name: 'Eve', agreed: true }) })).status, 403);

  const mine = await browser.newContext({ viewport: { width: 1280, height: 800 } }); // the same browser each time, with what it has saved
  const openGlass = async () => { const g = watch(await mine.newPage(), 'glass'); await g.goto(`${home}/interview.html`); return g; };
  let glass = await openGlass();
  await glass.waitForSelector('#go:not([disabled])');
  await glass.click('#go');

  const theirs = await browser.newContext({ viewport: { width: 390, height: 780 } });
  const g = watch(await theirs.newPage(), 'guest');
  await g.goto(link);
  await g.waitForSelector('#join');
  await g.evaluate(() => document.fonts.ready);
  await picture(g, '4-guest');
  await g.fill('#name', 'Alex');
  await g.check('#agree');
  await g.click('#go');
  await until('they knock', async () => (await get()).interview.phase === 'knocking');
  await post('/do', { do: 'letin' });
  const moving = (p) => p.waitForFunction(() => { const v = document.getElementById('them'); return v.videoWidth > 0 && !v.paused && v.currentTime > 0.5 && !v.hidden; });
  await Promise.all([moving(glass), moving(g)]);
  await post('/do', { do: 'record' });
  const guests = async () => (await get()).interview.recordings.find((r) => r.who === 'guest');
  await until('pieces come across', async () => (await guests())?.have > 2);
  await picture(g, '5-call');

  // The call screen goes, and with it the way across. The guest records on.
  await glass.close({ runBeforeUnload: false });
  await wait(4000);
  const had = (await guests()).have;
  await wait(5000);
  assert.ok((await guests()).have <= had + 1, 'nothing takes it now');
  glass = await openGlass();
  await glass.waitForSelector('#go:not([disabled])');
  await glass.click('#go');
  await until('it goes on', async () => (await guests()).have > had + 3, 30000);
  await moving(g);

  // The call ends with some of it still to come, and the call screen closed
  await glass.close({ runBeforeUnload: false });
  await wait(6000);
  await post('/do', { do: 'end' });
  await g.getByText('Thank you, Alex').waitFor();
  await until('the guest is told what it waits for', async () => /Waiting for Sam’s call screen/.test(await g.textContent('#keep')));
  await picture(g, '6-waiting');
  await page.waitForSelector('text=Your call screen is closed');
  await picture(page, '7-screen-closed');
  glass = await openGlass(); // no camera to choose this time: it only takes the rest
  await until('all of the guest’s is here', async () => (await guests()).done, 40000);
  await g.getByText('You can close this tab now').waitFor();
  await picture(glass, '8-after');
  await picture(g, '9-done');
  const folder = join(shoots, readdirSync(shoots)[0]);
  const film = join(folder, 'Guest', 'Guest 1.mp4');
  const probe = spawnSync('ffmpeg', ['-v', 'error', '-i', film, '-f', 'null', '-'], { encoding: 'utf8' });
  if (!probe.error) assert.equal(probe.stderr.split('\n').filter((l) => l && !/non monotonically/.test(l)).join('\n'), '', 'it plays to the end');
  await until('the meeting point is let go of', async () => (await fetch(`${link}/welcome`)).status === 503);
  assert.deepEqual(errors, []);
  console.log(`A guest from anywhere works. Pictures are in ${pictures}`);
} catch (e) {
  console.log(JSON.stringify((await get().catch(() => ({}))).interview, null, 1), errors);
  throw e;
} finally {
  await browser.close();
  service.kill();
  await point.dispose();
  rmSync(dir, { recursive: true, force: true });
}
