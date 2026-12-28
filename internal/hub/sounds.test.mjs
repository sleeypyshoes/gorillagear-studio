// The Sounds tab in a real browser, at four sizes: listen, find, choose a folder and add a file.
//   node internal/hub/sounds.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'sounds')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch({ args: ['--autoplay-policy=no-user-gesture-required'] });

/** Two seconds of nothing, as a WAV. */
function wav() {
  const b = Buffer.alloc(44 + 32000);
  b.write('RIFF'); b.writeUInt32LE(b.length - 8, 4); b.write('WAVEfmt ', 8); b.writeUInt32LE(16, 16); b.writeUInt16LE(1, 20); b.writeUInt16LE(1, 22);
  b.writeUInt32LE(8000, 24); b.writeUInt32LE(16000, 28); b.writeUInt16LE(2, 32); b.writeUInt16LE(16, 34); b.write('data', 36); b.writeUInt32LE(32000, 40);
  return b;
}

async function walk(name, width, height, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-sounds-')), home = `http://127.0.0.1:${port}/`, mine = join(dir, 'My sounds');
  mkdirSync(join(mine, 'Doors'), { recursive: true });
  writeFileSync(join(mine, 'Doors', 'Shed door creak.wav'), wav());
  writeFileSync(join(dir, 'My whoosh.wav'), wav());
  const running = spawn(hub, ['--service', '--port', String(port), '--dir', join(dir, 'studio')], { stdio: 'ignore', env: { ...process.env, HOME: join(dir, 'home'), USERPROFILE: join(dir, 'home') } });
  const page = await browser.newPage({ viewport: { width, height } });
  page.setDefaultTimeout(8000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1'));
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => d.accept());
  let shots = 0;
  const shot = async (what) => {
    await page.waitForTimeout(150);
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *')].filter((x) => { const r = x.getBoundingClientRect(); return r.width > 1 && (r.right > innerWidth + 1 || r.left < -1); }).map((x) => x.className || x.tagName));
    assert.deepEqual(wide, [], `${name}, ${what}: something runs off the side`);
    await page.screenshot({ path: join(pictures, `${name}-${++shots}-${what}.png`) });
  };
  const has = (text) => page.waitForFunction((t) => document.querySelector('main').textContent.includes(t), text);
  try {
    for (let i = 0; ; i++) { try { await fetch(`${home}api/state`); break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await page.goto(home);
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=editor]:visible').click();
    await page.click('#ed-sounds [data-do=edtab]');
    await has('Comes with Studio');
    assert.equal(await page.locator('.snd').count(), 40);
    await shot('stock');
    await page.click('[data-do=sndmore]');
    await page.waitForFunction(() => document.querySelectorAll('.snd').length > 100);

    // one plays, and stops by itself or when it is pressed again
    const first = page.locator('.snd-play').first();
    const heard = page.waitForResponse((r) => r.url().includes('/api/sounds/file/stock-'));
    await first.click();
    assert.ok([200, 206].includes((await heard).status()));
    await page.waitForFunction(() => document.querySelector('.snd-play').getAttribute('aria-pressed') === 'false');
    assert.equal(await page.locator('.note', { hasText: 'can’t play' }).count(), 0);

    await page.fill('#snd-find', 'creaking door');
    await page.waitForFunction(() => document.querySelector('.snd h3')?.textContent.includes('oor creak'));
    assert.equal(await page.inputValue('#snd-find'), 'creaking door');
    await page.fill('[data-ask=sndfolder] [name=folder]', join(dir, 'nothing'));
    await page.click('[data-ask=sndfolder] button');
    await page.waitForFunction(() => /no folder/.test(document.querySelector('.note')?.textContent));
    await page.fill('[data-ask=sndfolder] [name=folder]', mine);
    await page.click('[data-ask=sndfolder] button');
    await has('Shed door creak');
    await has('Licence not noted. Check before you publish');
    await shot('mine-first');
    await page.click('[data-do=sndnote]');
    await page.fill('[data-ask=sndnote] input', 'I recorded them');
    await page.click('[data-ask=sndnote] button');
    await has('You noted: I recorded them');

    await page.setInputFiles('#snd-files', join(dir, 'My whoosh.wav'));
    await has('Added to Studio');
    await page.fill('#snd-find', '');
    await has('My whoosh');
    await shot('both');
    await page.fill('#snd-find', 'zeppelin');
    await has('Nothing like that');
    await page.fill('#snd-find', '');
    assert.equal(await page.locator('[data-do=sndnote]').count(), 2, 'what was added can have a note too');
    await page.click('[data-do=snddrop]');
    await page.waitForFunction(() => !document.querySelector('main').textContent.includes('Shed door creak'));

    // the same tab, with an edit going on
    await fetch(`${home}api/projects`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"action":"start","name":"Bike review"}' });
    await page.click('.pj-back');
    await page.waitForSelector('#ed-project');
    await page.click('[data-do=edapp][data-to=resolve]');
    await page.click('[data-do=edstart]');
    await page.click('.ed-tabs [data-to=sounds]');
    await has('Comes with Studio');
    await shot('in-an-edit');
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
  const all = await Promise.allSettled([walk('desktop', 1440, 900, 8421), walk('small', 1024, 600, 8422), walk('pi', 800, 480, 8423), walk('phone', 390, 844, 8424)]);
  for (const one of all) if (one.status === 'rejected') throw one.reason;
  console.log('All right. Pictures:', pictures);
} finally { await browser.close(); }
