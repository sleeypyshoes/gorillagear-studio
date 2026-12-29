// Projects in a real browser, at four sizes: start one, film a part, sort what was filmed, and undo it.
//   node internal/hub/projects.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'projects')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const browser = await chromium.launch();

async function walk(name, width, height, touch, port) {
  const dir = mkdtempSync(join(tmpdir(), 'hub-projects-')), home = `http://127.0.0.1:${port}/`;
  const running = [spawn(standins, ['-dir', dir, '-scene', 'days'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', String(port), '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
  const page = await browser.newPage({ viewport: { width, height }, hasTouch: touch, isMobile: touch && width < 600 });
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  const asked = [];
  let no = false; // the next question is answered with Cancel
  page.on('dialog', (d) => { asked.push(d.message()); if (no) { no = false; return d.dismiss(); } return d.accept(); });
  let shots = 0;
  const shot = async (what) => {
    await page.waitForTimeout(150);
    const wide = await page.evaluate(() => [...document.querySelectorAll('main *, .top *, .nav *')].filter((x) => { const r = x.getBoundingClientRect(); return r.width && (r.right > innerWidth + 1 || r.left < -1); }).map((x) => x.className || x.tagName));
    assert.deepEqual(wide, [], `${name}, ${what}: something runs off the side`);
    const top = await page.evaluate(() => [...document.querySelectorAll('.top .brand, .top .nav .b, .status > *, .tools .b')].map((x) => [x.textContent.trim() || x.className, x.getBoundingClientRect()]).filter(([, r]) => r.width).flatMap(([a, r], i, all) => all.slice(i + 1).filter(([, q]) => r.left < q.right - 1 && q.left < r.right - 1 && r.top < q.bottom - 1 && q.top < r.bottom - 1).map(([b]) => `${a} / ${b}`)));
    assert.deepEqual(top, [], `${name}, ${what}: things along the top overlap`);
    await page.screenshot({ path: join(pictures, `${name}-${++shots}-${what}.png`) });
  };
  // With room, the projects are at the side, and the one that is open is beside them. Else it opens in the list
  const beside = width > 980 && height > 680, PROJECT = beside ? '.tree [data-tree] .tn' : '.pj-project';
  const many = (n) => page.waitForFunction(([p, x]) => document.querySelectorAll(p).length === x, [PROJECT, n], { timeout: 15000 });
  const press = (text) => page.locator('button:visible', { hasText: text }).first().click();
  const says = (text) => page.waitForFunction((t) => document.querySelector('.note')?.textContent.includes(t), text, { timeout: 8000 });
  const parts = () => page.locator('.pj-name strong').allTextContents();
  const states = async () => (await page.locator('.pj-part>.fr:not(.in) .pj-state').allTextContents()).map((s) => s.trim());
  // the three dots, and an entry in the menu they open: the project's own, or a row's
  const menu = async (entry, row) => {
    await (row ? page.locator('.fr:not(.in)', { has: page.locator(`strong:text-is("${row}")`) }).locator('[data-org=dots]') : page.locator(beside ? '.fh [data-org=dots]' : '.pj-top [data-org=dots]').first()).click();
    await page.locator('.menu button', { has: page.locator(`span:text-is("${entry}")`) }).click();
  };
  const toProjects = async () => { if (width < 600) await page.click('[data-do=more]'); await page.locator('.nav [data-to=projects]:visible').click(); };
  const into = (project = '') => page.locator(beside ? PROJECT : '.pj-project[aria-expanded=false]', { hasText: project }).first().click(), out = () => (beside ? null : page.click('.pj-project[aria-expanded=true]'));
  const part = (p) => page.click(`.pj-name:has-text("${p}")`), back = async () => { await page.click('.pj-back'); await page.waitForSelector('.pj-part'); };
  const standing = () => page.locator(beside ? '.tree [data-tree] .is' : '.pj-top .pj-state').first().textContent();
  const add = async (part) => { if (!(await page.locator('#pjadd').count())) await page.click('[data-do=pjaddpart]'); const n = await page.locator('.pj-part').count(); await page.fill('#pjadd', part); await page.keyboard.press('Enter'); await page.waitForFunction((x) => document.querySelectorAll('.pj-part').length === x, n + 1); };
  try {
    for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).shoots.length > 5) break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    await page.goto(home);
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=projects]:visible').click();
    await page.waitForSelector('#pjnew');
    await shot('none-yet');
    await page.fill('#pjnew', 'Bike review');
    await page.keyboard.press('Enter');
    await page.waitForSelector('#pjadd');
    assert.equal(await page.evaluate(() => document.activeElement.id), 'pjadd', 'the keyboard goes on to the first part');
    for (const p of ['Intro', 'First ride', 'The bike', 'Verdict']) await add(p);
    await page.waitForFunction(() => document.activeElement.id === 'pjadd', null, { timeout: 2000 }).catch(() => assert.fail('and stays there for the next')); // once the new part is drawn

    // a part opened before Studio has found the prompter: its scripts come by themselves once it has
    await page.route('**/api/state*', async (r) => { const res = await r.fetch(), now = await res.json(); now.apps.forEach((a) => { a.installed = a.running = false; }); await r.fulfill({ response: res, json: now }); });
    await page.route('**/api/scripts', (r) => r.fulfill({ status: 404, json: { error: 'PiPrompter isn’t on this machine.' } }));
    await page.waitForResponse('**/api/state*');
    await page.waitForResponse('**/api/state*');
    await page.click('.pj-name:has-text("Intro")');
    await page.waitForFunction(() => /PiPrompter isn’t on this machine/.test(document.querySelector('.pj-open')?.textContent));
    await page.unrouteAll({ behavior: 'wait' });
    await page.waitForSelector('.pj-open select[id^=script]', { timeout: 8000 });

    await back();
    assert.equal(await page.evaluate(() => document.activeElement.closest('.pj-part')?.querySelector('.pj-name strong').textContent), 'Intro', 'the keyboard is back where it was');

    // the order
    await part('The bike');
    await page.waitForSelector('.pj-open');
    await page.click('[data-do=pjdetails]');
    const up = page.locator('[data-do=pjmove][data-by="-1"]');
    await up.click();
    await page.waitForFunction(() => /Part 2 of 4/.test(document.querySelector('.pj-parthead').textContent));
    assert.equal(await page.evaluate(() => document.activeElement.dataset.by), '-1', 'the keyboard stays on Move up');
    await page.waitForSelector('.pj-open select[id^=script]');
    await page.selectOption('.pj-open select[id^=script]', { label: 'Why I bought it' });
    await page.waitForFunction(() => /older than you think|on offer|Buy it now/.test(document.querySelector('.pj-said')?.textContent)); // its words, to read here
    // a script that a shared project names, whose words are still on the other machine: marked as not here, until it has been fetched
    const chosen = (not) => page.waitForFunction((n) => /not here yet/.test(document.querySelector('.pj-open select[id^=script]')?.selectedOptions[0]?.textContent) !== n, not, { timeout: 8000 });
    await page.route('**/api/scripts', async (r) => { const res = await r.fetch(), now = await res.json(); now.scripts = now.scripts.filter((x) => x.title !== 'Why I bought it'); await r.fulfill({ response: res, json: now }); });
    await back();
    await part('The bike');
    await chosen(false);
    await shot('script-elsewhere');
    await page.unrouteAll({ behavior: 'wait' });
    await back();
    await part('The bike');
    await chosen(true);
    await page.click('[data-do=pjmore]');
    await page.waitForSelector('.pj-scene');
    await page.click('.pj-scene:has-text("Bike on the stand")');
    await page.waitForFunction(() => /Scene: Bike on the stand/.test(document.querySelector('.pj-more:has([data-do=pjmore])').textContent));
    assert.equal(await page.locator('.pj-scene[aria-pressed=true] strong').textContent(), 'Bike on the stand');
    await shot('a-part');
    await back();
    await page.waitForSelector('[data-do=pjready]');
    await part('The bike');
    await page.click('.pj-scene:has-text("Evening glow")'); // a look takes the scene's place
    await page.waitForFunction(() => /Scene: Evening glow/.test(document.querySelector('.pj-more:has([data-do=pjmore])').textContent));
    assert.deepEqual(await page.locator('.pj-scene[aria-pressed=true] strong').allTextContents(), ['Evening glow']);
    await shot('a-part-with-a-look');
    await page.click('.pj-scene:has-text("Leave as it is")');
    await page.waitForFunction(() => !/Scene: /.test(document.querySelector('.pj-more:has([data-do=pjmore])').textContent));
    await back();
    await page.waitForFunction(() => !document.querySelector('[data-do=pjready]'));
    assert.deepEqual(await parts(), ['Intro', 'The bike', 'First ride', 'Verdict']);
    // a planned day, and typing that isn't lost to the page looking again
    await part('First ride');
    await page.click('[data-do=pjdetails]');
    const day = await page.evaluate(() => { const d = new Date(Date.now() - 2 * 864e5); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
    await page.selectOption('.pj-open select[id^=kind]', 'freestyle');
    await page.fill('.pj-open input[type=date]', day);
    await page.locator('.pj-open input[type=date]').blur();
    await page.fill('.pj-open input[id^=name]', 'Out on the ro');
    await page.waitForTimeout(2300);
    assert.equal(await page.inputValue('.pj-open input[id^=name]'), 'Out on the ro');
    await page.fill('.pj-open input[id^=name]', 'First ride');
    await page.locator('.pj-open input[id^=name]').blur();
    await page.waitForFunction(() => /^Planned for/.test(document.querySelector('.pj-parthead .pj-state').textContent.trim()));
    await back();
    assert.match(await standing(), /4 parts left/);

    // sorting: older recordings show too when their name fits a part; the holiday isn't asked about
    await page.click('.main [data-do=pjsort]:visible');
    await page.waitForSelector('.pj-card');
    await shot('sorting');
    const cards = await page.locator('.pj-card').allTextContents();
    assert.ok(cards.some((c) => /Looks like First ride\. You planned it for/.test(c)), cards.join('\n'));
    assert.ok(cards.some((c) => /Looks like Intro\. It’s called “Intro”/.test(c)));
    assert.ok(!cards.some((c) => /Holiday/.test(c)));
    for (const p of ['Intro', 'First ride', 'The bike']) {
      const n = await page.locator('.pj-card').count();
      await press(`Put in ${p}`);
      await says(`Put in ${p}`);
      await page.waitForFunction((x) => document.querySelectorAll('.pj-card').length === x, n - 1);
    }
    await shot('undo');
    assert.ok(await page.evaluate(() => { const r = document.querySelector('.note').getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; }), 'Undo can be seen');
    const n = await page.locator('.pj-card').count();
    await press('Undo');
    await page.waitForFunction((x) => document.querySelectorAll('.pj-card').length === x, n + 1);
    await press('Put in The bike');
    await page.waitForFunction((x) => document.querySelectorAll('.pj-card').length === x, n);
    await page.click('[data-do=pjolder]');
    // a new part, made from the recording's own name
    const holiday = page.locator('.pj-card', { hasText: 'Holiday' });
    await holiday.locator('select[id^=in-]').selectOption('new');
    await holiday.locator('[data-do=pjput]').click();
    await says('Put in Holiday');
    await press('Undo');
    await page.waitForFunction(() => /Holiday/.test(document.querySelector('.pj-cards:last-child')?.textContent));
    await page.locator('.pj-back').click();
    await page.waitForSelector('.pj-part');
    assert.deepEqual(await parts(), ['Intro', 'The bike', 'First ride', 'Verdict'], 'undoing takes the new part away again');
    assert.match((await states())[2], /^Recorded /);

    // a press while the page is still busy with the last one isn't lost
    await page.route('**/api/projects', async (r) => { await new Promise((done) => setTimeout(done, 700)); await r.continue(); });
    await page.click('.main [data-do=pjsort]:visible');
    await press('Put in Verdict');
    await says('Put in Verdict');
    await press('Undo');
    await page.locator('.pj-back').click();
    await page.waitForSelector('.pj-part', { timeout: 5000 });
    await page.unrouteAll({ behavior: 'wait' });
    await page.waitForFunction(() => /^Still to record/.test(document.querySelector('.pj-part:nth-last-child(1 of .pj-part) .pj-state').textContent.trim()));

    // editing with a part missing, then adding it
    await press('Ready to edit');
    await page.waitForFunction(() => /1 part isn’t recorded yet/.test(document.querySelector('.pj-title').textContent));
    assert.match(await page.textContent('.pj-title'), /Verdict/);
    await shot('gap');
    await press('Start the edit now');
    await page.waitForFunction(() => /Your edit is ready/.test(document.querySelector('.pj-title').textContent));
    assert.match(await page.textContent('main'), /Bike review\.xml/);
    assert.equal(await page.locator('.pj-warn').count(), 0, 'nothing went wrong');
    await shot('edit');
    await page.locator('.pj-back').click();
    await page.click('.main [data-do=pjsort]:visible');
    await press('Put in Verdict');
    await says('Put in Verdict');
    await page.locator('.pj-back').click();
    await press('Ready to edit');
    await page.waitForFunction(() => /Recorded since: Verdict/.test(document.querySelector('main').textContent));
    assert.match(await page.textContent('.pj-warn'), /Verdict is still being worked on/);
    await shot('filmed-since');
    await press('Add to my edit');
    await says('Verdict: Recorded but not edited yet. The prompter that recorded it is still working on it.');
    await page.locator('.pj-back').click();
    await page.waitForSelector('.pj-part');

    // filming
    await menu('Record more', 'Verdict');
    await says('Verdict is on the prompter');
    await page.waitForFunction(() => document.querySelector('.main').id === 'section', null, { timeout: 8000 }); // straight to the prompter
    await toProjects();
    assert.match(await standing(), /On the prompter/);
    await into();
    await page.waitForSelector('.pj-part');
    assert.equal((await states())[3], 'On the prompter now');
    await page.waitForFunction(() => !document.querySelector('.note'), null, { timeout: 9000 });
    await shot('filming');
    await page.locator('.pj-part').last().locator('[data-do=pjfinish]').click();
    await says('Finished');
    await out();
    if (!beside) await page.waitForFunction(() => !document.querySelector('.pj-part'));
    assert.match(await standing(), /Being worked on/, 'the newest of it is still going');
    if (!beside) assert.equal(await page.locator('.pj-top .pj-dots .on').count(), 4);
    await shot('projects');

    // playing a part, from its line: a waveform that can be pressed anywhere, and stopped
    await into();
    await page.locator('.pj-part').first().locator('button.pj-pl').click();
    const at = () => page.evaluate(() => Number(document.querySelector('.pj-wave input').value));
    await page.waitForSelector('#pj-heard');
    await page.waitForFunction(() => Number(document.querySelector('.pj-wave input').value) > 0.5);
    await shot('playing');
    assert.equal(await page.locator('.rows .pj-wave').count(), 0, 'the player is under the list, and nothing in it moved');
    assert.match(await page.textContent('.pj-what'), /Intro.*Bike review/);
    const foot = await page.evaluate(() => { const b = document.querySelector('#pj-heard').getBoundingClientRect(), nav = [...document.querySelectorAll('.low')].map((n) => n.getBoundingClientRect()).find((r) => r.height); return [b.height, b.bottom, nav ? nav.top : innerHeight]; });
    const over = await page.evaluate(() => { const n = document.querySelector('.note')?.getBoundingClientRect(), b = document.querySelector('#pj-heard').getBoundingClientRect(); return !!n && n.bottom > b.top; });
    assert.equal(over, false, 'a message is above the player');
    assert.ok(foot[0] <= 72 && foot[1] <= foot[2], `the player is small and in sight: ${foot}`);
    const wave = await page.locator('.pj-wave').boundingBox();
    await page.mouse.click(wave.x + wave.width * 0.6, wave.y + wave.height / 2);
    await page.waitForFunction(() => Number(document.querySelector('.pj-wave input').value) > 11);
    await page.click('[data-do=pjpause]');
    await page.waitForFunction(() => /^Carry on/.test(document.querySelector('[data-do=pjpause]').ariaLabel));
    const was = await at();
    await page.waitForTimeout(900);
    assert.equal(await at(), was, 'paused');
    await page.click('[data-do=pjpause]');
    await page.waitForFunction((x) => Number(document.querySelector('.pj-wave input').value) > x, was);
    await page.click('[data-do=pjhush]');
    await page.waitForFunction(() => !document.querySelector('#pj-heard'));

    // one whose clips are here: its picture instead, small, then bigger without starting again, and with the other camera
    const kept = (await (await fetch(`${home}api/projects`)).json()).projects[0].parts[0].recordings[0].id;
    const clip = readFileSync(new URL('testdata/clip.webm', import.meta.url)), asks = [];
    await page.route('**/api/recordings/*/films', (r) => r.fulfill({ json: { films: [{ camera: 'Wide', clips: [{ name: 'C1.MP4' }, { name: 'C2.MP4' }] }, { camera: 'Close', clips: [{ name: 'C1.MP4' }] }] } }));
    await page.route('**/api/recordings/*/films/*/*', (r) => { asks.push(r.request().url().split('/films/')[1]); return r.fulfill({ contentType: 'video/webm', body: clip }); });
    await page.locator('.pj-part').first().locator('button.pj-pl').click();
    await page.waitForFunction(() => document.querySelector('#pj-film')?.currentTime > 0.3);
    assert.equal(await page.locator('.pj-wave svg').count(), 0, 'a picture or a waveform, never both');
    assert.ok((await page.locator('#pj-heard').boundingBox()).height <= 72);
    await shot('watching');
    await page.evaluate(() => { document.querySelector('#pj-film').same = true; });
    await page.click('.pj-grow');
    await page.waitForSelector('.pj-screen.big');
    assert.ok(await page.evaluate(() => { const v = document.querySelector('#pj-film'); return v.same && !v.paused; }), 'it carries on');
    await shot('watching-bigger');
    await page.click('.pj-cams [data-n="1"]');
    await page.waitForFunction(() => /films\/1\/0$/.test(document.querySelector('#pj-film').src) && document.querySelector('#pj-film').readyState > 1);
    await page.click('.pj-cams [data-n="0"]');
    await page.click('[data-do=pjnext]');
    await page.waitForFunction(() => /films\/0\/1$/.test(document.querySelector('#pj-film').src) && /Clip 2 of 2/.test(document.querySelector('#pj-heard').textContent));
    await page.click('[data-do=pjpause]');
    await page.waitForFunction(() => document.querySelector('#pj-film').paused);
    if (width > 600) await page.click('.pj-bigger'); else await page.click('[data-do=pjhush]');
    // on the part's own page, larger and waiting to be played
    await part('Intro');
    await page.waitForFunction(() => { const v = document.querySelector('.pj-close #pj-film'); return v?.readyState > 1 && v.paused; });
    await shot('a-part-recorded');
    await page.click('.pj-ctl .pj-pl');
    await page.waitForFunction(() => document.querySelector('#pj-film').currentTime > 0.2);
    // clips the page can't play: the sound and its waveform instead
    await page.unroute('**/api/recordings/*/films/*/*');
    await page.route('**/api/recordings/*/films/*/*', (r) => r.fulfill({ contentType: 'video/mp4', body: 'not a film' }));
    await back();
    assert.equal(await page.locator('#pj-heard').count(), 0, 'it stops when its page is left');
    await page.locator('.pj-part').first().locator('button.pj-pl').click();
    await page.waitForSelector('.pj-wave svg');
    await page.click('[data-do=pjhush]');
    await page.unroute('**/api/recordings/*/films/*/*');
    await page.unroute('**/api/recordings/*/films');
    assert.ok(kept && asks.length > 2);
    await out();

    // files that haven't followed a folder yet: the page says what they wait for, and Try now asks again
    let tried = 0;
    await page.route('**/api/folders/follow', (r) => { tried++; return r.fulfill({ json: {} }); });
    await page.route('**/api/projects', async (r) => {
      if (r.request().method() !== 'GET') return r.fallback();
      const res = await r.fetch(), json = await res.json();
      return r.fulfill({ response: res, json: { ...json, following: { waiting: 'Premiere', failed: [] } } });
    });
    const again = async () => { await page.reload(); if (width < 600) await page.click('[data-do=more]'); await page.locator('.nav [data-to=projects]:visible').click(); };
    await again();
    const waits = page.locator('.pj-bar', { hasText: 'Its files follow when Premiere is closed' });
    await waits.waitFor();
    await shot('files-follow');
    await waits.locator('button', { hasText: 'Try now' }).click();
    for (let i = 0; !tried && i < 40; i++) await page.waitForTimeout(50);
    assert.equal(tried, 1);
    await page.unroute('**/api/projects');
    await page.unroute('**/api/folders/follow');
    await again();
    await page.waitForSelector(PROJECT);
    assert.equal(await waits.count(), 0);

    // the Archive: a project put away leaves the list, is kept on a page of its own, and comes back
    const row = (name) => page.locator('.pj-bar', { hasText: name });
    await menu('Archive');
    await says('Bike review is in the Archive');
    await page.waitForSelector('[data-do=bnopen]:visible');
    assert.equal(await page.locator(PROJECT).count(), 0, 'it has left the list');
    await page.click('[data-do=bnopen][data-what=archive]:visible');
    await row('Bike review').locator('[data-do=bnback]').waitFor();
    assert.match(await row('Bike review').textContent(), /Project, with \d+ recordings.*Archived today/, 'and what is in it');
    no = true;
    await page.click('[data-do=bnempty]');
    assert.match(asked.at(-1), /^Delete everything in the Archive permanently\? What is in it goes permanently from this machine, with \d+ recordings.* This can’t be undone\.$/);
    await shot('archive');
    await row('Bike review').locator('[data-do=bnback]').click();
    await says('Bike review is back');
    await page.click('.pj-back');
    await many(1);
    if (!beside) await page.waitForFunction(() => document.querySelectorAll('.pj-top .pj-dots .on').length === 4);

    // the recycle bin: a part goes with its recording, after a question that says so, and Undo brings both back
    await into();
    await menu('Delete', 'Verdict');
    await says('Verdict is in the recycle bin');
    assert.match(asked.at(-1), /^Delete Verdict\? Its 1 recording.* goes with it\. You can restore it from the recycle bin\.$/);
    assert.equal((await parts()).length, 3);
    await press('Undo');
    await page.waitForFunction(() => document.querySelectorAll('.pj-part').length === 4);
    assert.match((await states())[3], /^(Recorded|Being worked on)/, 'its recording is in it again');
    // a recording by itself goes without a question
    const before = asked.length;
    await page.locator('.pj-part').last().locator('.pj-turn').click();
    await page.locator('.pj-part').last().locator('.fr.in [data-org=dots]').click();
    await page.locator('.menu button.bad').click();
    await says('is in the recycle bin');
    assert.equal(asked.length, before);
    await out();
    await page.click('[data-do=bnopen][data-what=bin]:visible');
    await page.waitForSelector('[data-do=bngone]');
    await page.waitForFunction(() => !document.querySelector('.note'), null, { timeout: 11000 });
    await shot('bin');
    await page.click('[data-do=bnback]');
    await page.waitForFunction(() => /The recycle bin is empty/.test(document.querySelector('main').textContent));
    await page.click('.pj-back');

    // a project's own folder carried here on a drive: Studio offers to add it, and its parts come in the order of their folders
    const listed = JSON.parse(readFileSync(join(dir, 'studio', 'shoots.json'), 'utf8')).folders[0];
    const drive = join(typeof listed === 'string' ? listed : listed.path, 'Potato history');
    for (const [folder, id, part] of [['2 The famine', 'pf2', 'The famine'], ['1 Intro', 'pf1', 'Intro']]) {
      mkdirSync(join(drive, folder), { recursive: true });
      writeFileSync(join(drive, folder, 'part.json'), JSON.stringify({ format: 'part', version: 1, project: 'potato1', id, name: part }));
    }
    writeFileSync(join(drive, 'project.json'), JSON.stringify({ format: 'project', version: 1, id: 'potato1', name: 'Potato history' }));
    await page.reload();
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=projects]:visible').click();
    await page.waitForSelector('[data-do=pjfound]');
    assert.match(await page.textContent('.pj-bar:has([data-do=pjfound])'), /Potato history is in a folder here.*2 parts/s);
    await shot('found-on-a-drive');
    await page.click('[data-do=pjfound]');
    await says('Potato history is in your projects');
    await page.waitForFunction(() => !document.querySelector('[data-do=pjfound]'));
    await into('Potato history');
    await page.waitForSelector('.pj-foot');
    assert.deepEqual(await parts(), ['Intro', 'The famine']);
    await menu('Delete', beside ? '' : 'Potato history');
    await many(1);
    await page.waitForFunction(() => !document.querySelector('[data-do=pjfound]'));

    const send = async (to, path, what) => { const r = await fetch(to + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) }); assert.equal(r.status, 200, await r.clone().text()); return r.json(); };
    // clips copied in by hand have no timeline: the edit has AnySync make it first
    const sorted = await (await fetch(`${home}api/projects`)).json(), bike = sorted.projects.find((p) => p.name === 'Bike review');
    const helmet = sorted.loose.find((l) => l.name === 'Helmet camera');
    await send(home, `api/recordings/${encodeURIComponent(helmet.id)}/place`, { project: bike.id, part: bike.parts[2].id });
    await into();
    await page.waitForFunction(() => /Needs a timeline/.test(document.querySelectorAll('.pj-part>.fr:not(.in) .pj-state')[2].textContent));
    await press('Ready to edit');
    await press('Make a new edit of the whole video');
    await page.waitForFunction(() => /Making the edit of First ride first/.test(document.querySelector('main').textContent));
    await shot('by-hand');
    await page.waitForFunction(() => { const t = document.querySelector('main').textContent; return /Verdict was left out\. Recorded but not edited yet/.test(t) && !/First ride was left out|Making the edit/.test(t); }, null, { timeout: 50000 });
    await shot('by-itself');
    await page.locator('.pj-back').click();
    await page.waitForFunction(() => /^Recorded/.test(document.querySelectorAll('.pj-part>.fr:not(.in) .pj-state')[2].textContent.trim()), null, { timeout: 50000 });

    // the same list on a second machine, which then does something of its own
    const second = join(dir, 'second'), there = `http://127.0.0.1:${port + 10}/`;
    const start = () => { const p = spawn(hub, ['--service', '--port', String(port + 10), '--kind', 'pi', '--machine', 'studio-pi', '--dir', second], { stdio: 'ignore' }); running.push(p); return p; };
    const pi = start();
    for (let i = 0; ; i++) { try { await fetch(`${there}api/ping`); break; } catch (e) { if (i > 80) throw e; } await new Promise((r) => setTimeout(r, 100)); }
    const bag = await send(there, 'api/projects', { name: 'Bag review' });
    await out();
    await send(home, 'api/settings', { link: `127.0.0.1:${port + 10}` });
    await page.waitForFunction(() => /These are the same on this machine and the Pi/.test(document.querySelector('main').textContent), null, { timeout: 15000 });
    await many(2);
    await shot('two-machines');
    const known = await (await fetch(`${there}api/projects`)).json();
    assert.deepEqual(known.projects.map((p) => p.name).sort(), ['Bag review', 'Bike review']);
    assert.ok(known.projects.find((p) => p.name === 'Bike review').parts[0].recordings.every((r) => !r.here), 'it was filmed, but isn’t here');
    await send(there, `api/projects/${bag.id}/remove`, {});
    await many(1);
    pi.kill();
    await page.waitForFunction(() => /isn't answering\. You can carry on here/.test(document.querySelector('main').textContent), null, { timeout: 15000 });
    await shot('pi-off');
    await send(home, 'api/settings', { link: '' });
    await menu('Delete', beside ? '' : 'Bike review');
    await says('Bike review is in the recycle bin');
    assert.match(asked.at(-1), /Files you put in its folder yourself stay where they are/);
    await page.waitForSelector('#pjnew');
    await press('Undo');
    await page.waitForSelector(PROJECT);
    assert.equal((await (await fetch(`${home}api/state`)).json()).shoots.length, 7, 'every recording is there again');

    // the practice does it all without the hub
    await page.goto(`${home}?practice=midnight`);
    const calls = [];
    page.on('request', (r) => { if (/\/api\//.test(r.url())) calls.push(r.url()); });
    if (width < 600) await page.click('[data-do=more]');
    await page.locator('.nav [data-to=projects]:visible').click();
    await page.click(PROJECT);
    await page.click('.main [data-do=pjsort]:visible');
    await press('Put in First ride');
    await says('Put in First ride');
    await page.locator('.pj-back').click();
    await add('Outtakes');
    await menu('Delete', 'First ride');
    await says('First ride is in the recycle bin');
    await press('Undo');
    await page.waitForFunction(() => document.querySelectorAll('.pj-part').length === 4);
    await page.click('.pj-part:nth-last-child(1 of .pj-part) .pj-film');
    await says('Outtakes is on the prompter');
    assert.deepEqual(calls, []);
    assert.deepEqual(errors, []);
    console.log('ok  ', name);
  } catch (e) {
    await page.screenshot({ path: join(pictures, `${name}-failed.png`), fullPage: true });
    throw new Error(`${name}: ${e.stack.split("\n").filter((l, i) => !i || l.includes("projects.test")).join(" ")}`);
  } finally {
    await page.close();
    running.forEach((p) => p.kill());
    await new Promise((r) => setTimeout(r, 300));
    rmSync(dir, { recursive: true, force: true });
  }
}

try {
  const done = await Promise.allSettled([walk('laptop', 1280, 800, false, 8410), walk('pi', 800, 480, true, 8430), walk('phone', 390, 780, true, 8450), walk('small-window', 1000, 640, false, 8470)]);
  const wrong = done.filter((d) => d.reason).map((d) => d.reason.message);
  if (wrong.length) { console.error(wrong.join('\n\n')); process.exitCode = 1; }
} finally {
  await browser.close();
}
