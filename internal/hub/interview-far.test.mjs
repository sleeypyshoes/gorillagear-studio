// An interview with a guest who comes by an ordinary link: a page on a website that knows nothing of this Studio, and VDO.Ninja,
// which introduces it to the call screen. They get in, talk and are recorded on both sides, the guest sees whichever camera is live,
// the call screen is closed and opened again, and the guest's own recording is whole at the end.
//   node internal/hub/interview-far.test.mjs <the hub, built> [folder for pictures]
// VDO.Ninja is played by this file. REAL=1 uses the real one, with made-up pictures: only by hand, never where checks run by themselves.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'interview-far')] = process.argv.slice(2), real = !!process.env.REAL;
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-far-')), port = 8394, home = `http://127.0.0.1:${port}`, sitePort = 8395, camPort = 8396;
const studio = join(dir, 'studio'), shoots = join(dir, 'shoots'), site = join(dir, 'site');
for (const d of [join(studio, 'apps'), shoots, site]) mkdirSync(d, { recursive: true });
writeFileSync(join(studio, 'shoots.json'), JSON.stringify({ version: 1, folders: [shoots] }));
writeFileSync(join(studio, 'apps', 'multicam.json'), JSON.stringify({ id: 'multicam', name: 'Multicam', kind: 'app', serves: { port: camPort, page: '/' }, launch: [process.execPath] }));
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const until = async (what, is, most = 25000) => { for (const end = Date.now() + most; ;) { const v = await is(); if (v) return v; if (Date.now() > end) throw new Error(`never: ${what}`); await wait(200); } };

