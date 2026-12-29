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
  assert.deepEqual(await page.locator('.menu button span').allTextContents().then((x) => x.filter((n) => n !== 'Open its folder')), ['Open', 'Add a part', 'Make the edit', 'Write a script for it', 'Its looks', 'How Claude behaves', 'Rename', 'Duplicate', 'Cut', 'Copy', 'Move to…', 'Archive', 'Delete']);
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
  // a double click on a name types a new one: in the list, and at the side
  for (const it of [row('One').locator('.go1'), tree('One').locator('.tn')]) {
    await it.dblclick();
    await page.waitForSelector('#rename');
    assert.equal(await page.inputValue('#rename'), 'One');
    await page.keyboard.type('Uno');
    await page.keyboard.press('Enter');
    await says('Renamed to Uno');
    await lists(['Client work', 'Two', 'Uno']);
    await undo();
    await lists(start);
  }
  await row('Client work').locator('.go1').dblclick();
  assert.equal(await page.inputValue('#rename'), 'Client work');
  await page.keyboard.press('Escape');
  await lists(start);
  await row('Two').locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await lists(['Client work', 'Two', 'Two copy', 'One']);
  await undo();
  await lists(start);

  // parts and recordings
  await open('One'); // where it is in the list, with the others still there
  const one = (...parts) => lists([...start, ...parts]), two = (...parts) => lists([...start.slice(0, 2), ...parts, 'One']);
  await page.waitForSelector('.pj-part');
  await one('Intro', 'Ride', 'Verdict');
  await row('Ride').locator('.go1').dblclick(); // which opened the part, and it is named in the list all the same
  assert.equal(await page.inputValue('#rename'), 'Ride');
  await page.keyboard.press('Escape');
  await one('Intro', 'Ride', 'Verdict');
  await drag(row('Verdict'), row('Intro'), 0.1);
  await one('Verdict', 'Intro', 'Ride');
  // the arrow opens a part, and its recordings can be taken from it
  await row('Intro').locator('[data-do=pjtakes]').click();
  await page.waitForSelector('.fr.in');
  const [first, second] = await page.locator('.fr.in strong').allTextContents();
  await one('Verdict', 'Intro', first, second, 'Ride');
  await drag(page.locator('.fr.in').first(), row('Ride'), 0.5);
  await one('Verdict', 'Intro', second, 'Ride');
  await drag(page.locator('.fr.in').first(), tree('Two'), 0.5);
  await says(`${second} moved to Two`);
  await one('Verdict', 'Intro', 'Ride');
  await row('Ride').locator('.go1').focus();
  await page.keyboard.press('Control+x');
  await tree('Two').locator('.tn').click();
  await page.keyboard.press('Control+v');
  await says('Ride moved to Two');
  await two('Intro', 'Ride', 'Verdict', 'Ride', second);
  await page.locator('[data-do=pjtakes]').last().click();
  await two('Intro', 'Ride', 'Verdict', 'Ride', first, second);

  // a project copied into a folder has the same recordings, not more of them
  const before = await list();
  await open('Two');
  await lists(start);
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

