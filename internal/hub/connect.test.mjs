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
    if (name === 'phone') await page.click('[data-do=more]');
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await page.getByRole('button', { name: 'AI', exact: true }).click();
    if (name === 'phone') await page.click('[data-do=connecting]');
    await page.waitForSelector('form[data-ask=connect]');
    await fits(); await shot('1-connect');
    // every AI, everywhere it can be used, has its own steps with the key in them
    for (const which of ['chatgpt', 'gemini', 'local', 'other']) {
      await page.click(`[data-do=which][data-to=${which}]`);
      await page.click('form[data-ask=connect] .b.p');
      await page.waitForSelector('#connected');
      const places = await page.locator('[data-do=how]').evaluateAll((all) => all.map((b) => b.dataset.to));
      for (const how of places.length ? places : ['other']) {
        if (places.length) { await page.click(`[data-do=how][data-to=${how}]`); await page.waitForSelector(`[data-to=${how}][aria-pressed=true]`); }
        assert.match(await page.locator('#connected').innerText(), /ggs_\w{26}/, `${which} ${how}: the key`);
        await fits(); await page.screenshot({ path: join(pictures, `${name}-2-${which}-${how}.png`), fullPage: true });
      }
      if (which === 'local') {
        await page.click('[data-do=how][data-to=desktop]');
        const link = new URL(await page.locator('a[href^="lmstudio:"]').getAttribute('href'));
        assert.match(JSON.parse(atob(link.searchParams.get('config'))).headers.Authorization, /^Bearer ggs_/);
      }
      await page.click('[data-do=keydone]');
      await page.click('[data-do=connecting]');
      await page.waitForSelector('form[data-ask=connect]');
    }
    await page.click('[data-do=which][data-to=claude]');
    await page.selectOption('#cando', 'record');
    await fits(); await shot('1-by-voice');
    await page.selectOption('#cando', 'do');
    await page.click('form[data-ask=connect] .b.p');
    await page.waitForSelector('#connected');
    const key = (await page.locator('#connected code').first().textContent()).trim();
    assert.match(key, /^ggs_\w+$/);
    for (const how of ['web', 'code', 'desktop']) {
      await page.click(`[data-do=how][data-to=${how}]`);
      await page.waitForSelector(`[data-to=${how}][aria-pressed=true]`);
      await fits(); await shot(`2-${how}`);
    }
    await page.click('[data-do=keydone]');
    await page.waitForSelector('#connected', { state: 'detached' });
    assert.ok(!(await page.content()).includes(key), 'the key is shown once');

    // the page an AI on the internet sends the person to, by the other door
    await fetch(`${home}api/connector/switch`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"away":true}' });
    const door = 'http://127.0.0.1:8090/studio', to = 'https://chatgpt.com/connector_platform_oauth_redirect';
    const { client_id } = await (await fetch(`${door}/register`, { method: 'POST', body: JSON.stringify({ redirect_uris: [to] }) })).json();
    const there = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
    const refused = [];
    there.on('console', (m) => { if (/Security Policy/.test(m.text())) refused.push(m.text()); });
    await there.goto(`${door}/authorize?${new URLSearchParams({ response_type: 'code', client_id, redirect_uri: to, state: 's', code_challenge: 'a'.repeat(43), code_challenge_method: 'S256' })}`);
    await there.screenshot({ path: join(pictures, `${name}-4-sign-in.png`) });
    assert.ok(await there.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name}: the sign-in page fits`);
    await there.fill('#key', 'ggs_wrong');
    await there.keyboard.press('Enter');
    await there.waitForSelector('#wrong');
    await there.fill('#key', key);
    const [left] = await Promise.all([there.waitForRequest((r) => r.url().startsWith(to)), there.click('button.p')]);
    assert.ok(new URL(left.url()).searchParams.get('code'), 'ChatGPT gets its code');
    assert.deepEqual(refused, []);
    await there.close();

    const ask = async (tool, args) => {
      const r = await fetch(`${home}mcp`, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: `Bearer ${key}` }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: tool, arguments: args } }) });
      return JSON.parse((await r.json()).result.content[0].text);
    };
    await page.getByRole('button', { name: 'Home', exact: true }).click();
    const before = asked.length;
    for (const yes of [false, true]) {
      const { request } = await ask('record_cameras', { recording: true });
      await page.waitForSelector(`#ask-${request}`, { timeout: 15000 });
      assert.equal(asked.length, before, 'nothing happens until the yes');
      await fits(); await shot('3-question');
      await page.click(`#ask-${request} [data-yes=${yes}]`);
      await page.waitForSelector(`#ask-${request}`, { state: 'detached' });
      assert.equal((await ask('check_request', { request })).state, yes ? 'done' : 'the person said no');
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