// The website, with the page as it goes there
const python = ['python3', 'python'].find((p) => spawnSync(p, ['--version']).status === 0);
const built = spawnSync(python, [fileURLToPath(new URL('../../packaging/guest_page.py', import.meta.url)), '1.2.3', site], { encoding: 'utf8' });
assert.equal(built.status, 0, built.stderr);
const kinds = { '.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' }, asked = [];
const web = createServer((q, r) => {
  asked.push(q.url);
  const name = q.url.split('?')[0].replace(/^\/studio\/guest\//, '') || 'index.html';
  try { const f = readFileSync(join(site, name)); r.setHeader('Content-Type', kinds[extname(name)]); r.end(f); } catch { r.statusCode = 404; r.end(); }
}).listen(sitePort, '127.0.0.1');

// VDO.Ninja's introductions, as its toolkit uses them: who has a place, who looks for it, and letters between the two.
const met = { places: new Map(), looking: new Map(), socks: new Map(), n: 0, letters: [] };
async function ninja(context) {
  if (real) return;
  await context.route('https://turnservers.vdo.ninja/**', (r) => r.fulfill({ json: { servers: [] }, headers: { 'Access-Control-Allow-Origin': '*' } }));
  await context.routeWebSocket(/^wss:\/\/wss\.vdo\.ninja/, (ws) => {
    const me = `sock-${++met.n}`;
    met.socks.set(me, ws);
    const say = (to, what) => met.socks.get(to)?.send(JSON.stringify(what));
    ws.onMessage((text) => {
      const m = JSON.parse(text);
      met.letters.push(text);
      if (m.request === 'seed') {
        if (met.places.has(m.streamID) && met.socks.has(met.places.get(m.streamID))) { say(me, { request: 'alert', message: 'Stream ID is already in use.' }); return; }
        met.places.set(m.streamID, me);
        for (const other of met.looking.get(m.streamID) || []) if (met.socks.has(other)) say(me, { request: 'offerSDP', UUID: other });
      } else if (m.request === 'play') {
        met.looking.set(m.streamID, [...(met.looking.get(m.streamID) || []), me]);
        const host = met.places.get(m.streamID);
        if (met.socks.has(host)) say(host, { request: 'offerSDP', UUID: me });
      } else if (m.UUID) say(m.UUID, { ...m, UUID: me });
    });
    ws.onClose(() => met.socks.delete(me));
  });
}

const errors = [];
const watch = (page, who) => { page.setDefaultTimeout(20000); page.on('dialog', (d) => d.accept()); page.on('pageerror', (e) => errors.push(`${who}: ${e.message}`)); page.on('console', (m) => /Content Security|across|call /.test(m.text()) && m.type() !== 'log' && errors.push(`${who}: ${m.text()}`)); return page; };
const picture = (page, name) => page.screenshot({ path: join(pictures, `${name}.png`) });
const proxy = real && process.env.HTTPS_PROXY ? { server: process.env.HTTPS_PROXY, bypass: 'localhost,127.0.0.1' } : undefined;
const browser = await chromium.launch({ proxy, args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', '--autoplay-policy=no-user-gesture-required'] });

// Two cameras in Multicam, one all red and one all blue, and its switcher
const draw = await browser.newPage(), frames = {};
await draw.setViewportSize({ width: 640, height: 360 });
for (const [id, colour] of [['a', '#d01010'], ['b', '#1010d0']]) { await draw.setContent(`<body style="margin:0;background:${colour}">`); frames[id] = await draw.screenshot({ type: 'jpeg' }); }
await draw.close();
const switcher = { on: false, auto: true, camera_id: 'a' }, cuts = [];
let filming = 0;
const cameras = createServer((q, r) => {
  const [, what, id] = q.url.match(/^\/(stream|snapshot)\/([ab])/) || [];
  if (what === 'stream') {
    r.setHeader('Content-Type', 'multipart/x-mixed-replace; boundary=f');
    const t = setInterval(() => { r.write(`--f\r\nContent-Type: image/jpeg\r\nContent-Length: ${frames[id].length}\r\n\r\n`); r.write(frames[id]); r.write('\r\n'); }, 100);
    r.on('close', () => clearInterval(t));
    return;
  }
  if (what) { r.setHeader('Content-Type', 'image/jpeg'); r.end(frames[id]); return; }
  let text = '';
  q.on('data', (d) => { text += d; });
  q.on('end', () => {
    const got = text ? JSON.parse(text) : {};
    if (q.url === '/api/switcher' && q.method === 'POST') Object.assign(switcher, got);
    if (q.url === '/api/switch') { cuts.push(got); switcher.camera_id = got.camera_id; }
    if (q.url === '/api/record_all') filming += got.on ? 1 : 0;
    r.setHeader('Content-Type', 'application/json');
    r.end(JSON.stringify(q.url === '/api/ping' ? { suite: 1, id: 'multicam', busy: [] } : { ok: true, switcher, errors: { a: null, b: null }, cameras: [['a', 'Front'], ['b', 'Close']].map(([id, name]) => ({ id, name, enabled: true, state: { connected: true } })) }));
  });
}).listen(camPort, '127.0.0.1');

const guestPage = `http://127.0.0.1:${sitePort}/studio/guest/`;
const service = spawn(hub, ['--service', '--port', String(port), '--dir', studio], { stdio: 'inherit', env: { ...process.env, STUDIO_GUEST_PAGE: guestPage } });
await until('the hub answers', () => fetch(`${home}/api/ping`).then((r) => r.ok, () => false));
const get = () => fetch(`${home}/api/interview`).then((r) => r.json());
const post = async (path, json) => { const r = await fetch(`${home}/api/interview${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(json) }); if (!r.ok) throw new Error((await r.json()).error); };
const pages = [];
try {
  const page = watch(await browser.newPage({ viewport: { width: 1280, height: 960 } }), 'studio');
  pages.push(page);
  await page.goto(home);
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  await page.click('.rail [data-to=podcast]');
  await page.click('[data-do=podlink]');
  await page.fill('#iv-name', 'Winter rides');
  await page.fill('#iv-host', 'Sam');
  await page.fill('#iv-guest', 'Jo');
  await page.fill('#iv-questions', 'How did it start?\nWhat would you pack differently?');
  await picture(page, '1-new');
  await page.click('[data-do=ivmeet]');
  await page.getByText('A meeting point of my own').waitFor();
  await picture(page, '1-other-ways');
  await page.click('[data-do=ivmeetback]');
  assert.equal(await page.inputValue('#iv-guest'), 'Jo', 'what was typed is still there');
  await page.click('text=Make the link');
  await page.getByText('Send this to Jo').waitFor();
  const link = await page.textContent('#iv-link'), key = link.split('#')[1];
  assert.match(link, new RegExp(`^${guestPage.replace(/[.?]/g, '\\$&')}#[A-Z2-7]{20}$`));
  await page.getByText('Checked: it opens').waitFor();
  await page.getByText('They can’t come in until your call screen is open').waitFor();
  for (const way of ['mailto:', 'https://wa.me/', 'sms:']) {
    const href = decodeURIComponent(await page.getAttribute(`#iv-send a[href^="${way}"]`, 'href'));
    assert.ok(href.includes(`Hello Jo, here’s your link to talk to Sam about “Winter rides”: ${link}\n`), href);
  }
  await picture(page, '2-link');
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: join(pictures, '2-link-phone.png'), fullPage: true });
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing is wider than the phone');
  await page.setViewportSize({ width: 1280, height: 960 });

  // The guest comes first, and waits
  const theirs = await browser.newContext({ viewport: { width: 390, height: 780 } });
  await ninja(theirs);
  await theirs.addInitScript(() => { window.read = []; new MutationObserver(() => { const t = document.querySelector('h1')?.textContent; if (t && t !== window.read.at(-1)) window.read.push(t); }).observe(document, { childList: true, subtree: true }); });
  let g = watch(await theirs.newPage(), 'guest');
  pages.push(g);
  await g.goto(link);
  await g.getByText('You’re here first').waitFor();
  assert.deepEqual(await g.evaluate(() => window.read), ['One moment.', 'You’re here first.'], 'nothing is said to be wrong while it’s still looking');
  await picture(g, '3-first');

  const mine = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  await ninja(mine);
  const openGlass = async () => { const p = watch(await mine.newPage(), 'glass'); pages.push(p); await p.goto(`${home}/interview.html`); await p.waitForSelector('#go:not([disabled])'); return p; };
  let glass = await openGlass();
  await g.waitForSelector('#join', { timeout: 40000 }); // before Ready is pressed
  await glass.getByText('Jo hasn’t come in yet').waitFor();
  assert.equal(await glass.textContent('#link'), link);
  assert.equal(await glass.locator('#cam').inputValue(), 'live');
  await until('both small pictures', () => glass.evaluate(() => [...document.querySelectorAll('#pick img')].filter((i) => i.naturalWidth).length === 2));
  await wait(500);
  await picture(glass, '4-ready');
  await glass.setViewportSize({ width: 390, height: 780 });
  await picture(glass, '4-ready-phone');
  await glass.setViewportSize({ width: 1280, height: 800 });
  await glass.click('#go');
  await g.fill('#name', 'Jo');
  await g.check('#agree');
  await picture(g, '4-guest');
  await g.click('#go');
  await until('they knock', async () => (await get()).interview.phase === 'knocking');
  await post('/do', { do: 'letin' });
  const moving = (p) => p.waitForFunction(() => { const v = document.getElementById('them'); return v && v.videoWidth > 0 && !v.paused && v.currentTime > 0.5 && !v.hidden; });
  await Promise.all([moving(glass), moving(g)]);

  // The guest sees the live camera, whoever changes it, and the call goes on as it was
  const sees = (colour) => until(`the guest sees ${colour}`, () => g.evaluate((want) => { const c = document.createElement('canvas'), v = document.getElementById('them'); c.width = c.height = 8; const x = c.getContext('2d'); x.drawImage(v, 0, 0, 8, 8); const [r, , b] = x.getImageData(4, 4, 1, 1).data; return want === 'red' ? r > b + 60 : b > r + 60; }, colour));
  await sees('red');
  await until('switching is on', () => switcher.on);
  await picture(glass, '5-call');
  await glass.click('#cams [data-id=b]');
  await sees('blue');
  assert.deepEqual(cuts.at(-1), { camera_id: 'b', countdown: false, source: 'interview' });
  await page.waitForSelector('#ivcam-b[aria-pressed=true]');
  await page.click('#ivcam-a');
  await sees('red');
  await page.click('[data-do=ivauto][data-auto="1"]');
  await until('Auto is on', () => switcher.auto);
  switcher.camera_id = 'b'; // Multicam chose
  await sees('blue');
  await glass.waitForSelector('#cams [data-id=b][aria-pressed=true]');
  await glass.mouse.move(300, 300);
  await glass.click('[data-do=strip]');
  await glass.waitForSelector('#cams', { state: 'hidden' });
  await picture(glass, '5-call-hidden');

  await post('/do', { do: 'record' });
  const of = async (who) => (await get()).interview.recordings.find((r) => r.who === who);
  await until('both sides record', async () => (await of('guest'))?.have > 2 && (await of('host'))?.have > 2);
  assert.equal(filming, 1);
  await picture(page, '6-recording');
  await picture(g, '6-guest');

  // The call screen goes and comes back. The guest records on, and what was missed comes after.
  await glass.close({ runBeforeUnload: false });
  await wait(6000);
  const had = (await of('guest')).have;
  glass = await openGlass();
  await glass.click('#go');
  await until('it goes on', async () => (await of('guest')).have > had + 4, 60000);
  await Promise.all([moving(glass), moving(g)]);

  // The guest's page is closed and opened again by the same link
  await g.close({ runBeforeUnload: false });
  g = watch(await theirs.newPage(), 'guest again');
  pages.push(g);
  await g.goto(link);
  await g.click('#again', { timeout: 60000 });
  await Promise.all([moving(glass), moving(g)]);
  await wait(4000);

  // A second person with the same link gets nowhere
  const other = await browser.newContext();
  await ninja(other);
  const s = watch(await other.newPage(), 'stranger');
  await s.goto(link);
  await s.getByText('Someone has joined already').waitFor({ timeout: 40000 });
  await other.close();

  await post('/do', { do: 'end' });
  await g.getByText('Thank you, Jo').waitFor();
  await until('all of it is here', async () => (await get()).interview.waiting === 0, 60000);
  await g.getByText('You can close this tab now').waitFor();
  await picture(g, '7-done');
  await page.waitForTimeout(2500);
  await picture(page, '7-after');
  const at = join(shoots, readdirSync(shoots)[0]);
  if (spawnSync('ffmpeg', ['-version']).status === 0) for (const folder of ['Guest', 'Host', 'Call copy']) for (const f of readdirSync(join(at, folder))) {
    const p = spawnSync('ffmpeg', ['-v', 'error', '-i', join(at, folder, f), '-f', 'null', '-'], { encoding: 'utf8' });
    assert.equal(p.stderr.split('\n').filter((l) => l && !/non monotonically/.test(l)).join('\n'), '', `${folder}/${f} plays to its end`);
  }
  assert.ok(!asked.some((u) => u.includes(key)), 'the website never hears the key');
  assert.ok(!met.letters.some((l) => l.includes(key)), 'nor does VDO.Ninja');
  assert.deepEqual(errors, []);
  console.log(`A guest by an ordinary link works. Pictures are in ${pictures}`);
} catch (e) {
  for (const [i, p] of pages.entries()) if (!p.isClosed()) await picture(p, `failed-${i}`).catch(() => {});
  console.log(JSON.stringify((await get().catch(() => ({}))).interview, null, 1), errors);
  throw e;
} finally {
  await browser.close();
  service.kill();
  web.close();
  cameras.closeAllConnections();
  cameras.close();
  rmSync(dir, { recursive: true, force: true });
}