// Scripts that are in no project have a place of their own in Projects. The others are listed in their project, and each has a page to write on
const scripts = () => machine(8570, ({ home }) => projectsPage('scripts', home, { viewport: { width: 1280, height: 800 } }, async ({ page, row, says, lists, press, open, asked }) => {
  const undo = async () => { await page.keyboard.press('Control+z'); await says('Undone'); };
  const sub = (text) => row(text).locator('.ws .m').textContent();
  const back = () => page.click('[data-do=scback]');
  const place = () => page.locator('.tree .tn', { hasText: 'Scripts with no project' }).click();
  assert.equal(await page.locator('.rail [data-to=scripts]').count(), 0);
  await page.waitForFunction(() => /Scripts with no project3/.test(document.querySelector('.tree').textContent.replace(/\s+/g, ' ').replace(/ 3/, '3')));
  await place();
  assert.equal(await page.getAttribute('.rail [data-to=projects]', 'aria-current'), 'page');
  const start = ['Intro', 'Verdict', 'Why I bought it'];
  await lists(start);
  assert.equal(await sub('Verdict'), '180 words, about a minute');

  // put in a project, where it is listed until it is on a part, and back
  await row('Verdict').locator('.sc-put').click();
  await page.locator('.pickr .tn', { hasText: 'One' }).click();
  await page.click('.pickr [data-org=put]');
  await says('Verdict moved to One');
  await lists(['Intro', 'Why I bought it']);
  await page.locator('.tree .tn', { hasText: 'One' }).click();
  const inOne = page.locator('.pj-group.on .fr.in', { hasText: 'Verdict' });
  await inOne.waitFor();
  assert.equal(await page.locator('.pj-group.on .pj-loose').textContent(), 'Scripts not on a part yet');
  await inOne.locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await page.locator('.pj-group.on .fr.in', { hasText: 'Verdict copy' }).waitFor();
  await page.screenshot({ path: join(pictures, 'script-in-project.png') });
  await undo();
  await page.waitForFunction(() => document.querySelectorAll('.pj-group.on .fr.in').length === 1);
  // opened from there, it goes back there
  await inOne.locator('.go1').click();
  await page.waitForSelector('#scwords');
  assert.equal((await page.textContent('[data-do=scback]')).trim(), 'One');
  await back();
  await inOne.waitFor();
  await undo(); // the move, which was made on the other page
  await page.waitForFunction(() => !document.querySelector('.pj-group.on .fr.in'));
  await place();
  await lists(start);
  const a = await row('Why I bought it').boundingBox(), b = await row('Intro').boundingBox();
  await page.mouse.move(a.x + 120, a.y + 30);
  await page.mouse.down();
  await page.mouse.move(a.x + 140, a.y + 20, { steps: 3 });
  await page.mouse.move(b.x + 300, b.y + 4, { steps: 6 });
  await page.mouse.up();
  await lists(['Why I bought it', 'Intro', 'Verdict']);
  await undo();
  await lists(start);

  // a folder of its own isn't on the Projects page. Deleted, what is in it goes too, and all of it comes back
  await page.click('.tb [data-org=folder]');
  await page.waitForSelector('#rename');
  await page.keyboard.type('Openers');
  await page.keyboard.press('Enter');
  await says('Renamed to Openers');
  await row('Intro').click({ button: 'right' });
  assert.deepEqual(await page.locator('.menu button span').allTextContents(), ['Open to edit', 'Read it on the prompter', 'Rename', 'Duplicate', 'Cut', 'Copy', 'Move to…', 'Archive', 'Delete']);
  await press('Move to…');
  await page.locator('.pickr .tn', { hasText: 'Openers' }).click();
  await page.click('.pickr [data-org=put]');
  await says('Intro moved to Openers');
  await row('Openers').locator('[data-org=dots]').click();
  await press('Delete');
  await says('Openers is in the recycle bin');
  await lists(['Verdict', 'Why I bought it']);
  await undo();
  await open('Openers');
  await lists(['Intro']);
  await row('Intro').click({ button: 'right' });
  await press('Rename');
  await page.keyboard.type('Hello');
  await page.keyboard.press('Enter');
  await says('Renamed to Hello');
  await lists(['Hello']);
  await undo();
  await lists(['Intro']);

  // by the words in it
  await page.fill('#orgfind', 'older than');
  await lists(['Intro']);
  assert.match(await sub('Intro'), /^“Crisps are older than you think/);
  await page.fill('#orgfind', '');
  await page.screenshot({ path: join(pictures, 'scripts.png') });

  // written on, saved, undone. What isn't saved is asked about
  await open('Intro');
  await page.fill('#scwords', '# Intro\n\nNew words here.');
  assert.equal(await page.textContent('#sccount'), '4 words, under a minute');
  await page.waitForTimeout(2500); // the page is drawn again meanwhile, and leaves it alone
  assert.equal(await page.inputValue('#scwords'), '# Intro\n\nNew words here.');
  await page.click('[data-do=scsave]');
  await says('Intro is saved');
  await page.screenshot({ path: join(pictures, 'script.png') });
  await page.click('[data-do=undo]');
  await page.waitForFunction(() => document.getElementById('scwords').value.includes('older than you think'));
  const n = asked.length;
  await page.fill('#scwords', 'Lost');
  await back();
  assert.match(asked[n], /^Leave without saving\?/);
  await lists(['Intro']);
  await page.click('.tb [data-org=add]');
  await page.fill('#scname', 'Third');
  await page.fill('#scwords', 'One two');
  await page.click('[data-do=scsave]');
  await says('Third is saved');
  await back();
  assert.equal(asked.length, n + 1);
  await lists(['Intro', 'Third']);

  // copied here and pasted into a project on the Projects page
  await row('Third').locator('.go1').focus();
  await page.keyboard.press('Control+c');
  await page.click('.rail [data-to=projects]');
  await page.locator('.fr', { hasText: 'Two' }).waitFor();
  assert.equal(await page.locator('.fr', { hasText: 'Openers' }).count(), 0);
  await row('Two').click({ button: 'right' });
  await press('Paste into it');
  await says('Third copied to Two');
  await row('Two').locator('.go1').click();
  await page.locator('.pj-group.on .fr.in', { hasText: 'Third copy' }).waitFor();

  // one search finds projects, parts, scripts by the words in them, and recordings
  await page.fill('#orgfind', 'older than');
  await lists(['Intro']);
  assert.match(await sub('Intro'), /^“Crisps are older than you think/);
  await page.fill('#orgfind', 'intro');
  await page.waitForFunction(() => [...document.querySelectorAll('.pj-found')].map((x) => x.textContent).join().startsWith('Parts,Scripts'));
  await page.screenshot({ path: join(pictures, 'search.png') });
  await page.fill('#orgfind', '');

  // a script written for a part goes on it
  await page.click('.pj-group.on .pj-name >> nth=0');
  await page.click('[data-do=pjwrite]');
  assert.equal(await page.inputValue('#scname'), 'Intro');
  await page.fill('#scwords', 'Hello there, part one.');
  await page.click('[data-do=scsave]');
  await says('is saved');
  await back();
  await page.waitForFunction(() => /Hello there, part one/.test(document.querySelector('.pj-said')?.textContent || ''));
  await page.click('.rail [data-to=projects]');

  // read on the prompter
  await place();
  await row('Verdict').locator('.sc-read').click();
  await page.waitForSelector('.rail [data-to=prompter][aria-current=page]');
}));

