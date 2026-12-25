// Connecting an AI in a real browser: the key is shown once, a question comes up on every page, and only a person's yes does the thing.
//   node internal/hub/connect.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'connect')] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'hub-connect-')), port = 8391, home = `http://127.0.0.1:${port}/`;
mkdirSync(pictures, { recursive: true });

// a stand-in for Multicam, which counts what it is asked to record
const asked = [];
const cameras = createServer((q, r) => {
  let body = '';
  q.on('data', (d) => { body += d; }).on('end', () => {
    if (q.url === '/api/record_all') asked.push(JSON.parse(body).on);
    r.setHeader('Content-Type', 'application/json');
    r.end(JSON.stringify(q.url === '/api/ping' ? { suite: 1, id: 'multicam', name: 'Multicam', version: '9', busy: [] } : { ok: true, errors: { a: null } }));
  });
});
await new Promise((ok) => cameras.listen(0, '127.0.0.1', ok));
mkdirSync(join(dir, 'apps'));
writeFileSync(join(dir, 'apps', 'multicam.json'), JSON.stringify({ id: 'multicam', name: 'Multicam', kind: 'app', launch: [], serves: { port: cameras.address().port, page: '/' } }));

const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
const browser = await chromium.launch();
try {
  for (const [name, width, height] of [['computer', 1280, 800], ['phone', 390, 844]]) {
    const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    const shot = (n) => page.screenshot({ path: join(pictures, `${name}-${n}.png`) });
    const fits = async () => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name}: it fits`);
    for (let i = 0; ; i++) {
      try { await page.goto(home); break; } catch (e) { if (i > 40) throw e; await new Promise((ok) => setTimeout(ok, 100)); }
    }
    await page.waitForSelector('#showme .sm-card');
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await page.getByRole('button', { name: 'AI', exact: true }).click();
    if (name === 'phone') await page.click('[data-do=connecting]');
    await page.waitForSelector('form[data-ask=connect]');
    await fits(); await shot('1-connect');
    await page.click('form[data-ask=connect] .b.p');
    await page.waitForSelector('#connected');
    const key = (await page.locator('#connected code').first().textContent()).trim();
    assert.match(key, /^ggs_\w+$/);
    for (const how of ['web', 'code', 'other', 'desktop']) {
      await page.click(`[data-do=how][data-to=${how}]`);
      await page.waitForSelector(`[data-to=${how}][aria-pressed=true]`);
      await fits(); await shot(`2-${how}`);
    }
    await page.click('[data-do=keydone]');
    await page.waitForSelector('#connected', { state: 'detached' });
    assert.ok(!(await page.content()).includes(key), 'the key is shown once');

    const call = async (tool, args) => {
      const r = await fetch(`${home}mcp`, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: `Bearer ${key}` }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: tool, arguments: args } }) });
      return JSON.parse((await r.json()).result.content[0].text);
    };
    await page.getByRole('button', { name: 'Home', exact: true }).click();
    const before = asked.length;
    for (const yes of [false, true]) {
      const { request } = await call('record_cameras', { recording: true });
      await page.waitForSelector(`#ask-${request}`, { timeout: 15000 });
      assert.equal(asked.length, before, 'nothing happens until the yes');
      await fits(); await shot('3-question');
      await page.click(`#ask-${request} [data-yes=${yes}]`);
      await page.waitForSelector(`#ask-${request}`, { state: 'detached' });
      assert.equal((await call('check_request', { request })).state, yes ? 'done' : 'the person said no');
    }
    assert.deepEqual(asked.slice(before), [true], 'only the yes recorded, once');
    assert.deepEqual(errors, []);
    await page.close();
  }
  console.log('ok');
} finally {
  await browser.close();
  service.kill();
  cameras.close();
  rmSync(dir, { recursive: true, force: true });
}
