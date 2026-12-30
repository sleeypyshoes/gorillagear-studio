// The apps as sections of Studio's page, in a real browser, with small stand-ins that Studio starts itself.
//   node internal/hub/sections.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const me = fileURLToPath(import.meta.url);
if (process.argv[2] === 'stand-in') { // an app: it says how it was started, and its page keeps what Studio tells it
  const [, , , id, port, pids, ...how] = process.argv;
  writeFileSync(pids, `${process.pid} ${how.join(' ')}`);
  createServer((q, r) => {
    if (q.url === '/api/ping') { r.setHeader('Content-Type', 'application/json'); r.end(JSON.stringify({ suite: 1, id, busy: [] })); return; }
    r.setHeader('Content-Type', 'text/html');
    r.end(`<title>${id}</title><h1>${id} ${q.url}</h1><input id="kept"><script>window.told = []; addEventListener('message', (e) => { if (e.source === parent) told.push(e.data); });</script>`);
  }).listen(Number(port), '127.0.0.1');
} else {
  const { chromium } = createRequire(import.meta.url)('playwright');
  const [hub, pictures = join(tmpdir(), 'sections')] = process.argv.slice(2);
  mkdirSync(pictures, { recursive: true });
  const dir = mkdtempSync(join(tmpdir(), 'hub-sections-')), port = 8397, home = `http://127.0.0.1:${port}/`;
  mkdirSync(join(dir, 'apps'));
  const pids = (id) => join(dir, `${id}.pid`), pid = (id) => Number(readFileSync(pids(id), 'utf8').split(' ')[0]);
  const app = (id, at, none = true) => writeFileSync(join(dir, 'apps', `${id}.json`), JSON.stringify({ id, name: id, kind: 'app', window: { desktop: true, none }, serves: { port: at, page: '/' }, launch: [process.execPath, me, 'stand-in', id, String(at), pids(id)] }));
  app('piprompter', 8398);
  app('multicam', 8399);
  app('anysync', 8396, false);
  const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    for (let i = 0; ; i++) { try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); } }
    await page.waitForSelector('#showme .sm-card');
    await page.keyboard.press('Escape');
    const go = (to) => page.click(`.rail [data-to=${to}]`);
    const frame = async (at) => { await page.waitForFunction((x) => [...document.querySelectorAll('#frames iframe')].some((f) => !f.hidden && f.src.includes(x)), `:${at}/`); for (;;) { const f = page.frames().find((x) => x.url().includes(`:${at}/`)); if (f) { await f.waitForSelector('#kept'); return f; } await page.waitForTimeout(50); } };
    const showing = () => page.evaluate(() => [...document.querySelectorAll('#frames iframe')].filter((f) => !f.hidden).length);

    await go('prompter');
    let f = await frame(8398);
    assert.match(readFileSync(pids('piprompter'), 'utf8'), /--no-window$/, 'started, with no window of its own');
    assert.equal(await f.evaluate(() => window.name), 'studio', 'the page in it can tell where it is');
    await f.fill('#kept', 'typed');
    await page.screenshot({ path: join(pictures, '1-prompter.png') });
    await go('home');
    assert.equal(await showing(), 0);
    await f.waitForFunction(() => told.at(-1)?.shown === false, null, { polling: 100 }); // told that nobody is looking
    await go('prompter');
    assert.equal(await f.inputValue('#kept'), 'typed', 'it stayed as it was');
    await page.click('[data-do=way][data-to=remote]');
    await page.waitForFunction(() => [...document.querySelectorAll('#frames iframe')].some((x) => !x.hidden && x.src.includes('/remote')));
    assert.equal(await showing(), 1);

    await go('cameras');
    f = await frame(8399);
    await go('lights');
    await f.waitForFunction(() => told.at(-1)?.go === 'lights');
    await go('cameras');
    await f.waitForFunction(() => told.at(-1)?.go === '');
    assert.equal(await page.locator('#frames iframe').count(), 3, 'cameras and lights are one frame');

    await go('sync');
    await page.getByText('Sync needs an update.').waitFor();
    assert.equal(await showing(), 0);
    await page.screenshot({ path: join(pictures, '2-old-version.png') });

    // one that stops is started again by itself, and the others carry on
    await go('cameras');
    const was = pid('multicam'), beside = pid('piprompter');
    process.kill(was);
    for (let i = 0; pid('multicam') === was; i++) { assert.ok(i < 300, 'started again'); await new Promise((ok) => setTimeout(ok, 100)); }
    f = await frame(8399);
    assert.equal(pid('piprompter'), beside);

    // an AI turns the page: from the prompter's remote to its own screen, and to a place in Settings. The hub is told what is then showing.
    let turn = null, at = Date.now();
    const on = [];
    page.on('request', (r) => { const u = new URL(r.url()); if (u.pathname === '/api/state') on.push(u.searchParams.get('on')); });
    await page.route('**/api/state*', async (route) => { const r = await route.fetch(); await route.fulfill({ json: { ...await r.json(), ...(turn ? { go: turn } : {}) } }); });
    const until = async (what) => { for (let i = 0; on.at(-1) !== what; i++) { assert.ok(i < 100, `showing ${what}, not ${on.at(-1)}`); await new Promise((ok) => setTimeout(ok, 100)); } };
    turn = { page: 'prompter', way: 'remote', at: ++at };
    await until('prompter.remote');
    turn = { page: 'prompter', way: 'prompter', at: ++at };
    await until('prompter.prompter');
    turn = { page: 'settings', set: 'accounts', at: ++at };
    await until('settings.accounts');
    await go('home'); // somebody goes elsewhere: they aren't turned back
    await until('home');
    await new Promise((ok) => setTimeout(ok, 2500));
    assert.equal(on.at(-1), 'home');
    await page.unroute('**/api/state*');

    // the one Update button. What the hub says about updates is made up here: this one wasn't put in by an installer.
    let version = '0.9.0', update = { version: '0.9.1', notes: 'https://example.test/new', back: '0.8.9' }, asked = null;
    await page.route('**/api/state*', async (route) => { const r = await route.fetch(); await route.fulfill({ json: { ...await r.json(), version, update } }); });
    await page.route('**/api/update', (route) => { asked = route.request().postDataJSON(); update = { ...update, doing: 'getting', percent: 40 }; return route.fulfill({ json: {} }); });
    await page.reload();
    await page.getByText('Studio 0.9.1 is ready.').waitFor();
    await page.screenshot({ path: join(pictures, '3-update.png') });
    await page.click('.update [data-do=updatelater]');
    assert.equal(await page.locator('.update').count(), 0, 'put off');
    await go('settings');
    await page.getByRole('button', { name: 'Go back to 0.8.9' }).waitFor();
    await page.screenshot({ path: join(pictures, '4-settings.png') });
    await page.getByRole('button', { name: 'Update to 0.9.1' }).click();
    await page.getByText('40%').waitFor();
    assert.deepEqual(asked, { version: '0.9.1' });
    update = { ...update, doing: 'installing' };
    await page.getByText('Updating Studio.').waitFor();
    await page.screenshot({ path: join(pictures, '5-updating.png') });
    await page.evaluate(() => { window.before = true; });
    version = '0.9.1'; update = { done: '0.9.1' };
    await page.getByText('Studio is now 0.9.1.').waitFor();
    assert.equal(await page.evaluate(() => window.before), undefined, 'the page is the new one too');
    {
    // Windows with a second screen: the script goes there, unless this one was picked, and the controller stays with it
    const wide = await browser.newContext({ viewport: { width: 1280, height: 800 }, userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140.0.0.0' });
    await wide.addInitScript(() => { localStorage.setItem('showme', '1'); Object.defineProperty(Screen.prototype, 'isExtended', { get: () => !window.oneScreen, configurable: true }); });
    const desk = await wide.newPage(), sent = [];
    await desk.route('**/api/apps/piprompter/open', (route) => { sent.push(route.request().postDataJSON().screen); return route.fulfill({ json: {} }); });
    await desk.route('**/api/state*', async (route) => { try { const r = await route.fetch(); await route.fulfill({ json: { ...await r.json(), windows: true } }); } catch { /* the page has gone */ } });
    await desk.goto(home);
    await desk.waitForSelector('.rail');
    await desk.keyboard.press('Escape');
    await desk.click('.quick [data-do=script]');
    await desk.click('.rail [data-to=prompter]');
    const press = async (name) => { const n = sent.length; await desk.getByRole('button', { name, exact: true }).click(); for (let i = 0; sent.length === n; i++) { assert.ok(i < 50, name); await desk.waitForTimeout(50); } };
    await press('Script full screen');
    await press('On this screen');
    await press('Script full screen');
    await press('On the other screen');
    await press('Script full screen');
    await desk.evaluate(() => { window.oneScreen = true; });
    await press('Script full screen');
    assert.deepEqual(sent, [2, 2, 1, 1, 2, 2, 1], 'the other screen, the one picked, and the only one');
    await desk.evaluate(() => { window.oneScreen = false; });
    await desk.click('.rail [data-to=cameras]');
    await desk.waitForFunction(() => [...document.querySelectorAll('#frames iframe')].some((f) => f.src.includes(':8399/')));
    const allows = await desk.evaluate(() => [...document.querySelectorAll('#frames iframe')].map((f) => [f.dataset.name, f.allow.includes('gamepad'), f.allow.includes('window-management')]));
    assert.deepEqual(allows.find((x) => x[0] === 'multicam'), ['multicam', false, true]);
    assert.ok(allows.filter((x) => x[0].startsWith('piprompter')).every((x) => x[1] && x[2]));
    await wide.close();
    }
    {
    // Windows with a second screen: the controller is for the script there, so the Cameras page has none, opened before it was plugged in or after
    const wide = await browser.newContext({ viewport: { width: 1280, height: 800 }, userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140.0.0.0' });
    await wide.addInitScript(() => { window.two = false; Object.defineProperty(Screen.prototype, 'isExtended', { get: () => window.two, configurable: true }); });
    const desk = await wide.newPage(), sent = [];
    await desk.route('**/api/apps/piprompter/open', (route) => { sent.push(route.request().postDataJSON().screen); return route.fulfill({ json: {} }); });
    await desk.goto(home);
    await desk.waitForSelector('.rail');
    await desk.keyboard.press('Escape');
    const allows = async (app) => { await desk.waitForFunction((x) => [...document.querySelectorAll('#frames iframe')].some((f) => f.dataset.name.startsWith(x)), app); return desk.evaluate((x) => { const f = [...document.querySelectorAll('#frames iframe')].find((y) => y.dataset.name.startsWith(x)); return ['gamepad', 'window-management'].map((y) => f.allow.includes(y)); }, app); };
    await desk.click('.rail [data-to=cameras]');
    assert.deepEqual(await allows('multicam'), [true, true], 'one screen: as before');
    await desk.evaluate(() => { window.two = true; });
    await desk.click('.rail [data-to=prompter]');
    assert.deepEqual(await allows('piprompter'), [true, true]);
    await desk.getByRole('button', { name: 'Script full screen', exact: true }).click();
    await desk.waitForFunction(() => ![...document.querySelectorAll('#frames iframe')].some((f) => f.dataset.name === 'multicam'));
    await desk.click('.rail [data-to=cameras]');
    assert.deepEqual(await allows('multicam'), [false, true]);
    assert.deepEqual(sent, [2]);
    await wide.close();
    }

    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    service.kill();
    for (const id of ['piprompter', 'multicam']) try { process.kill(pid(id)); } catch { /* it never started */ }
    rmSync(dir, { recursive: true, force: true });
  }
}
