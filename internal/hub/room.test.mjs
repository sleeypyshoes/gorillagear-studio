// The room builder, a page of its own in Studio, in a real browser: the way to it in the menu, and the page itself under the rules Studio
// sets for what one of its pages may load. All it asks of Studio is whether anything records, and its rooms (room-store.test.mjs).
//   node internal/hub/room.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'room')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-room-')), home = 'http://127.0.0.1:8097/';
const running = [spawn(standins, ['-dir', dir, '-scene', 'ready'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', '8097', '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
// A drawing in 3D needs a graphics card, or these, which draw it without one.
const browser = await chromium.launch({ args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
try {
  for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).shoots.length) break; } catch (e) { if (i > 80) throw e; } if (i > 80) throw new Error('the stand-ins never showed'); await new Promise((r) => setTimeout(r, 250)); }
  const wrong = []; // everything a page complains of: an error, a file that didn't come, a thing Studio's rules refused
  const open = async (width, height, { busy = [], kind = 'windows', hire = true, touch = false } = {}) => {
    const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2, hasTouch: touch });
    page.on('pageerror', (e) => wrong.push(`error: ${e.message}`));
    page.on('console', (m) => { if (m.type() === 'error') wrong.push(`console: ${m.text()}`); });
    page.on('requestfailed', (r) => wrong.push(`failed: ${r.url()} ${r.failure()?.errorText}`));
    page.on('response', (r) => { if (r.status() >= 400) wrong.push(`${r.status()}: ${r.url()}`); });
    await page.addInitScript(() => document.addEventListener('securitypolicyviolation', (e) => console.error(`refused by the page's rules: ${e.violatedDirective} ${e.blockedURI}`)));
    await page.route('**/api/state*', async (route) => {
      const response = await route.fetch(), json = await response.json();
      json.machine.kind = kind;
      json.hire = hire;
      json.apps.forEach((a) => { a.busy = a.id === 'multicam' ? busy : []; });
      await route.fulfill({ response, json });
    });
    await page.goto(home);
    await page.waitForSelector('.job h1');
    return page;
  };
  const picture = (page, name) => page.screenshot({ path: join(pictures, `${name}.png`) });
  const seen = (page, what) => page.locator(what).filter({ visible: true }).count();
  const fits = async (page) => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing runs off the side');
  const inRoom = (page) => page.locator('#pieces li').count();
  // The page is there once its shelf has drawn. The gorilla offers to show a newcomer round, once: told no thanks, he stays away.
  const arrive = async (page) => {
    await page.waitForFunction(() => document.querySelectorAll('#shelf canvas.thumb').length > 20, null, { timeout: 30000 });
    const no = page.locator('#guide button').filter({ hasText: /^(No thanks|Stop)$/, visible: true });
    for (let i = 0; i < 16 && !await no.count(); i++) await page.waitForTimeout(250);   // he comes once the rooms have been read
    const offered = await no.count();
    if (offered) await no.click();
    return !!offered;
  };
  // The room fills the page and its menus start away: each is brought out by its button in the top row
  const bring = async (page, what, button) => { if (!await seen(page, what)) await page.click(button); await page.waitForSelector(what, { state: 'visible' }); };
  const menu = (page) => bring(page, '#more', '#show-more'), kit = (page) => bring(page, '#shelf', '#show-shelf');
  const press = async (page, what) => { await menu(page); await page.click(what); };
  const grab = async (page) => { await kit(page); await page.click('#shelf .rows button'); await page.keyboard.press('Escape'); };
  // One of the example studios, from their own window. The first of them is GORILLAGEAR's own studio.
  const example = async (page, which = 1) => {
    await page.click('#show-examples');
    await page.locator('#examples button').nth(which).click();
  };

  // The way in: in the menu, same window, and not on a short window's missing list
  let page = await open(1280, 800);
  await picture(page, '1-menu');
  assert.equal(await seen(page, '.rail a.ri[href="/room/"]:not([target])'), 1);
  await page.close();
  page = await open(1366, 650);
  assert.equal(await seen(page, '.rail a.ri[href="/room/"]'), 1, 'still there on a laptop');
  await picture(page, '2-menu-laptop');
  await page.close();

  // Never while anything records, and not on a Pi's own screen
  page = await open(1280, 800, { busy: ['recording'] });
  assert.equal(await seen(page, 'a[href^="/room/"]'), 0);
  await page.close();
  page = await open(1280, 800, { kind: 'pi' });
  assert.equal(await seen(page, 'a[href^="/room/"]'), 0);
  await page.close();

  // On a phone it is under More
  page = await open(390, 800);
  assert.equal(await seen(page, 'a[href^="/room/"]'), 0);
  await page.click('.nav.low [data-do=more]');
  assert.equal(await seen(page, '.more a.ri[href="/room/"]'), 1);
  await picture(page, '3-menu-phone');
  await page.close();

  // The page: everything it needs comes from Studio itself, under Studio's rules, with nothing refused
  page = await open(1280, 800);
  const asked = [];
  page.on('request', (r) => asked.push(new URL(r.url())));
  // A game controller is plugged in with a button held down: in Studio it is the presenter's, for the prompter, so this page leaves it alone
  // And every sound the page could make is kept in view: its music players and its sound effects' mixer
  await page.addInitScript(() => {
    window.players = new Set(); window.mixers = [];
    const play = HTMLMediaElement.prototype.play; HTMLMediaElement.prototype.play = function () { window.players.add(this); return play.call(this); };
    const Mixer = window.AudioContext; window.AudioContext = class extends Mixer { constructor(...a) { super(...a); window.mixers.push(this); } };
    window.heard = () => [...window.players].some((p) => !p.paused) || window.mixers.some((m) => m.state === 'running');
  });
  let recording = [], down = false;
  await page.route('**/api/state*', async (route) => {
    if (down) return route.fulfill({ status: 503, body: 'no' });
    const response = await route.fetch(), json = await response.json();
    json.machine.kind = 'windows';
    json.apps.forEach((a) => { a.busy = a.id === 'piprompter' ? recording : []; });
    await route.fulfill({ response, json });
  });
  await page.addInitScript(() => { window.padAsked = 0; navigator.getGamepads = () => { window.padAsked++; return [{ index: 0, connected: true, id: 'Xbox Wireless Controller', mapping: 'standard', axes: [1, 0, 1, 0], buttons: Array.from({ length: 17 }, () => ({ pressed: true, value: 1 })) }]; }; });
  const [answer] = await Promise.all([page.waitForResponse((r) => new URL(r.url()).pathname === '/room/'), page.click('.rail a.ri[href="/room/"]')]);
  assert.match(answer.headers()['content-security-policy'], /script-src 'self'/, 'the page is under the rules');
  assert.ok(await arrive(page), 'the gorilla offers to show a newcomer round');
  assert.equal(await seen(page, '#back'), 1, 'a way back');
  assert.equal(await seen(page, '#build'), 0, 'no Claude');
  // The radio is off until it is switched on by hand: a click in the page starts nothing
  const says = () => page.locator('#mute-says').textContent();
  await page.mouse.click(640, 420);
  await page.waitForTimeout(600);
  assert.equal(await says(), 'Radio off');
  assert.equal(await page.evaluate(() => window.players.size), 0, 'no music started by itself');
  await press(page, '#mute');
  await page.waitForFunction(() => [...window.players].some((p) => !p.paused), null, { timeout: 10000 });
  // Only music that is free for anyone to use, every tune of it there, and Next moves on
  await menu(page);
  assert.equal(await seen(page, '#mute') + await seen(page, '#skip'), 2, 'the radio and its Next');
  const tunes = new Set();
  for (let i = 0; i < 14; i++) { await press(page, '#skip'); tunes.add(await page.locator('#mute-says').textContent()); }
  assert.ok(tunes.size >= 6, `many tunes in turn, shuffled: ${tunes.size}`);
  assert.ok([...tunes].every((t) => t.startsWith('Gorilla FM: ') && !/elevator|whiskey|alley/i.test(t)), [...tunes].join(', '));
  for (const gone of ['waiting-music', 'whiskey-waltz', 'alley-catz']) assert.equal((await fetch(`${home}room/sounds/${gone}.mp3`)).status, 404, `${gone} is not in Studio`);
  // A read or a recording starts while the radio plays: the page goes silent at once, music and sound effects, and the radio stays off after
  await grab(page); // a sound effect or two, so their mixer is running
  assert.ok(await page.evaluate(() => window.heard()), 'it can be heard before');
  recording = ['recording'];
  await page.waitForFunction(() => !window.heard() && document.getElementById('mute-says').textContent === 'Radio off', null, { timeout: 6000 });
  await press(page, '#mute');
  await grab(page);
  await page.waitForTimeout(400);
  assert.ok(!await page.evaluate(() => window.heard()) && await says() === 'Radio off', 'nothing switches it on during a take');
  recording = [];
  await page.waitForTimeout(4500);
  assert.ok(await says() === 'Radio off' && !await page.evaluate(() => [...window.players].some((p) => !p.paused)), 'the radio stays off after the take');
  await press(page, '#mute');
  await page.waitForFunction(() => [...window.players].some((p) => !p.paused), null, { timeout: 10000 });
  // Studio stops answering: silent too
  down = true;
  await page.waitForFunction(() => !window.heard() && document.getElementById('mute-says').textContent === 'Radio off', null, { timeout: 6000 });
  down = false;
  await page.waitForTimeout(2500);
  for (let i = wrong.length; i--;) if (/api\/state|503/.test(wrong[i])) wrong.splice(i, 1); // that silence was asked for here
  assert.equal(await says(), 'Radio off');
  // A fresh load has it off again, even when it was on
  await press(page, '#mute');
  await page.waitForFunction(() => [...window.players].some((p) => !p.paused), null, { timeout: 10000 });
  await page.reload();
  assert.ok(!await arrive(page), 'told no thanks, the gorilla does not come back');
  await page.mouse.click(640, 420);
  await page.waitForTimeout(600);
  assert.ok(await says() === 'Radio off' && !await page.evaluate(() => window.heard()), 'off again on a fresh load');
  // Shelves built to size, and LED strips, are on the shelf
  await kit(page);
  await page.fill('#shelf-find', 'led strip');
  const found = await page.locator('#shelf .rows button').filter({ visible: true }).allTextContents().then((all) => all.map((t) => t.trim()));
  assert.ok(found.length && found.length < 6 && found.some((t) => t.startsWith('LED strip')), found.join(', '));
  await page.fill('#shelf-find', '');
  assert.equal(await seen(page, '#hire-open'), 1);
  assert.ok(await page.locator('#shelf').getByText('In stock at GORILLAGEAR').count());
  await example(page);
  // With a day price on the hire key the top row is at its longest: every key of it stays in the window, Menu last of all.
  await page.waitForFunction(() => document.querySelector('#hire-open').textContent.includes('£'));
  const size = page.viewportSize();
  for (const width of [1024, 1280, 1366, 1536]) {
    await page.setViewportSize({ width, height: 800 });
    assert.ok(await page.evaluate(() => document.querySelector('#show-more').getBoundingClientRect().right <= innerWidth), `Menu is in the window at ${width} wide`);
  }
  await page.setViewportSize(size);
  await page.waitForFunction(() => document.querySelectorAll('#pieces li').length > 5, null, { timeout: 30000 });
  await page.waitForTimeout(2500); // the models come in, and the room is kept a moment after the last change
  const pieces = await inRoom(page);
  await picture(page, '4-room');
  assert.equal(await page.evaluate(() => window.padAsked), 0, 'the controller was never read');
  assert.equal(await seen(page, '#pad'), 0);
  await press(page, '.menu:has(.pad-keys) summary');
  assert.equal(await seen(page, '.pad-keys') + await seen(page, '.pad-off'), 0, 'and Keys says nothing of one');
  await page.keyboard.press('Escape');
  assert.ok(!asked.some((u) => u.origin !== new URL(home).origin), 'nothing asked of anywhere else');
  assert.ok(!asked.some((u) => u.pathname.startsWith('/api/') && !/^\/api\/(state|rooms)/.test(u.pathname)), 'nothing else asked of Studio');
  assert.ok(asked.some((u) => u.pathname.endsWith('.glb')), 'the models came');
  assert.ok(asked.filter((u) => u.pathname.startsWith('/room/sounds/radio/')).length >= 14, 'the tunes came');
  await page.reload();
  await page.waitForFunction((n) => document.querySelectorAll('#pieces li').length === n, pieces, { timeout: 30000 });
  // The pinball machine: Play opens the game, a page of Studio's own in a frame, which never reads the controller; a prize it
  // reports is kept; and a take shuts it at once, so nothing of it is heard
  await page.evaluate(() => { const R = window.roomBuilder, q = R.piece('pinball', { x: 2, y: 2 }); q.id = 9100; R.state.pieces.push(q); R.state.sel = R.state.pieces.indexOf(q); R.draw(); R.mark(); });
  await page.click('#t-play');
  const game = await (await page.waitForSelector('#pinplay iframe')).contentFrame();
  await game.waitForSelector('#leave', { state: 'visible', timeout: 20000 });
  assert.match(game.url(), /\/room\/pinball\/(index\.html)?\?room&nopad$/);
  assert.equal(await game.locator('button').filter({ hasText: /bonus/i }).count(), 0, 'no shortcut into the bonus room');
  await game.waitForTimeout(1500);
  assert.equal(await game.evaluate(() => window.padAsked), 0, 'the game leaves the controller alone too');
  await game.evaluate(() => parent.postMessage({ gbpin: true, event: 'prize', id: 'pinball-100k' }, location.origin));
  await page.waitForFunction(() => (localStorage.getItem('gbpin.prizes') || '').includes('pinball-100k') || document.querySelector('#shelf [data-prize="pinball-100k"]:not(.locked)'), null, { timeout: 5000 }).catch(() => {});
  recording = ['recording'];
  await page.waitForFunction(() => !document.querySelector('#pinplay iframe') && !window.heard(), null, { timeout: 6000 });
  await page.click('#t-play');
  await page.waitForTimeout(500);
  assert.equal(await page.locator('#pinplay iframe').count(), 0, 'it stays off during a take');
  recording = [];
  await page.waitForTimeout(4500);
  await page.click('#t-play');
  await (await (await page.waitForSelector('#pinplay iframe')).contentFrame()).click('#leave');
  await page.waitForFunction(() => !document.querySelector('#pinplay iframe'));
  await page.evaluate(() => { const R = window.roomBuilder; R.state.pieces = R.state.pieces.filter((q) => q.id !== 9100); R.state.sel = -1; R.draw(); R.mark(); });
  await page.waitForTimeout(1500);
  // GORILLAGEAR's own studio, from its model, and the view cube beside it
  await example(page, 0);
  await page.waitForFunction(() => document.querySelectorAll('#pieces li').length > 15, null, { timeout: 30000 });
  await page.waitForTimeout(2500);
  await picture(page, '4b-studio-001');
  await page.click('#cube .f-top', { position: { x: 29, y: 29 } });
  await page.click('#cube-right');
  await page.click('#cube-home');
  await page.waitForTimeout(900);
  await Promise.all([page.waitForURL(home), page.click('#back')]);
  await page.waitForSelector('.rail');
  await page.close();

  // The hire links' one switch reaches it
  page = await open(1280, 800, { hire: false });
  assert.equal(await seen(page, '.rail a.ri[href="/room/?hire=0"]'), 1);
  await page.click('.rail a.ri[href^="/room/"]');
  await arrive(page);
  assert.equal(await seen(page, '#hire-open'), 0);
  assert.equal(await page.locator('#shelf').getByText('In stock at GORILLAGEAR').count(), 0);
  await page.close();

  // A small tablet, upright and on its side
  for (const [w, h, name] of [[744, 1133, '5-tablet'], [1133, 744, '6-tablet-wide']]) {
    page = await open(w, h, { touch: true });
    await page.click('.rail a.ri[href="/room/"]');
    await arrive(page);
    await example(page);
    await page.waitForFunction(() => document.querySelectorAll('#pieces li').length > 5, null, { timeout: 30000 });
    await page.waitForTimeout(2000);
    await picture(page, name);
    await fits(page);
    await page.close();
  }

  assert.deepEqual(wrong, []);
  console.log(`ok: the room builder in Studio. Pictures in ${pictures}`);
} finally {
  await browser.close();
  running.forEach((p) => p.kill());
  rmSync(dir, { recursive: true, force: true });
}
