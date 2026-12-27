// The settings of the prompter and of Sync on two linked machines, with two Studios, the real PiPrompter and the real AnySync, in a
// real browser. Both machines are on this computer.
//   node internal/hub/carried.test.mjs <the hub, built> <the autocue command> <AnySync's src/main/main.js>
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const [, , hub, autocue, anysync] = process.argv;
const dir = mkdtempSync(join(tmpdir(), 'studio-carried-'));
let failed = 0;
const check = (name, ok, detail) => { console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok ? '' : `  ${JSON.stringify(detail) ?? ''}`}`); if (!ok) failed++; };
async function until(what, name, seconds = 30) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(150)) { const got = await Promise.resolve().then(what).catch(() => null); if (got) return got; }
  return void check(name, false, `not in ${seconds} seconds`);
}

const running = [];
class Machine {
  constructor(name, kind, port) {
    Object.assign(this, { name, port, dir: join(dir, name), at: `http://127.0.0.1:${port}`, prompter: `http://127.0.0.1:${port + 1}` });
    this.shared = join(this.dir, 'studio');
    mkdirSync(this.shared, { recursive: true });
    const env = { ...process.env, HOME: this.dir, GORILLAGEAR_STUDIO_DIR: this.shared, ANYSYNC_SETTINGS: join(this.dir, 'anysync') };
    const start = (what, args) => running.push(spawn(what, args, { cwd: this.dir, env, stdio: ['ignore', openSync(join(this.dir, 'log'), 'a'), openSync(join(this.dir, 'log'), 'a')] }));
    start(hub, ['--service', '--port', String(port), '--dir', this.shared, '--machine', name, '--kind', kind]);
    start(autocue, ['--host', '127.0.0.1', '--port', String(port + 1)]);
    start(process.execPath, [anysync, '--no-window']);
  }

  async ask(path, body) {
    const r = await fetch(this.at + path, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    return r.json();
  }

  async open(browser) {
    await until(() => this.ask('/api/ping'), `${this.name}: Studio`);
    await until(async () => (await fetch(`${this.prompter}/api/ping`)).ok, `${this.name}: the prompter`, 60);
    const { port } = await until(() => JSON.parse(readFileSync(join(this.shared, 'running', 'anysync.json'))), `${this.name}: AnySync`);
    const context = await browser.newContext();
    this.read = await context.newPage(); this.sync = await context.newPage();
    this.troubles = [];
    this.sync.on('pageerror', (e) => this.troubles.push(e.message));
    await this.read.goto(this.prompter);
    await this.sync.goto(`http://127.0.0.1:${port}/?in=studio`);
    await this.sync.waitForFunction(() => localStorage.getItem('anysync.carried'));
  }

  prompt(name, value) { return this.read.evaluate(([n, v]) => { const e = document.getElementById(`setting-${n}`); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); saveConfig(); }, [name, value]); }
  shown(name) { return this.read.evaluate((n) => settings[n], name); }
  proxy(sel, value) { return this.sync.evaluate(([s, v]) => { openProxyPanel(); document.querySelector(s).value = v; readProxyPanel(); document.querySelector('#proxyPanel').classList.add('hidden'); }, [sel, value]); }
  proxies() { return this.sync.evaluate(() => proxySettings); }
}

let browser;
try {
  browser = await chromium.launch();
  const pi = new Machine('autocue', 'pi', 8573), pc = new Machine('laptop', 'windows', 8583);
  await pi.open(browser); await pc.open(browser);

  await pi.prompt('lineHeight', '2.2'); await pi.prompt('fontSize', '77');
  await pi.proxy('#pxRes', '540');
  await until(() => existsSync(join(pi.shared, 'settings-piprompter.json')) && readFileSync(join(pi.shared, 'settings-piprompter.json'), 'utf8').includes('2.2'), 'the prompter lists it');
  check('nothing goes anywhere before they are linked', await pc.shown('lineHeight') === 1.6 && (await pc.proxies()).resolution === '1080');

  await pc.ask('/api/settings', { link: pi.at });
  if (await until(async () => await pc.shown('lineHeight') === 2.2, 'the prompter\'s come along to the PC')) check('the prompter\'s come along to the PC', true);
  check('the text size stays', await pc.shown('fontSize') === 48 && await pi.shown('fontSize') === 77, [await pc.shown('fontSize'), await pi.shown('fontSize')]);
  if (await until(async () => (await pc.proxies()).resolution === '540', 'Sync\'s come along to the PC')) check('Sync\'s come along to the PC', true);

  await pc.prompt('lineHeight', '1.3'); await pc.proxy('#pxQuality', 'high');
  if (await until(async () => await pi.shown('lineHeight') === 1.3 && (await pi.proxies()).quality === 'high', 'changed on the PC, and on the Pi too')) check('changed on the PC, and on the Pi too', true);
  await pi.ask('/api/settings', { theme: 'dark' });
  if (await until(async () => (await pc.ask('/api/state')).theme === 'dark', 'Studio\'s colours')) check('Studio\'s colours', true);

  await sleep(12000);
  const lists = () => [pi, pc].flatMap((m) => ['piprompter', 'anysync'].map((a) => readFileSync(join(m.shared, `settings-${a}.json`), 'utf8')));
  const before = lists();
  await sleep(12000);
  check('then nothing goes back and forth', JSON.stringify(before) === JSON.stringify(lists()));
  const values = before.map((l) => JSON.parse(l).values);
  const same = (a, b) => JSON.stringify(Object.entries(a).sort()) === JSON.stringify(Object.entries(b).sort());
  check('and both list the same', same(values[0], values[2]) && same(values[1], values[3]), values);
  check('no errors in Sync\'s page', !pi.troubles.length && !pc.troubles.length, [pi.troubles, pc.troubles]);
} catch (e) {
  console.error(e); failed++;
  for (const m of ['autocue', 'laptop']) if (existsSync(join(dir, m, 'log'))) console.error(readFileSync(join(dir, m, 'log'), 'utf8').slice(-1500));
} finally {
  await browser?.close();
  running.forEach((p) => p.kill());
  await sleep(1500);
  running.forEach((p) => p.kill('SIGKILL'));
  rmSync(dir, { recursive: true, force: true });
}
console.log(failed ? `${failed} failed` : 'all checks passed');
process.exit(failed ? 1 : 0);
