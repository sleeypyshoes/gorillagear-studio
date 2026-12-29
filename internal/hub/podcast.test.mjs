// A podcast in one room, in a real browser, with small stand-ins for PiPrompter and Multicam: set it up, record, mark chapters,
// and what there is afterwards, on a computer and on a phone.
//   node internal/hub/podcast.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'podcast')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-podcast-')), port = 8405, home = `http://127.0.0.1:${port}`, shoots = join(dir, 'shoots');
mkdirSync(join(dir, 'apps'));
mkdirSync(shoots);
writeFileSync(join(dir, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));

const asked = [];
const room = { on: false, people: [], recording: null, mix: {} };
const switcher = { auto: false, camera_id: 'a' };
const dot = Buffer.from('/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wAALCAABAAEBAREA/8QAFAABAAAAAAAAAAAAAAAAAAAAA//EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEAAD8AN//Z', 'base64');
const prompter = (path, send) => {
  const what = path.split('/').pop();
  if (what === 'open') Object.assign(room, { on: true, people: send.people });
  if (what === 'close') Object.assign(room, { on: false, people: [] });
  if (what === 'record') room.recording = { folder: send.folder, take: send.take, at: Date.now() / 1000 };
  if (what === 'mix') { room.mix = { folder: send.folder, state: 'done', file: `${send.name}.m4a`, seconds: 9 }; writeFileSync(join(send.folder, `${send.name}.m4a`), 'sound'); }
  if (what === 'stop') {
    const { at, take } = room.recording, seconds = Date.now() / 1000 - at;
    room.recording = null;
    return { files: room.people.map((p) => ({ name: p.name, file: `${p.name} mic/${p.name} mic ${take}.wav`, seconds, started: at, problem: '' })) };
  }
  return { ...room, devices: [{ name: 'Webcam', label: 'Webcam', inputs: 1 }, { name: 'Box (hw:1)', label: 'Box', inputs: 4 }], people: room.people.map((p, i) => ({ ...p, level: i ? -55 : -18, too_loud: false, talking: !i })) };
};
const multicam = (path, send) => {
  if (path === '/api/switch') Object.assign(switcher, { camera_id: send.camera_id });
  if (path === '/api/switcher' && send) switcher.auto = send.auto;
  if (path === '/api/record_all') return { errors: { a: null } };
  return { switcher, cameras: ['a', 'b', 'wide'].map((id) => ({ id, name: `Camera ${id}`, enabled: true, state: { connected: true } })) };
};
const app = (id, name, at, does) => {
  writeFileSync(join(dir, 'apps', `${id}.json`), JSON.stringify({ id, name, kind: 'app', serves: { port: at, page: '/' }, launch: [process.execPath] }));
  return createServer(async (q, r) => {
    let text = '';
    for await (const x of q) text += x;
    const path = q.url.split('?')[0], send = text ? JSON.parse(text) : null;
    if (send) asked.push([path, send]);
    if (/^\/(snapshot|stream)\//.test(path)) { const moving = path.startsWith('/stream'); r.setHeader('Content-Type', moving ? 'multipart/x-mixed-replace; boundary=x' : 'image/jpeg'); if (moving) r.write('--x\r\nContent-Type: image/jpeg\r\n\r\n'); r.write(dot); if (moving) r.write('\r\n--x\r\n'); else r.end(); return; }
    r.setHeader('Content-Type', 'application/json');
    r.end(JSON.stringify(path === '/api/ping' ? { suite: 1, id, busy: [] } : does(path, send)));
  }).listen(at, '127.0.0.1');
};
const apps = [app('piprompter', 'PiPrompter', 8406, prompter), app('multicam', 'Multicam', 8407, multicam)];
const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
const browser = await chromium.launch();
const errors = [];
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 860 } });
  page.setDefaultTimeout(8000);
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => m.type() === 'error' && /Content Security/.test(m.text()) && errors.push(m.text()));
  for (let i = 0; ; i++) { try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-near="1"]');
  await page.click('[data-do=podroom]');
  await page.waitForSelector('#pn-2');
  assert.equal(await page.inputValue('#pod-dev'), 'Box (hw:1)', 'the one with the most inputs');
  await page.fill('#pn-1', 'Sam');
  await page.fill('#pn-2', 'Alex'); // typed before the first one has been answered
  await page.fill('#pod-name', 'Winter rides');
  await page.fill('#pod-q', 'How did it start?\nWhere next?');
  await page.click('[data-do=podmore]');
  await page.waitForSelector('#pn-3');
  await page.selectOption('#pm-3', '1'); // they share Sam's
  await page.getByText('Shares a mic with Sam, so they’re in one file.').waitFor();
  assert.deepEqual(room.people.map((p) => [p.name, p.channel]), [['Sam and Person 3', 1], ['Alex', 2]]);
  await page.selectOption('#pm-1-2', '3');
  await page.waitForSelector('#pn-3');
  await page.click('[aria-label="Remove Person 3"]');
  await page.waitForSelector('#pn-3', { state: 'detached' });
  await page.click('[data-what=music]');
  await page.setInputFiles('#pod-music', { name: 'Our theme.wav', mimeType: 'audio/wav', buffer: Buffer.from('music') });
  await page.getByText('Our theme.wav').waitFor();
  await page.waitForFunction(() => parseInt(document.querySelector('#row-1 .lv i').style.width) > 50);
  await page.screenshot({ path: join(pictures, '1-set-up.png'), fullPage: true });

  await page.click('[data-do=podgo]:not([disabled])');
  for (let i = 0; !switcher.auto && i < 50; i++) await new Promise((ok) => setTimeout(ok, 100)); // the click doesn't wait for Studio
  assert.equal(switcher.auto, true, 'Auto from the start');
  await page.click('[data-what=record]:not([disabled])');
  await page.waitForSelector('[data-what=stop]');
  assert.deepEqual(room.people.map((p) => [p.name, p.channel, p.camera]), [['Sam', 1, 'a'], ['Alex', 2, 'b']]);
  await page.waitForTimeout(1200);
  await page.click('[data-do=podask][data-at="0"]');
  await page.getByText('Chapter 2: How did it start?').waitFor();
  await page.click('#cam-wide');
  await page.waitForFunction(() => document.getElementById('pod-big').src.endsWith('/wide'));
  await page.click('[data-do=podauto]:has-text("Me")');
  await page.waitForSelector('[data-do=podauto][aria-pressed=true]:has-text("Me")');
  await page.click('[data-what=mark]');
  await page.getByText('Chapter 3: Chapter 3').waitFor();
  await page.screenshot({ path: join(pictures, '2-recording.png'), fullPage: true });

  // a producer, on a phone
  const phone = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
  phone.on('pageerror', (e) => errors.push(`phone: ${e.message}`));
  await phone.goto(home);
  await phone.waitForSelector('#showme .sm-card');
  await phone.keyboard.press('Escape');
  await phone.click('[data-do=more]');
  await phone.click('#more [data-to=podcast]');
  await phone.waitForSelector('[data-what=stop]');
  await phone.click('[data-do=podask][data-at="1"]');
  await phone.waitForTimeout(600);
  assert.ok(await phone.evaluate(() => document.documentElement.scrollWidth) <= 390, 'nothing runs off the side');
  await phone.screenshot({ path: join(pictures, '3-phone.png'), fullPage: true });

  await page.click('[data-what=stop]');
  await page.waitForSelector('#pod-sound', { state: 'attached' });
  assert.deepEqual(await page.$$eval('[data-chapter]', (all) => all.map((x) => x.value)), ['Welcome', 'How did it start?', 'Chapter 3', 'Where next?']);
  const mix = asked.findLast(([path]) => path === '/api/room/mix')[1];
  assert.ok(mix.files.length === 2 && mix.chapters.length === 4 && mix.intro.endsWith('Our theme.wav'));
  await page.fill('#ch-2', 'The kit');
  await page.keyboard.press('Tab');
  await page.getByText('You’ve changed something since it was made.').waitFor();
  await page.click('text=Make it again');
  await page.waitForSelector('a[download="Winter rides.m4a"]');
  assert.equal(asked.findLast(([path]) => path === '/api/room/mix')[1].chapters[2].name, 'The kit');
  await page.fill('#ch-2', '');
  await page.keyboard.press('Tab');
  await page.waitForFunction(() => document.querySelectorAll('[data-chapter]').length === 3);
  await page.screenshot({ path: join(pictures, '4-afterwards.png'), fullPage: true });
  assert.deepEqual(asked.filter(([path]) => path === '/api/record_all').map(([, s]) => s.on), [true, false]);
  assert.match(readdirSync(shoots).join(), /^\d{4}-\d\d-\d\d \d{4} Winter rides$/);

  // the same people again, with nothing asked twice
  await page.click('[data-do=podwho]');
  await page.getByText('Sam and Alex in the room, with chapters and your music.').waitFor();
  await page.click('[data-do=podagain]');
  await page.waitForFunction(() => document.getElementById('pn-2')?.value === 'Alex' && !document.getElementById('pod-name').value);
  await page.click('[data-do=podleave]');
  await page.click('[data-near=""]'); // it opens on where they were last time
  await page.click('[data-do=podlink]');
  await page.waitForSelector('#iv-name');

  // an iPad mini, whose own microphone has one input: more people can still be added
  const ipad = await (await browser.newContext({ viewport: { width: 1133, height: 744 }, deviceScaleFactor: 2 })).newPage();
  ipad.setDefaultTimeout(8000);
  ipad.on('pageerror', (e) => errors.push(`ipad: ${e.message}`));
  await ipad.goto(home);
  await ipad.waitForSelector('#showme .sm-card');
  await ipad.keyboard.press('Escape');
  await ipad.click('.rail [data-to=podcast]');
  await ipad.click('[data-near="1"]');
  await ipad.click('[data-do=podroom]');
  await ipad.waitForSelector('#pn-2');
  await ipad.fill('#pn-1', 'Sam');
  await ipad.fill('#pn-2', 'Alex');
  await ipad.selectOption('#pod-dev', 'Webcam');
  await ipad.waitForSelector('#pn-1-2');
  assert.deepEqual([await ipad.inputValue('#pn-1'), await ipad.inputValue('#pn-1-2')], ['Sam', 'Alex'], 'nobody is dropped');
  await ipad.click('[aria-label="Remove Alex"]');
  await ipad.waitForSelector('#pn-1-2', { state: 'detached' });
  await ipad.click('[data-do=podmore]');
  await ipad.waitForSelector('#pod-ways');
  await ipad.screenshot({ path: join(pictures, '5-ipad-ways.png'), fullPage: true });
  await ipad.setViewportSize({ width: 744, height: 1133 });
  await ipad.screenshot({ path: join(pictures, '6-ipad-upright.png'), fullPage: true });
  assert.ok(await ipad.evaluate(() => document.documentElement.scrollWidth) <= 744, 'nothing runs off the side');
  await ipad.setViewportSize({ width: 390, height: 844 });
  await ipad.screenshot({ path: join(pictures, '7-phone-ways.png'), fullPage: true });
  assert.ok(await ipad.evaluate(() => document.documentElement.scrollWidth) <= 390, 'nothing runs off the side');
  await ipad.setViewportSize({ width: 1133, height: 744 });
  await ipad.click('[data-do=podshare]');
  await ipad.fill('#pn-1-2', 'Alex');
  await ipad.keyboard.press('Tab');
  await ipad.getByText('Shares a mic with Alex, so they’re in one file.').waitFor();
  await ipad.screenshot({ path: join(pictures, '8-ipad-shared.png'), fullPage: true });
  await ipad.click('[data-do=podgo]:not([disabled])');
  await ipad.click('[data-what=record]:not([disabled])');
  await ipad.waitForSelector('[data-what=stop]');
  assert.deepEqual(room.people.map((p) => [p.name, p.channel]), [['Sam and Alex', 1]]);
  assert.equal(await ipad.locator('#pod-mics .microw').count(), 1, 'one microphone, once');
  await ipad.click('[data-what=stop]');
  await ipad.getByText('Sam and Alex’s mic').waitFor();
  await ipad.click('[data-do=podwho]');
  await ipad.click('[data-do=podagain]');
  await ipad.waitForSelector('#pn-1-2');
  await ipad.click('[data-do=podmore]');
  await ipad.click('[data-do=podbylink]');
  await ipad.waitForSelector('#iv-name');
  assert.equal(room.on, false, 'the microphone is free for the call');
  assert.deepEqual(errors, []);
  console.log(`A podcast in the room works. Pictures are in ${pictures}`);
} finally {
  await browser.close();
  service.kill();
  for (const a of apps) { a.close(); a.closeAllConnections(); }
  await new Promise((ok) => setTimeout(ok, 300));
  rmSync(dir, { recursive: true, force: true });
}
