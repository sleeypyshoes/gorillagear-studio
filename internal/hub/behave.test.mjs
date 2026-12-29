// How Claude behaves, in a real browser: set for every chat and for one project, by hand and by an AI that is told "from now on".
//   node internal/hub/behave.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'behave')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();

async function at(name, width, height, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-behave-')), home = `http://127.0.0.1:${port}/`;
  const service = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 }), errors = [];
  page.setDefaultTimeout(8000);
  page.on('pageerror', (e) => errors.push(e.message));
  try {
    for (let i = 0; ; i++) {
      try { await page.goto(home); break; } catch (e) { if (i > 80) throw e; await new Promise((ok) => setTimeout(ok, 100)); }
    }
    const send = async (path, what, more = {}) => (await fetch(`${home}${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json', ...more }, body: JSON.stringify(what) })).json();
    const { key } = await send('api/connector/ais', { name: 'Claude', can: 'all' }), { id } = await send('api/projects', { name: 'The Last Shot' });
    await send('api/projects', { name: 'Potato history' });
    const now = async () => (await (await fetch(`${home}api/connector`)).json()).behave;
    const until = async (is, what) => { for (let i = 0; ; i++) { const b = await now(); if (is(b)) return; assert.ok(i < 50, `${name}: ${what}: ${JSON.stringify(b)}`); await new Promise((ok) => setTimeout(ok, 100)); } };
    const tell = async (args) => JSON.parse((await send('mcp', { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'how_to_behave', arguments: args } }, { Accept: 'application/json, text/event-stream', Authorization: `Bearer ${key}` })).result.content[0].text);
    const shot = async (n) => {
      await page.waitForTimeout(250);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name} ${n}: it fits`);
      const cut = await page.evaluate(() => [...document.querySelectorAll('#behave button, #behave h2')].filter((x) => x.scrollWidth > x.clientWidth + 1).map((x) => x.textContent));
      assert.deepEqual(cut, [], `${name} ${n}: nothing is cut off`);
      await page.screenshot({ path: join(pictures, `${name}-${n}.png`), fullPage: true });
    };
    const says = (text) => page.locator('#behave', { hasText: text }).waitFor();
    const pick = (group, button) => page.getByRole('group', { name: group }).getByRole('button', { name: button, exact: true }).click();
    const picked = (group) => page.getByRole('group', { name: group }).locator('[aria-pressed=true]').textContent();

    await page.waitForSelector('#showme .sm-card');
    await page.keyboard.press('Escape');
    const settings = async () => {
      if (name === 'phone') await page.click('[data-do=more]');
      await page.getByRole('button', { name: 'Settings', exact: true }).click();
      await page.click('.set-list [data-to=accounts]');
    };
    await settings();
    const row = page.locator('.set', { hasText: 'How Claude behaves' });
    await row.getByText('Brief. Silent while you record.', { exact: true }).waitFor();
    await shot('1-accounts');
    await row.getByRole('button').click();
    assert.equal(await picked('How much it says'), 'Brief');
    assert.equal(await picked('While you’re recording'), 'Silent');
    await says('None yet.');
    await shot('2-as-it-comes');

    await pick('How much it says', 'Chatty');
    await says('what it would do next');
    await pick('While you’re recording', 'Answers me');
    await until((b) => b.talk === 'chatty' && b.take === 'answers', 'both were picked');
    const box = page.locator('#bh-words');
    await box.pressSequentially('Camera A is always the wide one. ');
    await page.waitForSelector('.bh-saved');
    await page.waitForTimeout(3500); // the page asks the hub again meanwhile
    await box.pressSequentially('Two takes.');
    await until((b) => b.words === 'Camera A is always the wide one. Two takes.', 'typed with a pause');
    // An AI adds one while the page is open, also with the keyboard still in the box
    await page.waitForTimeout(3000);
    await tell({ add: 'Always use the big microphone.' });
    await page.waitForFunction(() => document.getElementById('bh-words').value.endsWith('Two takes.\nAlways use the big microphone.'));
    await tell({ project: id, say: 'brief', add: 'The guest is called Sam.' });
    await says('Brief, its own instructions');
    await shot('3-chatty');
    await page.getByRole('button', { name: 'Change The Last Shot' }).click();
    await page.locator('#behave h2', { hasText: 'The Last Shot' }).waitFor();
    assert.equal(await box.inputValue(), 'The guest is called Sam.');
    await says('Your usual is Answers me.');
    await shot('4-from-settings');
    await page.click('[data-do=bhback]');
    await says('Projects that are different');
    assert.ok((await box.inputValue()).startsWith('Camera A'), 'the box is the other one again');
    await page.click('[data-do=bhback]');
    await row.getByText('Chatty. Answers you while you record. Your own instructions too.', { exact: true }).waitFor();

    // From a project's own menu
    await page.locator('.nav [data-to=projects]:visible').click();
    for (const [project, words] of [['The Last Shot', 'The guest is called Sam.'], ['Potato history', '']]) {
      const its = page.locator('.fr:visible, .tree .t:visible', { hasText: project }).first(); // in the list, or with room, at the side
      await its.hover();
      await its.getByRole('button', { name: /more|menu/i }).last().click();
      if (words) await shot('5-menu');
      await page.getByRole('menuitem', { name: 'How Claude behaves' }).click();
      await page.locator('#behave h2', { hasText: project }).waitFor();
      await page.waitForFunction((t) => document.getElementById('bh-words')?.value === t, words);
      if (words) {
        await shot('6-project');
        await page.click('[data-do=bhusual]');
        await until((b) => !b.projects.length, 'back to the usual');
        assert.equal(await box.inputValue(), '', 'its box is empty again');
        assert.equal(await page.locator('[data-do=bhusual]').count(), 0);
      } else {
        await pick('While you’re recording', 'Silent');
        await box.fill('Say potato.');
        await page.click('[data-do=bhback]'); // straight after typing
        await until((b) => b.projects[0]?.words === 'Say potato.' && b.projects[0].take === 'silent', 'kept on the way out');
      }
      if (words) await page.click('[data-do=bhback]');
      await page.waitForSelector('.fr:visible, .tree .t:visible');
    }
    // Another page, and back: it isn't in the way
    await page.locator('.nav [data-to=home]:visible').click();
    await settings();
    await page.waitForSelector('.set-hd h2:text-is("Accounts and AI")');
    await page.fill('#find', 'chatty');
    await page.locator('.hit', { hasText: 'How Claude behaves' }).click();
    await row.getByRole('button').waitFor();
    assert.deepEqual(errors, []);
  } catch (e) {
    await page.screenshot({ path: join(pictures, `${name}-failed.png`) }).catch(() => {});
    throw e;
  } finally {
    await page.close();
    service.kill();
    await new Promise((ok) => setTimeout(ok, 300));
    rmSync(dir, { recursive: true, force: true });
  }
}

try {
  const all = await Promise.allSettled([at('computer', 1280, 800, 8421), at('pi', 800, 480, 8422), at('phone', 390, 844, 8423)]);
  for (const r of all) if (r.status === 'rejected') console.error(r.reason);
  assert.ok(all.every((r) => r.status === 'fulfilled'));
  console.log('ok');
} finally { await browser.close(); }
