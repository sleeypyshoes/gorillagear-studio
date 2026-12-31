// A camera of an iPad in the Cameras of a computer, and one of the computer in the iPad's: with two Studios, two real Multicams and the
// real PiPrompter, in a real browser. The iPad's camera is a made-up one, and its film a made-up file. Both machines are on this computer.
//   node internal/hub/lend.test.mjs <the hub, built> <the multicam command> <Multicam's folder, for tests/fake_phone.py> <its python> <the autocue command> [a folder for pictures]
import { spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const [, , hub, multicam, source, python, autocue, shots] = process.argv;
const dir = mkdtempSync(join(tmpdir(), 'studio-lend-')), PIN = '2468';
const address = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal).address;
let failed = 0;
const check = (name, ok, detail) => { console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok ? '' : `  ${JSON.stringify(detail) ?? ''}`}`); if (!ok) failed++; };
async function until(what, name, seconds = 40) {
  let last;
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(150)) { last = await Promise.resolve().then(what).catch((e) => void (last = e.message)); if (last) { check(name, true); return last; } }
  throw new Error(`${name}: not in ${seconds} seconds`);
}

const running = [];
class Machine {
  constructor(name, kind, port, cameras, more = {}) {
    Object.assign(this, { name, port, home: join(dir, name), at: `http://127.0.0.1:${port}`, cams: `http://127.0.0.1:${port + 2}`, prompter: `http://127.0.0.1:${port + 1}` });
    this.shared = join(this.home, 'studio');
    this.films = join(this.home, 'films');
    mkdirSync(this.shared, { recursive: true }); mkdirSync(this.films);
    this.env = { ...process.env, HOME: this.home, GORILLAGEAR_STUDIO_DIR: this.shared, DISPLAY: '', WAYLAND_DISPLAY: '', MULTICAM_WEBCAM_CLIPS: join(this.home, 'Videos'), ...more };
    writeFileSync(join(this.shared, 'pin.json'), JSON.stringify({ version: 1, pin: PIN }));
    writeFileSync(join(this.shared, 'devices.json'), JSON.stringify({ version: 1, devices: [], removed: [] }));
    writeFileSync(join(this.shared, 'security.json'), JSON.stringify({ version: 1, pin_required: true }));
    writeFileSync(join(this.home, 'multicam.json'), JSON.stringify({ lan_access: false, cameras }));
    writeFileSync(join(this.home, '.autocue.yaml'), `multicam:\n  url: ${this.cams}\n`);
    this.start(autocue, ['--host', '127.0.0.1', '--port', String(port + 1)]);
    this.start(multicam, ['--config', join(this.home, 'multicam.json'), '--port', String(port + 2), '--no-window']);
    this.start(hub, ['--service', '--installed', '--port', String(port), '--dir', this.shared, '--machine', name, '--kind', kind]);
  }

  start(what, args) { const log = openSync(join(this.home, 'log'), 'a'); running.push(spawn(what, args, { cwd: this.home, env: this.env, stdio: ['ignore', log, log] })); }
  async ask(path, body, at = this.at) { return (await fetch(at + path, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })).json(); }
  camera(name) { return this.ask('/api/state', null, this.cams).then((s) => s.cameras.find((c) => c.name === name)); }
  async page(browser, at, size) {
    const context = await browser.newContext({ viewport: size, deviceScaleFactor: 2 }), page = await context.newPage();
    await context.addInitScript(() => { localStorage.setItem('showMeSeen', '1'); localStorage.setItem('multicam.clean', '0'); });
    page.setDefaultTimeout(12000);
    page.on('pageerror', (e) => troubles.push(`${this.name}: ${e.message}`));
    await page.goto(at);
    return page;
  }
}
const troubles = [];
const shot = async (page, name) => { if (shots) { await sleep(500); await page.screenshot({ path: join(shots, `${name}.png`) }); } };

