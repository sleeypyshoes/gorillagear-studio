// The Editor page in a real browser, at four sizes, with no AI and no Premiere: start an edit, add the videos, write and approve
// their posts, and say what is posted. premiere.test.mjs does the same with an AI and a stand-in for Premiere.
//   node internal/hub/editor.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'editor')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();

async function walk(name, width, height, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-editor-')), home = `http://127.0.0.1:${port}/`;
  const running = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore', env: { ...process.env, HOME: dir, USERPROFILE: dir } });
  const page = await browser.newPage({ viewport: { width, height } });
  page.setDefaultTimeout(8000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1')); // no offer of the guide
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => d.accept());
  let shots = 0;
  const shot = async (what) => {
    await page.waitForTimeout(150);
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *, .rail *')].filter((x) => { const r = x.getBoundingClientRect(); return r.width && (r.right > innerWidth + 1 || r.left < -1); }).map((x) => x.className || x.tagName));
    assert.deepEqual(wide, [], `${name}, ${what}: something runs off the side`);
    const menu = await page.evaluate(() => { const all = [...document.querySelectorAll('.rail .ri')].map((x) => x.getBoundingClientRect()).filter((r) => r.height); return all.length ? [all.at(-1).bottom <= innerHeight + 1, all.every((r, i) => !i || r.top >= all[i - 1].bottom - 1)] : [true, true]; });
    assert.deepEqual(menu, [true, true], `${name}, ${what}: the menu doesn't fit`);
    await page.screenshot({ path: join(pictures, `${name}-${++shots}-${what}.png`) });
  };
  const says = (text) => page.waitForFunction((t) => document.querySelector('.note')?.textContent.includes(t), text, { timeout: 8000 });
  const post = (path, body) => fetch(home + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then((r) => r.json());
  try {
    for (let i = 0; ; i++) { try { await fetch(`${home}api/state`); break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await page.goto(home);
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=editor]:visible').click();
    await page.waitForSelector('#ed-what');
    assert.match(await page.innerText('#ed-what'), /Nothing to edit yet/);
    await shot('nothing-yet');
    await post('api/projects', { action: 'start', name: 'Bike review' });
    await page.waitForSelector('#ed-project');
    assert.match(await page.innerText('#ed-app'), /isn’t on this computer/);
    await page.click('[data-do=edapp][data-to=resolve]');
    assert.match(await page.innerText('#ed-app'), /can’t work in Resolve yet/);
    await shot('connect');
    await page.click('[data-do=edstart]');
    await page.waitForSelector('#ed-steps');
    await page.click('button.ed-step >> nth=0');
    await page.waitForFunction(() => document.querySelector('button.ed-step').getAttribute('aria-pressed') === 'true');
    await shot('edit');

    await page.click('.ed-tabs [data-to=videos]');
    for (const [kind, called] of [['long', 'The whole review'], ['short', 'The brakes'], ['short', 'Up the hill']]) {
      const n = await page.locator('main [id^="v-"]').count();
      await page.click(`[data-do=edkind][data-to=${kind}]`);
      await page.fill('#ed-name', called);
      await page.keyboard.press('Enter');
      await page.waitForFunction((x) => document.querySelectorAll('main [id^="v-"]').length === x, n + 1);
    }
    await shot('videos');

    // the menu on a video, by the right button and by its dots, and the same by the keyboard
    const names = () => page.locator('.shorts h3').allTextContents(), card = (name) => page.locator('.sh', { hasText: name }).first();
    const now = (want) => page.waitForFunction((w) => [...document.querySelectorAll('.shorts h3')].map((x) => x.textContent).join() === w, want.join());
    await card('The brakes').click({ button: 'right' });
    assert.deepEqual(await page.locator('.menu button span').allTextContents(), ['Write its post', 'Rename', 'Duplicate', 'Take it off'], 'only what can be done');
    await shot('menu');
    await page.locator('.menu button', { hasText: 'Duplicate' }).click();
    await now(['The brakes', 'The brakes copy', 'Up the hill']);
    await card('The brakes copy').locator('[data-org=dots]').click();
    await page.locator('.menu button', { hasText: 'Rename' }).click();
    await page.keyboard.type('More brakes');
    await page.keyboard.press('Enter');
    await now(['The brakes', 'More brakes', 'Up the hill']);
    await card('More brakes').locator('[data-org=dots]').focus();
    await page.keyboard.press('Delete');
    await says('More brakes is off the list');
    await now(['The brakes', 'Up the hill']);
    await page.keyboard.press('Control+z');
    await now(['The brakes', 'More brakes', 'Up the hill']);
    await card('More brakes').locator('[data-do=eddrop]').click();
    await now(['The brakes', 'Up the hill']);
    assert.deepEqual(await names(), ['The brakes', 'Up the hill']);
    await page.locator('.shorts [data-do=edpost]').first().click();
    await page.waitForSelector('#ed-post');
    await page.click('[data-do=edapprove]');
    await says('title');
    await page.fill('[data-ed=title]', 'Why are these brakes so loud?');
    await page.fill('[data-ed=words]', 'They squeal.\nWe find out why.');
    await page.fill('[data-ed=tags]', '#cycling #brakes');
    await page.click('[data-do=edplace][data-to=TikTok]');
    await page.waitForFunction(() => document.querySelector('[data-do=edplace][data-to=TikTok]').getAttribute('aria-pressed') === 'true');
    assert.equal(await page.inputValue('[data-ed=title]'), 'Why are these brakes so loud?', 'what was typed is kept');
    await shot('post');
    await page.click('[data-do=edapprove]');
    await says('Here’s the next one');
    assert.deepEqual((await (await fetch(`${home}api/editor`)).json()).now.videos[1].post.places, ['YouTube', 'TikTok'], 'one save does not undo another');
    await page.waitForFunction(() => document.querySelector('#ed-post h2').textContent === 'The whole review');
    assert.equal(await page.inputValue('[data-ed=title]'), '');
    await page.click('#ed-next [data-to=out]');
    await page.waitForSelector('.out');
    assert.equal(await page.locator('.out').count(), 1);
    assert.equal(await page.locator('.out [data-do=copytext] >> nth=1').getAttribute('data-text'), 'They squeal.\nWe find out why.\n\n#cycling #brakes');
    await page.click('[data-do=edposted]');
    await page.waitForFunction(() => /Posted, \d/.test(document.querySelector('.out').textContent));
    await shot('out');

    // changing the app, and going to another project and back
    await page.click('.pj-back');
    await page.click('[data-do=edsetup]');
    await page.click('[data-do=edapp][data-to=finalcut]');
    await page.click('[data-do=edstart]');
    await page.waitForFunction(() => /In Final Cut Pro/.test(document.querySelector('main').textContent));
    assert.equal((await (await fetch(`${home}api/editor`)).json()).now.videos.length, 3, 'the videos stay');
    await page.click('[data-do=edother]');
    await page.click('[data-do=edshow]');
    await page.waitForSelector('#ed-steps');
    assert.deepEqual(errors, []);
  } catch (e) {
    await page.screenshot({ path: join(pictures, `${name}-failed.png`) }).catch(() => {});
    e.message = `${name}: ${e.message} ${errors.join(', ')}`;
    throw e;
  } finally {
    await page.close();
    running.kill();
    await new Promise((done) => (running.exitCode === null && running.signalCode === null ? running.once('exit', done) : done()));
    rmSync(dir, { recursive: true, force: true });
  }
}

try {
  const all = await Promise.allSettled([walk('desktop', 1440, 900, 8411), walk('small', 1024, 600, 8412), walk('pi', 800, 480, 8413), walk('phone', 390, 844, 8414)]);
  for (const one of all) if (one.status === 'rejected') throw one.reason;
  console.log('All right. Pictures:', pictures);
} finally { await browser.close(); }
