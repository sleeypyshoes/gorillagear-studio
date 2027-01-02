// The room builder's rooms, kept by Studio: what was in the browser before goes there once, another device has the same, and two devices at
// once lose nothing.
//   node internal/hub/room-store.test.mjs <the hub, built>
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const dir = mkdtempSync(join(tmpdir(), 'hub-rooms-')), home = 'http://127.0.0.1:8096/';
const hub = spawn(process.argv[2], ['--service', '--port', '8096', '--dir', join(dir, 'studio')], { stdio: 'ignore' });
const browser = await chromium.launch({ args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const kept = async () => (await fetch(`${home}api/rooms`)).json();
const until = async (what, says) => { for (let i = 0; i < 60; i++) { if (await what()) return; await new Promise((r) => setTimeout(r, 200)); } assert.fail(says); };
const sofa = (id) => ({ id, kind: 'sofa', name: `Sofa ${id}`, x: 2, y: 2, z: 0, w: 2, d: 0.9, h: 0.8, turn: 0 });
const room = { w: 6, d: 4, h: 3 };
try {
  await until(() => kept().catch(() => null), 'the hub never came up');
  const device = async (before) => {
    const context = await browser.newContext({ viewport: { width: 1280, height: 800 } }), page = await context.newPage();
    page.wrong = [];
    page.on('pageerror', (e) => page.wrong.push(e.message));
    if (before) { await page.goto(`${home}api/ping`); await page.evaluate((all) => { for (const k in all) localStorage.setItem(`room-builder/${k}`, JSON.stringify(all[k])); }, before); }
    await page.goto(`${home}room/?guide=0`, { waitUntil: 'domcontentloaded' });   // no tour from the gorilla (room.test.mjs has it), and no wait for every model: three pages draw at once here
    await until(() => page.locator('#keep-says').textContent().then((t) => /kept in Studio/.test(t)), 'it never said that rooms are kept');
    return page;
  };
  // The example studios have a window of their own, from the top row. The first is GORILLAGEAR's own studio: the second is taken here.
  const example = async (page) => { await page.click('#show-examples'); await page.locator('#examples button').nth(1).click(); };
  // The Room menu starts away, with its sections shut.
  const side = async (page) => { if (!await page.locator('#set-name').isVisible()) { if (!await page.locator('aside').first().isVisible()) await page.click('#show-side'); await page.evaluate(() => { for (const d of document.querySelectorAll('details.grp')) d.open = true; }); } };
  const setups = (page) => page.locator('#sets li button:first-child').allTextContents();
  const pieces = (page) => page.locator('#pieces li').count();

  // A browser with a room, a set-up and a badge from before Studio kept them
  const old = { 'sandbox/room': { json: JSON.stringify({ room, pieces: [sofa(1), sofa(2)], dim: 40 }), at: 1798000000000 }, 'setups/sold1': { json: JSON.stringify({ id: 'sold1', name: 'Podcast', pieces: [sofa(1)], dim: 60, room }), at: 5 }, 'sandbox/badges': { json: JSON.stringify({ won: [], points: 30, adds: [] }), at: 5 } };
  const laptop = await device(old);
  assert.deepEqual(await setups(laptop), ['Podcast']);
  assert.equal(await pieces(laptop), 2, 'the room from last time');
  let all = await kept();
  assert.ok(all.now.room.pieces.length === 2 && all.setups.length === 1 && all.setups[0].id === 'sold1');
  assert.ok(await laptop.evaluate(() => localStorage.getItem('room-builder/setups/sold1') && localStorage.getItem('room-builder/sandbox/room')), 'the browser keeps its own too');

  // Another device has them, and what it had itself goes beside them
  const ipad = await device({ 'sandbox/room': { json: JSON.stringify({ room, pieces: [sofa(7)], dim: 40 }), at: 1798000000000 }, 'setups/sold2': { json: JSON.stringify({ id: 'sold2', name: 'podcast', pieces: [sofa(3)], dim: 60, room }), at: 5 } });
  let names = await setups(ipad);
  assert.ok(names.length === 3 && names.includes('Podcast') && names.includes('podcast 2') && names.some((n) => n.startsWith('Room from ')), names.join());
  assert.equal(await pieces(ipad), 2, "Studio's room, not its own older one");

  // Both have it open and both change it: the first is the room, the other's becomes a set-up
  const at = all.now.at;
  await example(laptop);
  await until(async () => (all = await kept()).now.at > at, "the laptop's change arrives");
  const theirs = JSON.stringify(all.now.room);
  await example(ipad);
  await until(async () => (all = await kept()).setups.length === 4, "the iPad's is kept as a set-up");
  assert.equal(JSON.stringify(all.now.room), theirs, "the laptop's room is as it was");
  assert.match(await ipad.locator('#keep-says').textContent(), /changed on another device too/);

  // Saved and deleted by hand, and none of it comes back after a reload
  await side(laptop);
  await laptop.fill('#set-name', 'Two cameras');
  await laptop.press('#set-name', 'Enter');
  await until(async () => (await kept()).setups.some((s) => s.name === 'Two cameras'), 'a new set-up arrives');
  await laptop.click('button[aria-label="Delete the set-up Podcast"]');
  await until(async () => !(await kept()).setups.some((s) => s.name === 'Podcast'), 'and a deleted one goes');
  await laptop.reload({ waitUntil: 'domcontentloaded' });   // not every model: two pages draw at once here
  await until(async () => (await setups(laptop)).includes('Two cameras'), 'they are there after a reload');
  assert.ok(!(await setups(laptop)).includes('Podcast'), 'what was deleted stays deleted, though the browser still has its old copy');

  // A browser that never had a room opens the one in Studio, and adds nothing
  await laptop.close(); await ipad.close();   // each draws a whole studio with nothing but the processor, and a third page would wait for ever
  const before = (await kept()).setups.length, phone = await device();
  assert.ok(await pieces(phone) > 2 && (await setups(phone)).length === before && (await kept()).setups.length === before);

  // Studio can't be reached: the page says so and works on
  const page = await browser.newPage();
  await page.route('**/api/rooms', (route) => route.abort());
  await page.goto(`${home}room/?guide=0`, { waitUntil: 'domcontentloaded' });   // no tour from the gorilla (room.test.mjs has it), and no wait for every model: three pages draw at once here
  await until(() => page.locator('#keep-says').textContent().then((t) => /isn't being kept/.test(t)), 'it says when it keeps nothing');
  assert.deepEqual([...laptop.wrong, ...ipad.wrong, ...phone.wrong], []);
  console.log('ok: rooms are kept in Studio');
} finally {
  await browser.close();
  hub.kill();
  rmSync(dir, { recursive: true, force: true });
}
