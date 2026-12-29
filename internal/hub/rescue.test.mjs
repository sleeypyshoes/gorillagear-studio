// Rescue footage in a real browser, at four sizes, with a made-up card (testdata/card.img.gz) and a video that stopped.
//   node internal/hub/rescue.test.mjs <the hub, built> [folder for pictures] [cmd/standins, built, for a recording's own menu]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { gunzipSync } from 'node:zlib';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'rescue'), standins] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();
const sample = (name) => gunzipSync(readFileSync(new URL(`testdata/${name}.gz`, import.meta.url)));
const card = { id: 'E:', name: 'Untitled', place: 'E:', size: 320e9, opens: true, camera: 'Sony A7 IV' };

async function walk(name, width, height, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-rescue-')), base = `http://127.0.0.1:${port}/`, home = join(dir, 'home'), videos = join(home, 'Videos');
  mkdirSync(videos, { recursive: true });
  const image = join(dir, 'card.img');
  writeFileSync(image, sample('card.img'));
  writeFileSync(join(videos, 'C0002.MP4'), sample('stopped.mp4'));
  writeFileSync(join(videos, 'C0001.MP4'), sample('good.mp4'));
  writeFileSync(join(videos, 'C0003.MP4'), Buffer.alloc(3e6));
  const running = spawn(hub, ['--service', '--port', String(port), '--dir', join(dir, 'studio')], { stdio: 'ignore', env: { ...process.env, HOME: home, USERPROFILE: home } });
  const page = await browser.newPage({ viewport: { width, height } });
  page.setDefaultTimeout(8000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => d.accept());
  // What this machine has no card for is laid over what the hub says.
  let over = null;
  await page.route('**/api/rescue', async (route) => {
    if (route.request().method() !== 'GET' || !over) return route.continue();
    const r = await route.fetch();
    return route.fulfill({ response: r, json: { ...(await r.json()), ...over } });
  });
  let shots = 0;
  const shot = async (what) => {
    await page.waitForTimeout(150);
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *')].filter((x) => { const r = x.getBoundingClientRect(); return r.width > 1 && (r.right > innerWidth + 1 || r.left < -1); }).map((x) => x.className || x.tagName));
    assert.deepEqual(wide, [], `${name}, ${what}: something runs off the side`);
    await page.screenshot({ path: join(pictures, `${name}-${String(++shots).padStart(2, '0')}-${what}.png`) });
  };
  const has = (text) => page.waitForFunction((t) => document.querySelector('main').textContent.includes(t), text, { timeout: 8000 }).catch(() => { throw new Error(`never said “${text}”`); });
  const press = (text) => page.locator('main button', { hasText: text }).first().click();
  const settings = async () => {
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=settings]:visible').click();
  };
  try {
    for (let i = 0; ; i++) { try { await fetch(`${base}api/state`); break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await page.goto(base);
    await settings();
    await page.locator('[data-do=page][data-to=settings][data-at=storage], [data-do=setpart][data-to=storage], [data-to=storage]').first().click();
    await page.click('main [data-do=rsgo]');
    await has('Which cameras it knows');
    await shot('start');

    over = { can: true, cards: [] };
    await press('Get clips back from a card');
    await has('Put the card in');
    await shot('no-card');
    over = { can: true, cards: [card, { ...card, id: 'F:', name: '', camera: '', opens: false, size: 128e9 }] };
    await has('Card from a Sony A7 IV');
    await shot('choose');
    await page.click('[data-do=rscard][data-to="F:"]');
    await has('A card that won’t open');
    assert.equal(await page.getAttribute('[data-do=rsway][data-to=bad]', 'aria-pressed'), 'true');
    over = { phase: 'looking', card, done: 121e9, all: 320e9, clips: 84 };
    await has('84 files so far');
    await shot('looking');
    over = null;

    const said = await page.evaluate(async (path) => (await fetch('/api/rescue', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ do: 'look', path }) })).status, image);
    assert.equal(said, 200);
    await has('Found 7 lost clips');
    await has('Only part of it is left');
    await shot('found');
    assert.equal(await page.locator('.rs-clip').count(), 5, 'three of the long day, one of the other and the part');
    await press('Show all 5');
    await page.waitForFunction(() => document.querySelectorAll('.rs-clip').length === 7);
    await page.click('#day-2026-12-26 [data-do=rsday]');
    await page.waitForFunction(() => document.querySelector('.rs-save strong').textContent.startsWith('2 clips'));
    await page.locator('.rs-save').scrollIntoViewIfNeeded();
    await shot('two-chosen');
    await press('Change folder');
    await has('Where to save them');
    await page.locator('[data-do=rsinto]', { hasText: 'Videos' }).first().click();
    await has(videos);
    await shot('folder');
    await press('Save here');
    await has('To Videos, Rescued');
    await press('Save these');
    await has('2 clips are saved');
    await has('Don’t use the card yet');
    await shot('saved');
    await press('Copy to another drive');
    await has('Copy to another drive');
    await page.fill('[name=rspath]', videos);
    await page.click('[data-ask=rspath] button');
    await has(videos);
    await press('Copy here');
    await has('the same drive');
    await press('Back');
    await press('Back to the clips');
    await has('Found 7 lost clips');
    over = { phase: 'saving', done: 90e9, all: 188e9, clips: 57, of: 118, where: 'Videos, Rescued', card };
    await has('Clip 57 of 118');
    await shot('saving');
    over = { phase: 'nothing', unknown: 3, days: [], card };
    await has('signs of 3 clips');
    await shot('nothing');
    over = null;
    await has('Found 7 lost clips');
    await press('Choose another card');
    await has('Studio only reads the card');

    await press('Rescue footage');
    await press('Repair a video that won’t play');
    await has('The broken one');
    await shot('repair');
    await press('Choose it');
    await page.locator('[data-do=rsinto]', { hasText: 'Videos' }).first().click();
    await has('Won’t play');
    await shot('choose-video');
    await page.locator('[data-do=rsfile]', { hasText: 'C0002' }).click();
    await press('Repair it');
    await has('It should play again');
    await has('Studio learned from C0001.MP4');
    await shot('repaired');
    assert.ok(existsSync(join(videos, 'C0002 repaired.MP4')));
    await press('Repair another');
    await press('Choose it');
    await page.fill('[name=rspath]', join(videos, 'C0003.MP4'));
    await page.click('[data-ask=rspath] button');
    await has('C0003.MP4');
    await press('Repair it');
    await has('This one can’t be repaired');
    await shot('empty');
    await press('Look on the card');
    await has('Get clips back from a card');

    // Clips coming in is a page of Projects: a way in at any time, a line at the top while some are, and a link in Storage
    const toProjects = async () => { if (width < 600) await page.click('[data-do=more]'); await page.locator('.nav [data-to=projects]:visible').click(); };
    const at = () => page.evaluate(() => [...document.querySelectorAll('.nav [aria-current]')].filter((x) => x.offsetWidth).map((x) => x.dataset.to).join());
    await toProjects();
    await press('Bring in clips');
    await has('Something missing?');
    assert.equal(await at(), 'projects', 'the menu still says Projects');
    await page.click('.top >> text=Back to Projects');
    await has('Clips on a camera or its card?');
    await page.route(/\/api\/state(\?on=.*)?$/, async (r) => {
      const res = await r.fetch(), json = await res.json();
      return r.fulfill({ response: res, json: { ...json, status: { ...json.status, clips: { line: 'Copying 3 of 12 from the A7 IV.' } } } });
    });
    await has('Copying 3 of 12');
    assert.equal(await page.locator('main button', { hasText: 'Bring in clips' }).count(), 0, 'one way in at a time');
    await shot('projects-clips');
    await settings(); // from Projects it opens at Storage
    await page.locator('main [data-to=clips]').click();
    await has('Something missing?');
    await page.click('.top >> text=Back to Settings');
    await page.locator('main [data-to=clips]').waitFor();
    await toProjects();
    await press('See the clips');
    await has('Something missing?');
    await shot('clips');
    await press('Look for lost clips');
    await has('Get clips back from a card');
    assert.deepEqual(errors, []);
    console.log(`${name}: fine`);
  } catch (e) {
    await page.screenshot({ path: join(pictures, `${name}-wrong.png`) });
    throw Object.assign(e, { message: `${name}: ${e.message} ${errors}` });
  } finally {
    await page.close();
    running.kill();
    rmSync(dir, { recursive: true, force: true });
  }
}

