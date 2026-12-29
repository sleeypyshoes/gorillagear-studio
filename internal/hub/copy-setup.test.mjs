// Copy my setup, in a real browser: a computer is connected to a Pi that is set up, and gets everything with one Allow, then a new
// device is set up from the computer, and the computer's accounts are taken off.
//   node internal/hub/copy-setup.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { networkInterfaces, tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'copy-setup')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const near = Object.values(networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal)?.address; // a machine never has to ask itself
assert.ok(near, 'this needs a network');
const wait = (ms) => new Promise((ok) => setTimeout(ok, ms));
const FIRST = 8541, dirs = [], all = [];
const NONE = { delivery: { destination: 'none' } }, DRIVE = { delivery: { destination: 'drive' } };

// make starts a machine, with as much of a prompter as a copy needs.
async function make(kind, machine, after, accounts) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-copy-')), port = FIRST + all.length, m = { machine, port, at: `http://127.0.0.1:${port}/`, after, accounts };
  dirs.push(dir);
  m.parts = createServer((q, a) => {
    let text = '';
    q.on('data', (d) => { text += d; }).on('end', () => {
      const send = (v) => { a.setHeader('Content-Type', 'application/json'); a.end(JSON.stringify(v)); };
      if (q.url === '/api/ping') return send({ id: 'piprompter', suite: 1, version: '9.0.0', busy: [] });
      const said = text ? JSON.parse(text) : {};
      if (q.url === '/copy-setup/give') return send({ version: 1, after: m.after, ...(said.accounts ? { accounts: m.accounts } : {}) });
      if (q.url === '/copy-setup/take') {
        if (said.after) m.after = said.after;
        for (const [k, v] of Object.entries(said.accounts || {})) { if (v) m.accounts[k] = v; else delete m.accounts[k]; }
      }
      return send({});
    });
  });
  await new Promise((ok) => m.parts.listen(port + 20, '127.0.0.1', ok));
  mkdirSync(join(dir, 'apps'), { recursive: true });
  writeFileSync(join(dir, 'apps', 'piprompter.json'), JSON.stringify({ suite: 1, id: 'piprompter', name: 'PiPrompter', kind: 'app', version: '9.0.0', launch: [], serves: { port: port + 20, ping: '/api/ping', page: '/' } }));
  m.process = spawn(hub, ['--service', '--port', String(port), '--dir', dir, '--kind', kind, '--machine', machine], { stdio: 'ignore' });
  all.push(m);
  for (let i = 0; ; i++) { try { await fetch(m.at); break; } catch (e) { if (i > 60) throw e; await wait(100); } }
  return m;
}
const send = async (m, path, what) => { const r = await fetch(m.at + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) }); assert.ok(r.ok, `${path}: ${r.status}`); };

