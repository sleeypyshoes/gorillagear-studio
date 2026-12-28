// The pages of a linked Pi, opened from Studio on a computer with the buttons on Home, while the Pi wants its PIN: with two Studios, the
// real PiPrompter and the real Multicam, in a real browser. Every page opens in a browser that has never been there, as each window of
// Studio's is one. Both machines are on this computer; the Pi is reached over its network address.
// Then the same for an iPad beside the Pi, whose prompter and cameras let nobody else in until Studio's one switch is on.
//   node internal/hub/enter.test.mjs <the hub, built> <the autocue command> <the multicam command>
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { get } from 'node:http';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const [, , hub, autocue, multicam] = process.argv;
const dir = mkdtempSync(join(tmpdir(), 'studio-enter-'));
const address = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal).address;
const PI = 8593, PC = 8597, PAD = 8601, PIN = '2468';
let failed = 0;
const check = (name, ok, detail) => { console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok ? '' : `  ${JSON.stringify(detail) ?? ''}`}`); if (!ok) failed++; };
async function until(what, name, seconds = 60) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(150)) { const got = await Promise.resolve().then(what).catch(() => null); if (got) return got; }
  throw new Error(`${name}: not in ${seconds} seconds`);
}

const running = [];
function machine(name, kind, port, apps) {
  const home = join(dir, name), shared = join(home, 'studio');
  mkdirSync(join(shared, 'apps'), { recursive: true });
  const env = { ...process.env, HOME: home, GORILLAGEAR_STUDIO_DIR: shared, DISPLAY: '', WAYLAND_DISPLAY: '', GORILLAGEAR_DEVICE: kind === 'iphone' ? 'iPad' : '' };
  const start = (what, args) => running.push(spawn(what, args, { cwd: home, env, stdio: ['ignore', openSync(join(home, 'log'), 'a'), openSync(join(home, 'log'), 'a')] }));
  if (apps) {
    writeFileSync(join(shared, 'pin.json'), JSON.stringify({ version: 1, pin: PIN }));
    writeFileSync(join(shared, 'devices.json'), JSON.stringify({ version: 1, devices: [], removed: [] }));
    writeFileSync(join(shared, 'security.json'), JSON.stringify({ version: 1, pin_required: true }));
    writeFileSync(join(home, 'multicam.json'), JSON.stringify({ lan_access: kind === 'pi' }));
    if (kind !== 'pi') writeFileSync(join(home, '.autocue.yaml'), 'network:\n  others: false\n');
    start(autocue, ['--host', '0.0.0.0', '--port', String(port + 1)]);
    start(multicam, ['--config', join(home, 'multicam.json'), '--port', String(port + 2), '--no-window']);
  }
  start(hub, ['--service', '--port', String(port), '--dir', shared, '--machine', name, '--kind', kind]);
}
const ask = async (base, path, body) => (await fetch(base + path, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })).json();

// Whether the script and the reading come through: what the prompter answers to a live connection with this cookie. Asked for without the
// browser, as a build machine's proxy may refuse one from there.
const live = (port, cookie) => new Promise((done, fail) => {
  const r = get({ host: address, port, path: '/ws', headers: { Cookie: `gg_device=${cookie}`, Origin: `http://${address}:${port}`, Connection: 'Upgrade', Upgrade: 'websocket',
    'Sec-WebSocket-Version': 13, 'Sec-WebSocket-Key': 'dGhlIHNhbXBsZSBub25jZQ==' } }, (a) => { a.resume(); done(a.statusCode); });
  r.on('upgrade', (a, socket) => { socket.destroy(); done(a.statusCode); }).on('error', fail);
});

let browser;
try {
  machine('autocue', 'pi', PI, true); machine('laptop', 'windows', PC, false); machine('ipad', 'iphone', PAD, true);
  const pi = `http://127.0.0.1:${PI}`, pad = `http://127.0.0.1:${PAD}`, pc = `http://127.0.0.1:${PC}`;
  await until(() => ask(pc, '/api/ping'), 'Studio on the computer');
  for (const [at, name] of [[pi, 'the Pi'], [pad, 'the iPad']]) await until(async () => (await ask(at, '/api/state')).apps.filter((a) => a.running && ['piprompter', 'multicam'].includes(a.id)).length === 2, `both apps on ${name}`);
  const linked = await ask(pc, '/api/settings', { link: `${address}:${PI}`, link_pin: PIN });
  check('linked with the PIN', !linked.error, linked);
  const shut = await Promise.all([1, 2].map((n) => fetch(`http://${address}:${PAD + n}/`).then((r) => r.status, () => 0)));
  check('nobody else gets at the iPad’s prompter or cameras yet', shut.every((x) => x !== 200), shut);
  await ask(pad, '/api/settings', { open_to_network: true });
  const joined = await ask(pc, '/api/join', { address: `${address}:${PAD}`, pin: PIN });
  check('the iPad is beside it, and the Pi still linked', joined.beside && (await ask(pc, '/api/state')).linked, joined);

  browser = await chromium.launch();
  for (const [name, button, port, path, title] of [['Raspberry Pi', PI], ['iPad', PAD]].flatMap(([name, at]) => [[name, 'Its prompter, from here', at + 1, '/remote', /PiPrompter|Remote/i], [name, 'Its script, on this screen', at + 1, '/prompter', /PiPrompter|Prompter/i], [name, 'Its cameras', at + 2, '/', /Multicam/i]])) {
    const context = await browser.newContext({ viewport: { width: 1400, height: 900 } }), page = await context.newPage();
    page.setDefaultTimeout(10000);
    await context.addInitScript(() => localStorage.setItem('showMeSeen', '1')); // no offer of the guide
    const stranger = await (await browser.newContext()).newPage();
    await stranger.goto(`http://${address}:${port}${path}`);
    const asks = await stranger.locator('#pin').isVisible();
    await page.goto(pc);
    await page.getByRole('button', { name }).first().click();
    await page.getByRole('button', { name: button }).click();
    await page.waitForURL((u) => u.hostname === address && u.pathname !== '/enter');
    await page.waitForLoadState();
    const at = new URL(page.url());
    check(`${name}, ${button}: the right page`, at.port === String(port) && at.pathname === path && !at.search && title.test(await page.title()), [page.url(), await page.title()]);
    check(`${name}, ${button}: a stranger is asked for the PIN, this window isn't`, asks && !(await page.locator('input#pin').isVisible()) && !/enter PIN/.test(await page.title()), [asks, await page.title()]);
    if (port === PI + 1) check(`${name}, ${button}: its live connection is let in too`, await live(port, (await context.cookies()).find((c) => c.name === 'gg_device')?.value) === 101 && await live(port, 'nobody') === 401);
    if (process.env.SHOTS) { await sleep(1500); await page.screenshot({ path: join(process.env.SHOTS, `${button.replace(/\W+/g, '-')}.png`) }); }
  }
  const devices = JSON.parse(readFileSync(join(dir, 'autocue', 'studio', 'devices.json'), 'utf8')).devices;
  check('the Pi lists one device', new Set(devices.map((d) => d.id)).size === 1 && devices.length === 4, devices);
} catch (e) {
  console.error(e); failed++;
  for (const m of ['autocue', 'laptop']) try { console.error(readFileSync(join(dir, m, 'log'), 'utf8').slice(-2500)); } catch { /* it never started */ }
} finally {
  await browser?.close();
  running.forEach((p) => p.kill());
  await sleep(1000);
  rmSync(dir, { recursive: true, force: true });
}
process.exit(failed ? 1 : 0);