let browser;
try {
  const PC = 8613, PAD = 8623, OWN = 8633;
  const pc = new Machine('Desktop', 'windows', PC, [{ id: 'a', name: 'A7 IV', driver: 'simulated' }]);
  const pad = new Machine('iPad', 'iphone', PAD, [], { GORILLAGEAR_OWN_CAMERA: `127.0.0.1:${OWN + 1}`, GORILLAGEAR_DEVICE: 'iPad', GORILLAGEAR_OWN_LENSES: '{"Front":[],"Back":["1×"]}', GORILLAGEAR_OWN_CLIPS: join(dir, 'iPad', 'films') });
  pad.start(python, [join(source, 'tests', 'fake_phone.py'), String(OWN)]);
  for (const m of [pc, pad]) await until(async () => (await m.ask('/api/state')).apps.filter((a) => a.running && ['multicam', 'piprompter'].includes(a.id)).length === 2, `Studio and its parts on ${m.name}`, 60);
  for (const m of [pc, pad]) await m.ask('/api/settings', { open_to_network: true });
  const joined = await pc.ask('/api/join', { address: `${address}:${PAD}`, pin: PIN });
  check('the computer knows the iPad', !joined.error, joined);

  browser = await chromium.launch();
  const cameras = await pc.page(browser, pc.cams, { width: 1440, height: 900 }), glass = await pad.page(browser, pad.at, { width: 1133, height: 744 });
  await cameras.click('#camerasBtn'); await cameras.click('#camAddBtn');
  const front = cameras.locator('#camSheet .room-near[data-key$="@Front"]');
  await front.waitFor().catch(async (e) => { console.log(await cameras.innerText('#camSheet'), await pc.ask('/api/borrow'), await pc.ask('/api/borrow', null, pc.cams)); throw e; });
  check('the iPad’s front camera is offered on the computer', true);
  await shot(cameras, '1-add');
  await front.locator('button').click();
  await glass.locator('.lent-ask h2').waitFor().catch(async (e) => { console.log(await pad.ask('/api/lending'), await pad.ask('/api/lending', null, pad.cams), troubles); await shot(glass, 'x'); throw e; });
  check('Studio’s Home on the iPad asks', await glass.locator('.lent-ask h2').innerText() === 'Let Desktop use this iPad’s cameras?', await glass.locator('.lent-ask').innerText());
  check('in Studio’s colours', await glass.evaluate(() => getComputedStyle(document.querySelector('.lent-ask>div')).backgroundColor !== 'rgba(0, 0, 0, 0)' && getComputedStyle(document.querySelector('.lent-ask button.p')).backgroundColor !== getComputedStyle(document.querySelector('.lent-ask button')).backgroundColor));
  await shot(glass, '2-asks');
  await glass.locator('.lent-ask button.p').click();
  const borrowed = await until(async () => (await pc.ask('/api/state', null, pc.cams)).cameras.find((c) => c.driver === 'borrowed' && c.state.connected), 'its picture comes to the computer');
  await until(async () => !(await glass.locator('.lent-ask').count()), 'and the question has gone');
  await glass.locator('.lent-strip').waitFor();
  check('Home says that it is used', (await glass.locator('.lent-strip').innerText()).includes('Desktop is using this iPad’s front camera'), await glass.locator('.lent-strip').innerText());
  const picture = await fetch(`${pc.cams}/snapshot/${borrowed.id}.jpg`);
  check('there is a picture', picture.ok && (await picture.arrayBuffer()).byteLength > 2000, picture.status);

  await cameras.keyboard.press('Escape');
  await cameras.evaluate((id) => toggleRecord(state.cameras.find((c) => c.id === id)), borrowed.id);
  await glass.locator('.lent-strip .lent-rec').waitFor();
  check('REC on the computer, and Home on the iPad says so', (await glass.locator('.lent-strip').innerText()).includes('Desktop is recording with'));
  await shot(glass, '3-home');
  await glass.evaluate(() => scrollTo(0, 0));

  // PiPrompter by itself, as on a screen that is only the prompter
  const script = await pad.page(browser, pad.prompter, { width: 1133, height: 744 });
  await script.locator('.lent-line').waitFor().catch(async (e) => { console.log(await script.evaluate(async () => [IN_STUDIO, document.hidden, !!window.Lent, await fetch('/multicam/lending').then((r) => r.text())]), troubles); await shot(script, 'x'); throw e; });
  check('the prompter’s own page says so too', (await script.locator('.lent-line').innerText()).includes('Desktop is recording with this iPad’s front camera'), await script.locator('.lent-line').innerText());
  await script.evaluate(() => { document.getElementById('editor-container').style.display = 'none'; document.getElementById('prompter-container').classList.add('active'); });
  await script.waitForFunction(() => document.querySelector('.lent-picture')?.naturalWidth > 10);
  check('and over the script there is a small picture, that takes no presses', await script.evaluate(() => getComputedStyle(document.querySelector('.lent-picture')).pointerEvents === 'none' && getComputedStyle(document.querySelector('.lent-line')).pointerEvents === 'none'));
  await shot(script, '4-script');

  // Its section in Studio. A PiPrompter that isn't installed doesn't say that it can be shown there
  writeFileSync(join(pad.shared, 'apps', 'piprompter.json'), JSON.stringify({ suite: 1, id: 'piprompter', name: 'PiPrompter', kind: 'app', version: '9.0.0', api: 1,
    runs_on: ['pi', 'windows', 'mac', 'linux', 'iphone'], window: { none: true, desktop: true, fullscreen: true }, serves: { port: PAD + 1, page: '/' }, launch: [] }));
  await until(async () => (await pad.ask('/api/state')).apps.find((a) => a.id === 'piprompter').framed, 'PiPrompter can be shown in Studio');
  await glass.click('[data-do="page"][data-to="prompter"]');
  await until(() => glass.evaluate(() => document.querySelector('.lent-picture')?.naturalWidth > 10), 'in Studio’s Prompter page there is a small picture as well', 15).catch(async (e) => { console.log(await glass.evaluate(() => [document.querySelector('main').id, document.querySelector('.lent-picture')?.outerHTML, document.getElementById('frames').innerHTML.slice(0, 500), document.querySelector('main').innerText.slice(0, 300)]), troubles); await shot(glass, 'x'); throw e; });
  check('the line covers nothing of it', await glass.evaluate(() => document.querySelector('.lent-strip').getBoundingClientRect().bottom <= document.getElementById('frames').getBoundingClientRect().top + 1), await glass.evaluate(() => [document.querySelector('.lent-strip').getBoundingClientRect().bottom, document.getElementById('frames').getBoundingClientRect().top]));
  await shot(glass, '5-studio-prompter');

  await sleep(1500);
  await cameras.evaluate((id) => toggleRecord(state.cameras.find((c) => c.id === id)), borrowed.id);
  const film = randomBytes(3_000_000);
  writeFileSync(join(pad.films, 'IMG_0001.mov'), film);
  const folder = join(pc.home, 'Videos');
  const there = await until(() => { const got = readdirSync(folder, { recursive: true }).find((f) => String(f).endsWith('.mov')); return got && join(folder, String(got)); }, 'the film comes to the computer by itself', 60);
  check('whole, and still on the iPad too', readFileSync(there).equals(film) && existsSync(join(pad.films, 'IMG_0001.mov')), there);
  check('and PiPrompter there is told where', JSON.stringify(JSON.parse(readFileSync(join(pc.shared, 'webcams.json')))).includes(borrowed.id));
  check('no list of clips is left waiting', !JSON.parse(readFileSync(join(pc.shared, 'clips-coming.json'))).clips.length);

  // The other way
  const back = await pad.ask('/api/join', { address: `${address}:${PC}`, pin: PIN });
  check('the iPad knows the computer', !back.error, back);
  const tablet = await pad.page(browser, pad.cams, { width: 1133, height: 744 }), desk = await pc.page(browser, pc.at, { width: 1440, height: 900 });
  await tablet.click('#camerasBtn'); await tablet.click('#camAddBtn');
  const sony = tablet.locator('#camSheet .room-near', { hasText: 'A7 IV' });
  await sony.waitFor();
  check('the computer’s camera is offered on the iPad', true);
  await shot(tablet, '6-other-way');
  await sony.locator('button').click();
  await desk.locator('.lent-ask button.p').click();
  await until(async () => (await pad.ask('/api/state', null, pad.cams)).cameras.find((c) => c.driver === 'borrowed' && c.state.connected), 'and its picture comes to the iPad');
  check('the computer says so', (await desk.locator('.lent-strip').innerText()).includes('A7 IV'), await desk.locator('.lent-strip').innerText());
  await shot(desk, '7-desktop');
  check('no errors in any page', !troubles.length, troubles);
} catch (e) {
  console.error(e); failed++;
  for (const m of ['Desktop', 'iPad']) if (existsSync(join(dir, m, 'log'))) console.error(m, readFileSync(join(dir, m, 'log'), 'utf8').slice(-2500));
} finally {
  await browser?.close();
  running.forEach((p) => p.kill());
  await sleep(1500);
  running.forEach((p) => p.kill('SIGKILL'));
  rmSync(dir, { recursive: true, force: true });
}
console.log(failed ? `${failed} failed` : 'all checks passed');
process.exit(failed ? 1 : 0);
