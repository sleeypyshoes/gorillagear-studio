// The pretend slider in a real browser: try it, move it, add it, and paste in a light an AI made.
//   node internal/hub/kit.test.mjs <the hub, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, pictures = join(tmpdir(), 'kit')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();
const LIGHT = `Here you are:
\`\`\`js
/* suite-app
{"suite":1,"id":"mine.lamp","name":"Desk lamp","kind":"plugin","type":"kit","version":"1.0.0","for":["multicam"],
 "kit":{"device":"light","light":{"colour":true,"kelvin":[2500,8500]},"connect":{"how":"http","ports":[80]}}}
*/
kit({ connect() {}, light(state) { if (state.brightness > 90) throw new Error('too bright'); device.note('Now ' + state.brightness); } });
\`\`\``;

async function walk(name, width, height, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-kit-')), home = `http://127.0.0.1:${port}/`;
  const running = spawn(hub, ['--service', '--port', String(port), '--dir', dir], { stdio: 'ignore' });
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
  page.setDefaultTimeout(6000);
  await page.addInitScript(() => localStorage.setItem('showMeSeen', '1')); // no offer of the guide
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  const shot = async (what) => {
    await page.waitForTimeout(200);
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *')].filter((x) => { const r = x.getBoundingClientRect(); return r.width && (r.right > innerWidth + 1 || r.left < -1); }).map((x) => x.className || x.tagName));
    assert.deepEqual(wide, [], `${name}, ${what}: something runs off the side`);
    await page.screenshot({ path: join(pictures, `${name}-${what}.png`) });
  };
  const press = (text) => page.locator('button:visible', { hasText: text }).first().click();
  const at = async () => Number(await page.locator('#trykit [data-key=position]').inputValue());
  try {
    for (let i = 0; ; i++) { try { await fetch(`${home}api/state`); break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await page.goto(`${home}`);
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=plugins]:visible').click();
    await page.waitForSelector('[data-do=tryexample]');
    await shot('offer');
    await press('Try the pretend slider');
    await page.waitForSelector('#trykit input[type=range]');
    await press('Go to B');
    await page.waitForFunction(() => Number(document.querySelector('#trykit [data-key=position]').value) > 20);
    await shot('moving');
    await page.locator('#trykit button', { hasText: /^Stop$/ }).click();
    await page.waitForFunction(() => /Standing still/.test(document.querySelector('#trykit').textContent));
    const stopped = await at();
    await page.waitForTimeout(500);
    assert.equal(await at(), stopped, 'Stop stops it');
    const hold = page.locator('#trykit button', { hasText: 'Move left' });
    await hold.dispatchEvent('pointerdown');
    await page.waitForFunction((x) => Number(document.querySelector('#trykit [data-key=position]').value) < x - 5, stopped);
    await hold.dispatchEvent('pointerup');
    await page.waitForFunction(() => /Standing still/.test(document.querySelector('#trykit').textContent));
    await page.locator('#trykit [data-key=speed]').focus();
    await page.keyboard.press('ArrowRight');
    await page.waitForFunction(() => document.querySelector('#trykit [data-for=speed]').textContent === '21%');
    await press('Switch it on');
    await page.waitForFunction(() => /press Kit at the top/.test(document.querySelector('main').textContent));
    assert.equal(await page.locator('[data-do=tryexample]').count(), 0, 'it is no longer offered');
    await shot('added');

    // One an AI made, pasted in
    await press('Build a plug-in with AI');
    await page.fill('#want', 'Control my desk lamp');
    await press('Next');
    const box = page.locator('textarea:visible').last();
    await box.fill(LIGHT);
    await page.click('[data-do=check]');
    await page.waitForSelector('#trykit [data-key=brightness]');
    await page.locator('#trykit [data-key=brightness]').fill('70');
    await page.waitForFunction(() => /Now 70/.test(document.querySelector('#trykit').textContent));
    await page.locator('#trykit [data-key=brightness]').fill('95');
    await page.waitForFunction(() => /too bright/i.test(document.querySelector('#trykit [role=alert]').textContent));
    await shot('light');
    assert.deepEqual(errors, []);
    console.log(`${name}: fine`);
  } finally { running.kill(); await page.close(); rmSync(dir, { recursive: true, force: true }); }
}
let port = 8370, bad = 0;
for (const [n, w, h] of [['desktop', 1280, 800], ['phone', 390, 844]]) await walk(n, w, h, port++).catch((e) => { bad++; console.error(`${n}: ${e.stack}`); });
await browser.close();
process.exit(bad ? 1 : 0);
