// Folders, dragging, the menu and the keyboard, in a real browser: with a mouse, with a finger, and in the practice.
//   node internal/hub/organise.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'organise')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();

/** A machine with a folder, Client work, and two projects of three parts. The first part of One has two recordings. */
async function machine(port, then) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-organise-')), home = `http://127.0.0.1:${port}/`;
  const running = [spawn(standins, ['-dir', dir, '-scene', 'days'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', String(port), '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
  const send = async (path, what) => { const r = await fetch(`${home}api/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) }); assert.equal(r.status, 200, await r.clone().text()); return r.json(); };
  const list = async () => (await fetch(`${home}api/projects`)).json();
  try {
    for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).shoots.length > 5) break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await send('folders', { name: 'Client work' });
    for (const name of ['One', 'Two']) { const { id } = await send('projects', { name }); for (const part of ['Intro', 'Ride', 'Verdict']) await send(`projects/${id}/parts`, { name: part }); }
    const { loose, projects } = await list();
    await send('move', { items: loose.slice(0, 2).map((r) => ({ kind: 'recording', id: r.id })), to: { kind: 'part', id: projects.find((p) => p.name === 'One').parts[0].id } });
    await then({ home, list });
  } finally {
    running.forEach((p) => p.kill());
    await new Promise((r) => setTimeout(r, 300));
    rmSync(dir, { recursive: true, force: true });
  }
}

async function projectsPage(name, home, options, then) {
  const context = await browser.newContext(options), page = await context.newPage(), errors = [], asked = [];
  page.setDefaultTimeout(10000);
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('dialog', (d) => { asked.push(d.message()); return d.accept(); });
  const row = (text) => page.locator('.fr:not(.in)', { has: page.locator(`strong:text-is("${text}")`) }).first();
  const names = () => page.locator('.fr strong').allTextContents();
  const says = (text) => page.waitForFunction((t) => document.querySelector('.note')?.textContent.includes(t), text, { timeout: 8000 });
  const lists = async (want) => { try { await page.waitForFunction((w) => [...document.querySelectorAll('.fr strong')].map((x) => x.textContent).join() === w, want.join()); } catch { assert.deepEqual(await names(), want); } };
  const press = (entry) => page.locator('.menu button', { has: page.locator(`span:text-is("${entry}")`) }).click();
  const open = async (text) => { await row(text).locator('.go1').click(); };
  try {
    await page.goto(home);
    await page.locator('.nav [data-to=projects]:visible').click();
    await page.waitForSelector('.fr');
    await then({ page, context, row, names, says, lists, press, open, asked });
    assert.deepEqual(errors, []);
    console.log('ok  ', name);
  } catch (e) {
    await page.screenshot({ path: join(pictures, `${name}-failed.png`) });
    throw new Error(`${name}: ${e.stack.split('\n').filter((l, i) => !i || l.includes('organise.test')).join(' ')}`);
  } finally { await context.close(); }
}

const mouse = () => machine(8510, ({ home, list }) => projectsPage('mouse', home, { viewport: { width: 1280, height: 800 } }, async ({ page, row, says, lists, press, open, asked }) => {
  const drag = async (from, to, down) => {
    const a = await from.boundingBox(), b = await to.boundingBox();
    await page.mouse.move(a.x + 120, a.y + a.height / 2);
    await page.mouse.down();
    await page.mouse.move(a.x + 140, a.y + a.height / 2 + 8, { steps: 3 });
    await page.mouse.move(b.x + b.width / 2, b.y + b.height * down, { steps: 6 });
    await page.mouse.up();
  };
  const tree = (text) => page.locator('.tree .t', { hasText: text });
  const undo = async () => { await page.keyboard.press('Control+z'); await says('Undone'); };
  const start = ['Client work', 'Two', 'One'];
  await lists(start);

  // into a folder, by its row and by the list at the side, and back with each kind of Undo
  await drag(row('One'), tree('Client work'), 0.5);
  await says('One moved to Client work');
  await lists(['Client work', 'Two']);
  await page.click('.note .b');
  await lists(start);
  await drag(row('Two'), row('Client work'), 0.5);
  await lists(['Client work', 'One']);
  await undo();
  await lists(start);
  // the order
  await drag(row('One'), row('Two'), 0.1);
  await lists(['Client work', 'One', 'Two']);
  await undo();
  await lists(start);
  // let go over nothing
  await drag(row('One'), page.locator('.top .brand'), 0.5);
  await lists(start);

  // several, with Ctrl and Shift, and Move to
  await row('Two').locator('.go1').click({ modifiers: ['Control'] });
  await row('One').locator('.go1').click({ modifiers: ['Shift'] });
  assert.equal(await page.textContent('.selbar strong'), '2 selected');
  await page.click('.selbar [data-org=pick]');
  await page.locator('.pickr .tn', { hasText: 'Client work' }).click();
  await page.click('.pickr [data-org=put]');
  await says('2 things moved to Client work');
  await lists(['Client work']);
  await undo();
  await lists(start);

  // the menu, with the names of what it can do; the browser's own with Shift and in a box to type in
  await row('One').click({ button: 'right' });
  assert.deepEqual(await page.locator('.menu button span').allTextContents().then((x) => x.filter((n) => n !== 'Open its folder')), ['Open', 'Make the edit', 'Rename', 'Duplicate', 'Cut', 'Copy', 'Move to…', 'Archive', 'Delete']);
  await page.keyboard.press('Escape');
  assert.equal(await page.locator('.menu').count(), 0);
  await row('One').click({ button: 'right', modifiers: ['Shift'] });
  await page.click('#orgfind', { button: 'right' });
  assert.equal(await page.locator('.menu').count(), 0, 'those are the browser’s own');
  await page.keyboard.press('Escape');
  await row('One').click({ button: 'right' });
  await press('Rename');
  await page.keyboard.type('Uno');
  await page.keyboard.press('Enter');
  await says('Renamed to Uno');
  await lists(['Client work', 'Two', 'Uno']);
  await undo();
  await lists(start);
  await row('Two').locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await lists(['Client work', 'Two', 'Two copy', 'One']);
  await undo();
  await lists(start);

  // parts and recordings
  await open('One');
  await page.waitForSelector('.pj-part');
  const [first, second] = await page.locator('.fr.in strong').allTextContents();
  await lists(['Intro', first, second, 'Ride', 'Verdict']);
  await drag(row('Verdict'), row('Intro'), 0.1);
  await lists(['Verdict', 'Intro', first, second, 'Ride']);
  await drag(page.locator('.fr.in').first(), row('Ride'), 0.5);
  await lists(['Verdict', 'Intro', second, 'Ride', first]);
  await drag(page.locator('.fr.in').first(), tree('Two'), 0.5);
  await says(`${second} moved to Two`);
  await lists(['Verdict', 'Intro', 'Ride', first]);
  await row('Ride').locator('.go1').focus();
  await page.keyboard.press('Control+x');
  await tree('Two').locator('.tn').click();
  await page.keyboard.press('Control+v');
  await says('Ride moved to Two');
  await lists(['Intro', 'Ride', 'Verdict', 'Ride', first, second]);

  // a project copied into a folder has the same recordings, not more of them
  const before = await list();
  await page.locator('.crumbs button').click();
  await row('Two').click({ button: 'right' });
  await press('Copy');
  await open('Client work');
  await page.locator('.rows').click({ button: 'right' });
  await press('Paste');
  await says('Its footage is still kept once');
  await lists(['Two']);
  const after = await list(), ids = (d) => new Set(d.projects.flatMap((p) => [...p.parts.flatMap((x) => x.recordings), ...(p.loose || [])]).map((r) => r.id)).size;
  assert.equal(after.projects.length, before.projects.length + 1);
  assert.equal(ids(after), ids(before));
  await undo();
  await page.waitForFunction(() => !document.querySelector('.fr'));

  // a folder is made with its name ready to type, found by name, and deleted with what is in it after a question
  await page.locator('.crumbs button').click();
  await page.click('.tb [data-org=folder]');
  await page.waitForSelector('#rename');
  await page.keyboard.type('Bikes');
  await page.keyboard.press('Enter');
  await says('Renamed to Bikes');
  await drag(row('Two'), row('Bikes'), 0.5);
  await says('Two moved to Bikes');
  await page.fill('#orgfind', 'bikes ride');
  await page.waitForFunction(() => /things with “bikes ride”/.test(document.querySelector('main').textContent));
  await page.fill('#orgfind', '');
  await row('Bikes').locator('[data-org=dots]').click();
  await press('Delete');
  await says('Bikes is in the recycle bin');
  assert.match(asked.at(-1), /^Delete Bikes\? Its 1 project and 2 recordings.* go with it\. You can restore them from the recycle bin\./);
  await undo();
  await open('Bikes');
  await lists(['Two']);
}));

const finger = () => machine(8530, ({ home }) => projectsPage('finger', home, { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }, async ({ page, context, row, says, lists }) => {
  const cdp = await context.newCDPSession(page), touch = (type, x, y) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] });
  // held still: the menu, which stays when the finger is lifted and is all on the screen
  let a = await row('One').boundingBox();
  await touch('touchStart', a.x + 100, a.y + 30);
  await page.waitForSelector('.menu');
  await touch('touchEnd');
  await page.waitForTimeout(400);
  const menu = await page.locator('.menu').boundingBox();
  assert.ok(menu.y >= 0 && menu.y + menu.height <= 845);
  await page.locator('.veil').tap({ position: { x: 20, y: 20 } });
  await page.waitForFunction(() => !document.querySelector('.menu'));
  // by its grip, into a folder
  a = await row('One').locator('.grip').boundingBox();
  const b = await row('Client work').boundingBox(), from = [a.x + 16, a.y + 20], to = [b.x + 150, b.y + b.height / 2];
  await touch('touchStart', ...from);
  for (let i = 1; i <= 8; i++) { await touch('touchMove', from[0] + (to[0] - from[0]) * i / 8, from[1] + (to[1] - from[1]) * i / 8); await page.waitForTimeout(20); }
  await touch('touchEnd');
  await says('One moved to Client work');
  await lists(['Client work', 'Two']);
  // Select, then tapping chooses. A tap this soon after a finger is lifted isn't one, to the browser
  await page.waitForTimeout(500);
  await page.tap('.tb [data-org=choose]');
  await row('Client work').locator('.go1').tap();
  await row('Two').locator('.go1').tap();
  assert.equal(await page.textContent('.selbar strong'), '2 selected');
}));

const practice = () => machine(8550, ({ home }) => projectsPage('practice', `${home}?practice=midnight`, { viewport: { width: 1280, height: 800 } }, async ({ page, says, lists, open }) => {
  const calls = [];
  page.on('request', (r) => { if (/\/api\//.test(r.url())) calls.push(r.url()); });
  await page.click('.tb [data-org=folder]');
  await page.waitForSelector('#rename');
  await page.keyboard.type('Bikes');
  await page.keyboard.press('Enter');
  await says('Renamed to Bikes');
  await page.locator('.pj-project').first().focus();
  await page.keyboard.press('Control+x');
  await open('Bikes');
  await page.keyboard.press('Control+v');
  await lists(['Bike review']);
  await page.locator('.pj-project').focus();
  await page.keyboard.press('Control+d');
  await lists(['Bike review', 'Bike review copy']);
  await page.keyboard.press('Control+z');
  await lists(['Bike review']);
  assert.deepEqual(calls, []);
}));

try {
  const wrong = (await Promise.allSettled([mouse(), finger(), practice()])).filter((d) => d.reason).map((d) => d.reason.message);
  if (wrong.length) { console.error(wrong.join('\n\n')); process.exitCode = 1; }
} finally {
  await browser.close();
}