const looks = () => machine(8610, ({ home }) => projectsPage('looks', home, { viewport: { width: 1280, height: 800 } }, async ({ page, says, lists, row, press, open }) => {
  const undo = async () => { await page.keyboard.press('Control+z'); await says('Undone'); };
  const sub = (name) => row(name).locator('.ws .m').textContent();
  await page.click('.rail [data-to=lights]');
  await page.click('.sec-bar [data-to=looks]');
  assert.equal(await page.locator('.rail [data-to=lights]').getAttribute('aria-current'), 'page');
  const start = ['Client work', 'Two', 'One', 'Daylight', 'Evening glow', 'Night blue'];
  await lists(start);
  assert.equal(await sub('Daylight'), '2 lights, 5600K');
  assert.equal(await sub('Evening glow'), '2 lights, 3200K, for Bike review');
  await row('Daylight').locator('.go1').click();
  await says('The lights go to Daylight');

  // the lights as they are now, named in the list
  await page.click('.tb [data-org=add]');
  await page.waitForSelector('#rename');
  await page.keyboard.type('Interview');
  await page.keyboard.press('Enter');
  await says('Renamed to Interview');
  await lists(['Client work', 'Two', 'One', 'Interview', 'Daylight', 'Evening glow', 'Night blue']);

  // the menu, into a project, and what is found there
  await row('Daylight').click({ button: 'right' });
  assert.deepEqual(await page.locator('.menu button span').allTextContents(), ['Go to this look', 'Save the lights over it', 'Use it for a part…', 'Rename', 'Duplicate', 'Cut', 'Copy', 'Move to…', 'Archive', 'Delete']);
  await page.screenshot({ path: join(pictures, 'looks.png') });
  await press('Save the lights over it');
  await says('Daylight is now how the lights are');
  assert.equal(await sub('Daylight'), '2 lights, 4400K');
  await page.click('[data-do=undo]');
  await says('Undone');
  assert.equal(await sub('Daylight'), '2 lights, 5600K');
  await row('Daylight').locator('.go1').focus();
  await page.keyboard.press('Control+x');
  await open('One');
  await page.keyboard.press('Control+v');
  await says('Daylight moved to One');
  await lists(['Daylight']);
  await row('Daylight').locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await lists(['Daylight', 'Daylight (2)']);
  await undo();
  await lists(['Daylight']);

  // for a part of its project
  await row('Daylight').click({ button: 'right' });
  await press('Use it for a part…');
  await page.locator('.pickr .in2 .tn').first().click();
  await page.click('.pickr [data-org=put]');
  await says('sets the lights to Daylight');
  await row('Daylight').locator('[data-org=dots]').click();
  await press('Delete');
  await says('Daylight is in the recycle bin');
  await lists([]);
  await undo();
  await lists(['Daylight']);

  // the same from its project
  await page.click('.rail [data-to=projects]');
  await row('One').click({ button: 'right' });
  await press('Its looks');
  await lists(['Daylight']);
}));

const small = () => machine(8590, ({ home }) => projectsPage('scripts-phone', home, { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }, async ({ page, row, lists }) => {
  await page.tap('main [data-to=scripts]');
  await lists(['Intro', 'Verdict', 'Why I bought it']);
  await page.screenshot({ path: join(pictures, 'scripts-phone.png') });
  await row('Intro').locator('.go1').tap();
  await page.waitForSelector('#scwords');
  await page.screenshot({ path: join(pictures, 'script-phone.png') });
  await page.tap('.nav.low [data-do=more]');
  await page.tap('#more [data-to=lights]');
  await page.tap('.sec-bar [data-to=looks]');
  await lists(['Client work', 'Two', 'One', 'Daylight', 'Evening glow', 'Night blue']);
  await page.screenshot({ path: join(pictures, 'looks-phone.png') });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);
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
  await page.locator('.tree .tn', { hasText: 'Scripts with no project' }).click();
  await lists(['Intro', 'Verdict']);
  await page.locator('.fr', { hasText: 'Intro' }).locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await page.waitForFunction(() => /Intro copy/.test(document.querySelector('main').textContent));
  await page.click('.rail [data-to=lights]');
  await page.click('.sec-bar [data-to=looks]');
  await lists(['Bikes', 'Warm evening', 'Daylight']);
  await page.locator('.fr', { hasText: 'Daylight' }).locator('.go1').focus();
  await page.keyboard.press('Control+d');
  await lists(['Bikes', 'Warm evening', 'Daylight', 'Daylight (2)']);
  assert.deepEqual(calls, []);
}));

try {
  const wrong = (await Promise.allSettled([mouse(), finger(), scripts(), looks(), small(), practice()])).filter((d) => d.reason).map((d) => d.reason.message);
  if (wrong.length) { console.error(wrong.join('\n\n')); process.exitCode = 1; }
} finally {
  await browser.close();
}