const browser = await chromium.launch(), errors = [];
try {
  const pi = await make('pi', 'autocue', DRIVE, { drive: { refresh: 'pi-drive-secret' }, claude: { key: 'pi-claude-secret' } });
  const pc = await make('windows', 'studio-pc', NONE, {});
  const spare = await make('pi', 'spare-pi', NONE, {});
  await send(pc, 'api/pin', { on: false });
  for (const m of [pi, spare]) { await send(m, 'api/pin', { pin: '5150', on: true }); await send(m, 'api/settings', { open_to_network: true }); }
  const open = async (m) => {
    const page = await (await browser.newContext({ viewport: { width: 1280, height: 860 } })).newPage();
    page.setDefaultTimeout(12000);
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('dialog', (d) => d.accept());
    await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
    await page.route('**/api/found', (r) => r.fulfill({ json: { studios: [] } }));
    await page.goto(m.at);
    await page.waitForSelector('#home');
    return page;
  };
  const fits = async (page, name) => {
    for (const [size, width, height] of [['wide', 1280, 860], ['pi', 800, 480], ['phone', 390, 844], ['small-phone', 320, 568]]) {
      await page.setViewportSize({ width, height });
      await wait(200);
      await page.screenshot({ path: join(pictures, `${name}-${size}.png`), fullPage: true });
      assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll('.copy-card *,.asks *,.copy-page *')].filter((e) => !e.closest('svg') && e.getBoundingClientRect().right > innerWidth + 1).map((e) => e.outerHTML.slice(0, 90))), [], `${name}, ${size}`);
    }
    await page.setViewportSize({ width: 1280, height: 860 });
  };
  const connect = async (page, m) => {
    await page.locator('[data-do=adddevice]').locator('visible=true').first().click();
    await page.locator('#adddevice [data-to=pi]').click();
    await page.getByText('Type its address instead').click();
    await page.fill('#joinat', `${near}:${m.port}`);
    await page.locator('[data-add=jointyped]').click();
  };
  const shown = (page, where) => page.locator(`${where} .copy-num`).first().innerText();
  const [onPC, onPi, onSpare] = [await open(pc), await open(pi), await open(spare)];

  // the Pi is set up and the computer isn't: one Allow on the Pi connects it and copies everything
  await connect(onPC, pi);
  await onPC.locator('#adddevice').getByText('Press Allow on autocue').waitFor();
  const card = onPi.locator('.asks', { hasText: 'Let studio-pc in, and give it your setup?' });
  await card.waitFor();
  assert.equal(await shown(onPi, '.asks'), await shown(onPC, '#adddevice'));
  assert.equal(await onPi.locator('.asks').count(), 1, 'one question, not two');
  assert.match(await card.innerText(), /2 accounts/);
  await fits(onPi, 'allow');
  await fits(onPC, 'asking');
  assert.deepEqual(pc.accounts, {});
  await card.getByRole('button', { name: 'Allow', exact: true }).click();
  await onPC.locator('#adddevice').getByText('This one is set up').waitFor();
  assert.deepEqual([pc.after, pc.accounts], [DRIVE, pi.accounts]);
  await fits(onPC, 'done');
  assert.ok(!/secret/.test(await onPC.content() + await onPi.content()), 'no key on a page');
  await onPC.locator('#adddevice').getByRole('button', { name: 'Finished' }).click();
  await onPC.keyboard.press('Escape');

  // Settings says so
  await onPC.goto(`${pc.at}`);
  const settings = async () => { await onPC.locator('.nav [data-to=settings]').first().click(); await onPC.locator('[data-to=copy]').first().click(); await onPC.waitForSelector('.copy-page'); };
  await settings();
  await onPC.locator('.copy-page', { hasText: 'autocue' }).getByRole('button', { name: 'Stop' }).waitFor();
  await fits(onPC, 'settings');

  // the spare has nothing on it, so the computer sets it up. The keys wait for a yes on both
  await connect(onPC, spare);
  await onPC.locator('#adddevice').getByText('Does spare-pi show this number?').waitFor();
  const asked = onSpare.locator('.asks', { hasText: 'set this device up the same way?' });
  await asked.waitFor();
  assert.equal(await shown(onSpare, '.asks'), await shown(onPC, '#adddevice'));
  await fits(onSpare, 'given');
  await fits(onPC, 'giving');
  await asked.getByRole('button', { name: 'Allow', exact: true }).click();
  await wait(2500);
  assert.deepEqual(spare.accounts, {});
  await onPC.locator('#adddevice').getByRole('button', { name: 'They match', exact: true }).click();
  await onPC.locator('#adddevice').getByText('spare-pi is set up like this one').waitFor();
  assert.deepEqual([spare.after, spare.accounts], [DRIVE, pi.accounts]);
  await onPC.locator('#adddevice').getByRole('button', { name: 'Finished' }).click();
  await onPC.keyboard.press('Escape');

  // before it is hired out
  await settings();
  await onPC.locator('[data-do=copyoff][data-machine=this]').click();
  await onPC.getByText('Your accounts are off studio-pc').waitFor();
  assert.deepEqual(pc.accounts, {});
  assert.equal(Object.keys(pi.accounts).length, 2, 'the Pi keeps its own');

  // both are set up: it asks which one to go by, and connecting alone copies nothing
  spare.after = NONE; spare.accounts = { drive: { refresh: 'spares-own' } };
  const other = await make('windows', 'laptop', NONE, { claude: { key: 'laptops-own' } });
  await send(other, 'api/pin', { on: false });
  const onOther = await open(other);
  await connect(onOther, spare);
  await onOther.locator('#adddevice').getByText('Which one should they both go by?').waitFor();
  await fits(onOther, 'which');
  await onOther.getByRole('button', { name: 'Only connect them, copy nothing' }).click();
  await onOther.locator('#adddevice').getByText('Press Allow on spare-pi').waitFor();
  await onSpare.locator('.asks', { hasText: 'laptop' }).getByRole('button', { name: 'Allow' }).click();
  await onOther.getByText('Connected to spare-pi').waitFor();
  assert.deepEqual(other.accounts, { claude: { key: 'laptops-own' } });
  assert.deepEqual(errors, []);
  console.log('ok');
} catch (e) {
  for (const [i, c] of browser.contexts().entries()) for (const p of c.pages()) await p.screenshot({ path: join(pictures, `failed-${i}.png`) }).catch(() => {});
  throw e;
} finally {
  await browser.close();
  for (const m of all) { m.process.kill(); m.parts.close(); m.parts.closeAllConnections(); }
  await wait(300);
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
}
