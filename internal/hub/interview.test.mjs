// A whole interview, in two real browsers with made-up cameras: invite, let in, talk, record, lose the connection, close the
// guest's browser, come back, and end with every recording whole.
//   node internal/hub/interview.test.mjs <the hub, built> [folder for pictures] [a folder to do it in, which is kept]
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview'), keep] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = keep || mkdtempSync(join(tmpdir(), 'hub-interview-')), port = 8385, home = `http://127.0.0.1:${port}`;
const studio = join(dir, 'studio'), shoots = join(dir, 'shoots');
mkdirSync(studio, { recursive: true });
mkdirSync(shoots, { recursive: true });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const until = async (what, is, most = 15000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await wait(200); } };
let service;
const start = async () => {
  service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit' });
  await until('the hub answers', () => fetch(`${home}/api/ping`).then((r) => r.ok, () => false));
};
const stop = () => new Promise((ok) => { service.once('exit', ok); service.kill(); });
const get = () => fetch(`${home}/api/interview`).then((r) => r.json());
const post = async (path, json) => { const r = await fetch(`${home}/api/interview${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(json) }); if (!r.ok) throw new Error((await r.json()).error); };
// HOST_WAV, HOST_Y4M, GUEST_WAV and GUEST_Y4M: files for the made-up microphones and cameras
const files = (who) => [['WAV', 'audio'], ['Y4M', 'video']].filter(([kind]) => process.env[`${who}_${kind}`]).map(([kind, what]) => `--use-file-for-fake-${what}-capture=${process.env[`${who}_${kind}`]}`);
const args = ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required'];
const errors = [];
const watch = (page, who) => { page.setDefaultTimeout(12000); page.on('pageerror', (e) => errors.push(`${who}: ${e.message}`)); page.on('console', (m) => m.type() === 'error' && /Content Security/.test(m.text()) && errors.push(`${who}: ${m.text()}`)); return page; };
const picture = (page, name) => page.screenshot({ path: join(pictures, `${name}.png`) });

await start();
const mine = await chromium.launch({ args: [...args, ...files('HOST')] });
const profile = join(dir, 'guest-browser');
const guestBrowser = () => chromium.launchPersistentContext(profile, { ignoreHTTPSErrors: true, args: [...args, ...files('GUEST')], viewport: { width: 390, height: 780 } });
let guest, cameras;
try {
  const page = watch(await mine.newPage({ viewport: { width: 1280, height: 860 } }), 'studio');
  page.on('dialog', (d) => d.accept());
  await page.goto(home);
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await post('/invite', { name: 'Made by Claude', host: 'Sam', questions: [] }); // one made elsewhere: its link shows here, whatever this page was in the middle of
  await page.waitForSelector('#iv-link');
  await post('/do', { do: 'close' });
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'Winter rides');
  await page.fill('#iv-host', 'Sam');
  await page.fill('#iv-questions', 'How did it start?\n\nWhat made you ride across Wales in January?\nWhat would you pack differently?');
  await page.waitForTimeout(2500); // typing outlives a refresh
  await picture(page, '1-new');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  const shown = await page.textContent('#iv-link'), link = shown.replace(/[\d.]+(?=:)/, '127.0.0.1'); // this machine, by a way no proxy is in
  assert.match(shown, /^https:\/\/[\d.]+:\d+\/i\/[A-Z2-7]{20}$/);
  await picture(page, '2-link');

  // the host's end
  const glass = watch(await mine.newPage({ viewport: { width: 1280, height: 800 } }), 'glass');
  const asked = [];
  glass.on('dialog', (d) => { asked.push(d.message()); d.accept(); });
  await glass.goto(`${home}/interview.html`);
  await glass.waitForSelector('#go:not([disabled])');
  await picture(glass, '3-setup');
  await until('it is known to be open, though not ready', async () => { const s = await get(); return s.getting_ready && !s.interview.screen; });
  await page.getByText('Press Ready on it').waitFor();
  assert.ok(await glass.isVisible('#setup [data-do=close]'));
  await glass.keyboard.press('Escape'); // out of it before the call. A tab that no page opened can't close itself, so it goes to Studio
  await glass.waitForURL(/#podcast/);
  await until('it is known to be closed', async () => !(await get()).getting_ready);
  await glass.goto(`${home}/interview.html`);
  await glass.waitForSelector('#go:not([disabled])');
  await glass.check('#phones');
  await glass.waitForSelector('#go:not([disabled])');
  await glass.click('#go');
  await until('the call screen is there', async () => (await get()).interview.screen);

  // the guest. A person is warned about the certificate first and goes on, which is what ignoreHTTPSErrors stands for
  guest = await guestBrowser();
  let g = watch(await guest.newPage(), 'guest');
  await g.goto(link);
  await g.waitForSelector('#join');
  assert.ok(await g.isDisabled('#go'));
  await g.fill('#name', 'Alex');
  assert.ok(await g.isDisabled('#go'), 'not without agreeing');
  await g.check('#phones');
  await g.check('#agree');
  await picture(g, '4-guest-join');
  await g.click('#go');
  await g.getByText('Sam will let you in').waitFor();
  assert.equal((await get()).interview.phase, 'knocking');

  // the link lets nobody else in
  const stranger = await mine.newContext({ ignoreHTTPSErrors: true });
  const s = await stranger.newPage();
  await s.goto(link);
  await s.getByText('Someone has joined already').waitFor();
  await stranger.close();

  await page.getByText('Alex is here').waitFor();
  await picture(page, '5-knock');
  await page.click('text=Let them in');
  const moving = (p) => p.waitForFunction(() => { const v = document.getElementById('them'); return v.videoWidth > 0 && !v.paused && v.currentTime > 0.5 && getComputedStyle(v).visibility === 'visible' && !v.hidden; });
  await Promise.all([moving(glass), moving(g)]);
  assert.equal(await glass.textContent('#now'), 'How did it start?');
  await glass.mouse.move(310, 310);
  await glass.click('#bar [data-do=close]'); // and out of it during the call, where it asks first
  await glass.waitForURL(/#podcast/);
  assert.match(asked.at(-1), /Alex can’t see or hear you/);
  await glass.goto(`${home}/interview.html`);
  await glass.waitForSelector('#go:not([disabled])');
  await glass.click('#go');
  await Promise.all([moving(glass), moving(g)]);
  await glass.keyboard.press('PageDown');
  await glass.waitForFunction(() => document.getElementById('now').textContent.startsWith('What made you'));
  assert.equal(await glass.textContent('#next'), 'Next: What would you pack differently?');
  await page.click('[data-do=ivmirror]');
  await glass.waitForSelector('#glass.flip');

  // nothing of the questions ever gets to the guest
  const heard = [];
  g.on('response', async (r) => heard.push(await r.text().catch(() => '')));

  // a producer, on a phone of their own
  const producer = watch(await (await mine.newContext({ viewport: { width: 390, height: 844 } })).newPage(), 'producer');
  await producer.goto(home);
  await producer.waitForSelector('#showme .sm-card');
  await producer.keyboard.press('Escape');
  await producer.click('.low [data-do=more]');
  await producer.click('[data-to=podcast]:visible');
  await producer.fill('#iv-message', 'Ask about the crash');
  await producer.waitForTimeout(2500); // typing outlives a refresh
  await producer.click('text=Show it');
  await glass.waitForFunction(() => document.getElementById('note').textContent === 'Ask about the crash');
  assert.equal(await producer.inputValue('#iv-message'), '');
  await picture(glass, '6-glass-message');
  await producer.locator('#iv-message').scrollIntoViewIfNeeded();
  await picture(producer, '6-producer');
  await glass.keyboard.press('PageDown'); // going on takes it off
  await glass.waitForFunction(() => document.getElementById('note').textContent === '' && document.getElementById('now').textContent.startsWith('What would you pack'));
  await producer.click('text=Wrap up');
  await glass.waitForFunction(() => document.getElementById('note').textContent === 'Wrap up');
  await producer.click('text=Take it off');
  await glass.waitForFunction(() => document.getElementById('note').textContent === '');
  await producer.context().close();

  await glass.mouse.move(300, 300);
  await glass.click('text=Record');
  await g.getByText('You’re being recorded').waitFor();
  await until('pieces come in', async () => (await get()).interview.recordings.filter((r) => r.have > 1).length === 3);
  await glass.waitForTimeout(4500);
  await picture(glass, '6-glass');
  // the buttons are never over the question, at any size, and it always says that it's recording
  for (const [width, height] of [[1280, 800], [1920, 1080], [900, 500], [780, 390], [390, 780]]) {
    await glass.setViewportSize({ width, height });
    await glass.mouse.move(200, 100 + height % 7);
    await glass.waitForTimeout(400);
    const at = await glass.evaluate(() => { const box = (id) => document.getElementById(id).getBoundingClientRect(); return { words: box('ask').bottom, top: box('ask').top, bar: box('bar').top, time: getComputedStyle(document.getElementById('time')).display }; });
    assert.ok(at.words <= at.bar && at.top > 0, `${width}x${height}: ${JSON.stringify(at)}`);
    assert.notEqual(at.time, 'none');
    await picture(glass, `6-glass-${width}`);
  }
  await glass.setViewportSize({ width: 1280, height: 800 });
  await until('each end says how it is', async () => { const i = (await get()).interview; return i.guest_health?.camera && i.guest_health.frames_a_second > 10 && i.host_health?.microphone; });
  assert.match(await g.textContent('#sent'), /^[1-9]\d* seconds of/);
  await picture(g, '7-guest-call');
  await picture(page, '8-recording');

  // Studio goes away for a while: both ends record on, and the rest comes when it's back
  await stop();
  await wait(7000);
  const before = JSON.parse(readFileSync(join(studio, 'interviews', 'interview.json'))).recordings.find((r) => r.who === 'guest').have;
  assert.match(await g.textContent('#how'), /being recorded/);
  await start();
  await until('what was missed is sent', async () => (await get()).interview.recordings.find((r) => r.who === 'guest').have > before + 3);
  await Promise.all([moving(glass), moving(g)]);

  // the guest's browser is ended from outside, and opened again
  await g.route('**/pieces/**', (r) => r.abort()); // with some of it not sent yet
  await wait(5000);
  const pid = spawnSync('pgrep', ['-f', `user-data-dir=${profile}`]).stdout.toString().split('\n').filter(Boolean);
  pid.forEach((p) => { try { process.kill(Number(p), 'SIGKILL'); } catch { /* went with another */ } });
  await glass.getByText('Alex has dropped out').waitFor();
  rmSync(join(profile, 'SingletonLock'), { force: true });
  await guest.close().catch(() => {});
  guest = await guestBrowser();
  g = watch(await guest.newPage(), 'guest again');
  g.on('response', async (r) => heard.push(await r.text().catch(() => '')));
  await g.goto(link);
  await g.click('#again');
  await g.getByText('You’re being recorded').waitFor();
  await Promise.all([moving(glass), moving(g)]);
  await until('the first part is all here', async () => (await get()).interview.recordings.filter((r) => r.who === 'guest' && r.done && r.cut).length === 1);
  await wait(5000);

  await page.click('text=Stop recording');
  await g.getByText('Not recording').waitFor();
  await page.click('text=End the interview');
  await g.getByText('has your whole recording').waitFor();
  await picture(g, '9-guest-thanks');
  assert.ok(!(await g.isVisible('#save')), 'nothing to save when it has all been sent');
  await until('everything is here', async () => (await get()).interview.waiting === 0);
  await page.getByText('The interview is over').waitFor();
  await glass.getByText('Everything is saved').waitFor();
  await picture(glass, '10-glass-after');
  await page.waitForTimeout(2500);
  await picture(page, '10-after');
  for (const what of ['How did it start', 'Wales', 'pack differently', 'the crash', 'Wrap up']) assert.ok(!heard.some((t) => t.includes(what)), `the guest's page was told "${what}"`);
  await g.close();
  await until('the door is shut', async () => { await get(); return fetch(link).then(() => false, (e) => e.cause?.code === 'ECONNREFUSED'); });

  const [folder] = readdirSync(shoots).filter((f) => f.endsWith('Winter rides'));
  assert.match(folder, /^\d{4}-\d\d-\d\d \d{4} Winter rides$/);
  const at = join(shoots, folder);
  assert.deepEqual(['Guest', 'Host', 'Call copy'].map((d) => readdirSync(join(at, d))), [['Guest 1 part 2.mp4', 'Guest 1.mp4'], ['Host 1.mp4'], ['Call copy 1.mp4']]);
  assert.match(readFileSync(join(at, 'Consent.txt'), 'utf8'), /^Alex agreed on /);
  assert.ok(!existsSync(join(at, '.coming')));
  if (spawnSync('ffmpeg', ['-version']).status === 0) {
    for (const f of ['Guest/Guest 1.mp4', 'Guest/Guest 1 part 2.mp4', 'Host/Host 1.mp4', 'Call copy/Call copy 1.mp4']) {
      const r = spawnSync('ffmpeg', ['-v', 'error', '-i', join(at, f), '-f', 'null', '-']);
      const p = spawnSync('ffprobe', ['-v', 'error', '-show_entries', 'stream=codec_name,width,height:format=duration', '-of', 'compact=nk=1:p=0', join(at, f)]).stdout.toString().trim().replace(/\n/g, ' ');
      console.log(f, p, r.stderr.toString().slice(0, 300));
      assert.equal(r.stderr.toString(), '', `${f} plays to its end`);
    }
  }

  // another, with the host seen by a camera in Multicam, which records with the interview
  const frames = [await page.screenshot({ type: 'jpeg' }), await glass.screenshot({ type: 'jpeg' })], told = [];
  cameras = createServer((q, r) => {
    if (q.url === '/api/record_all') { q.on('data', (d) => told.push(JSON.parse(d).on)); q.on('end', () => r.end('{"ok":true,"errors":{"a":null}}')); return; }
    if (!q.url.startsWith('/stream/a')) { r.setHeader('Content-Type', 'application/json'); r.end(q.url === '/api/ping' ? '{"suite":1,"id":"multicam","busy":[]}' : '{"cameras":[{"id":"a","name":"Wide","enabled":true,"state":{"connected":true}}]}'); return; }
    r.setHeader('Content-Type', 'multipart/x-mixed-replace; boundary=f');
    let n = 0;
    const t = setInterval(() => { const f = frames[n++ % 2]; r.write(`--f\r\nContent-Type: image/jpeg\r\nContent-Length: ${f.length}\r\n\r\n`); r.write(f); r.write('\r\n'); }, 100);
    r.on('close', () => clearInterval(t));
  }).listen(8384, '127.0.0.1');
  mkdirSync(join(studio, 'apps'), { recursive: true });
  writeFileSync(join(studio, 'apps', 'multicam.json'), JSON.stringify({ id: 'multicam', name: 'Multicam', kind: 'app', serves: { port: 8384, page: '/' }, launch: [process.execPath] }));
  await page.click('text=New recording');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'Second: one');
  await page.click('[data-do=ivmeet]');
  await page.click('text=Make a Wi-Fi link');
  const second = (await page.textContent('#iv-link')).replace(/[\d.]+(?=:)/, '127.0.0.1');
  await until('the camera is known', () => fetch(`${home}/api/interview/cameras`).then((r) => r.json()).then((l) => l.cameras.length === 1));
  await glass.reload();
  await glass.waitForSelector('#go:not([disabled])');
  await glass.selectOption('#cam', 'live');
  await glass.getByText('That camera records itself').waitFor();
  await glass.waitForSelector('#go:not([disabled])');
  await glass.click('#go');
  g = watch(await guest.newPage(), 'second guest');
  await g.goto(second);
  await g.fill('#name', 'Robin');
  await g.check('#agree');
  await g.click('#go');
  await page.click('text=Let them in');
  await Promise.all([moving(glass), moving(g)]);
  await page.click('.iv [data-what=record]');
  await until('pieces come in', async () => (await get()).interview.recordings.filter((r) => r.have > 0).length === 3);
  await until('the cameras record', () => told.length === 1 && told[0]);
  g.on('dialog', (d) => d.accept());
  await g.click('#stop'); // the guest has had enough of being recorded, and stays in the call
  await g.getByText('You stopped your recording').waitFor();
  await glass.getByText('Robin stopped their own recording').waitFor();
  await until('it is whole', async () => (await get()).interview.recordings.find((r) => r.who === 'guest').done);
  await page.click('text=Stop recording');
  await until('the cameras stop', () => told.length === 2 && !told[1]);
  await page.click('text=End the interview');
  await g.getByText('has your whole recording').waitFor();
  await until('everything is here', async () => (await get()).interview.waiting === 0);
  await page.getByText('Your cameras recorded too').waitFor();
  await page.getByText('Your picture is on Wide').waitFor();
  await glass.getByText('Your picture is on Wide').waitFor();
  await until('it is a shoot, with how it went', async () => (await fetch(`${home}/api/state`).then((r) => r.json())).shoots.some((x) => x.name === 'Second: one' && x.interview?.guest === 'Robin' && x.interview.recordings.length === 3));
  // the host closes the call screen, and is back on the Podcast page if the browser keeps the window
  await glass.keyboard.press('Escape');
  await until('it closed', async () => glass.isClosed() || (await glass.locator('.rail [data-to=podcast]').getAttribute('aria-current').catch(() => null)) !== null);
  assert.ok((await get()).folder.endsWith(' Second one'));
  assert.deepEqual((await get()).interview.recordings.find((r) => r.who === 'host').type.slice(0, 9), 'audio/mp4');
  assert.deepEqual(errors, []);
  console.log('ok');
} catch (e) {
  if (guest) for (const [i, p] of guest.pages().entries()) await picture(p, `failed-guest-${i}`).catch(() => {});
  for (const [i, p] of mine.contexts().flatMap((c) => c.pages()).entries()) await picture(p, `failed-${i}`).catch(() => {});
  console.error(errors.join('\n'), JSON.stringify((await get().catch(() => ({}))).interview));
  throw e;
} finally {
  await guest?.close().catch(() => {});
  await mine.close();
  cameras?.closeAllConnections();
  cameras?.close();
  service.kill();
  if (!keep) rmSync(dir, { recursive: true, force: true });
}