/** “Repair a video in it”, in a recording's menu, begins in that recording's folder. */
async function menu(port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-rescue-')), base = `http://127.0.0.1:${port}/`, env = { ...process.env, DISPLAY: process.env.DISPLAY || ':99' };
  const running = [spawn(standins, ['-dir', dir, '-scene', 'days'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', String(port), '--dir', join(dir, 'studio')], { stdio: 'ignore', env })];
  const page = await browser.newPage({ viewport: { width: 1200, height: 800 } });
  page.setDefaultTimeout(8000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  try {
    for (let i = 0; ; i++) { try { if ((await (await fetch(`${base}api/state`)).json()).shoots.length > 5) break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    const send = async (path, what) => (await fetch(`${base}api/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) })).json();
    const { id } = await send('projects', { name: 'One' });
    await send(`projects/${id}/parts`, { name: 'Intro' });
    const { loose, projects } = await (await fetch(`${base}api/projects`)).json();
    await send('move', { items: [{ kind: 'recording', id: loose[0].id }], to: { kind: 'part', id: projects[0].parts[0].id } });
    await page.goto(base);
    await page.click('.nav [data-to=projects]');
    await page.locator('.fr .go1').first().click();
    await page.locator('[data-do=pjtakes]').first().click();
    await page.locator('.fr.in').first().click({ button: 'right' });
    await page.locator('.menu button', { hasText: 'Repair a video in it' }).click();
    await page.waitForFunction(() => /Choose the broken video[^]*shoots/.test(document.querySelector('main').textContent));
    console.log('menu: fine');
  } finally {
    await page.close();
    running.forEach((x) => x.kill());
    await new Promise((r) => setTimeout(r, 300));
    rmSync(dir, { recursive: true, force: true });
  }
}

const sizes = [['desktop', 1440, 900], ['small', 1024, 600], ['pi', 800, 480], ['phone', 390, 844]];
const done = await Promise.allSettled([...sizes.map((s, i) => walk(...s, 18900 + i)), ...(standins ? [menu(18910)] : [])]);
await browser.close();
for (const d of done) if (d.status === 'rejected') console.error(d.reason);
process.exit(done.some((d) => d.status === 'rejected') ? 1 : 0);
