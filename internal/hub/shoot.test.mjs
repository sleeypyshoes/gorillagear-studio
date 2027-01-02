// The 3D room on the Room page: Studio, the real Multicam with pretend lights and cameras in it, and the room builder's room in that.
//   node internal/hub/shoot.test.mjs <the hub, built> <a Python that has Multicam> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hubAt, python, pictures = join(tmpdir(), 'shoot')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-shoot-')), home = 'http://127.0.0.1:8094/', cams = 'http://127.0.0.1:8095';
mkdirSync(join(dir, 'apps'));
const launch = [python, '-m', 'multicam', '--demo', '2', '--port', '8095', '--config', join(dir, 'multicam.json')];
writeFileSync(join(dir, 'apps', 'multicam.json'), JSON.stringify({ id: 'multicam', name: 'Multicam', kind: 'app', window: { desktop: true, none: true }, serves: { port: 8095, page: '/' }, launch }));
const multicam = spawn(launch[0], launch.slice(1), { stdio: 'ignore' });
const hub = spawn(hubAt, ['--service', '--port', '8094', '--dir', dir], { stdio: 'ignore' });
const browser = await chromium.launch({ args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const until = async (what, says) => { for (let i = 0; i < 100; i++) { const got = await Promise.resolve().then(what).catch(() => null); if (got) return got; await new Promise((r) => setTimeout(r, 200)); } assert.fail(says); };
const call = async (at, path, body) => { const r = await fetch(at + path, body ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : {}); const got = await r.json(); assert.ok(r.ok, JSON.stringify(got)); return got; };
const theRoom = () => call(cams, '/api/room');
try {
  await until(() => call(home, 'api/rooms'), 'the hub never came up');
  await until(theRoom, 'Multicam never came up');
  const found = (await call(cams, '/api/lights/find', {})).found.filter((f) => f.free);
  for (const [i, name] of ['Key light', 'Colour light'].entries()) await call(cams, '/api/lights', { key: found[i].key, name, kind: 'colour' });
  const key = (await theRoom()).things.find((t) => t.name === 'Key light').id;
  await call(cams, '/api/room', { things: { [key]: { x: 1.2, y: 2.4, z: 1.9, yaw: 40, tilt: -15 } } });
  await call(cams, `/api/lights/${key}/state`, { on: true, brightness: 70, mode: 'colour', hue: 270, saturation: 90 });

  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } }), wrong = [];
  page.setDefaultTimeout(8000);
  page.on('pageerror', (e) => wrong.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') wrong.push(m.text()); });
  await page.goto(home);
  await page.waitForSelector('#showme .sm-card');
  await page.keyboard.press('Escape');
  await page.click('.rail [data-to=lights]');
  const inner = (part) => until(() => page.frames().find((f) => f.url().includes(part)), `no frame with ${part}`);
  const multi = await inner(':8095/');
  await multi.waitForSelector('[data-room-tab="3d"]');
  const room = await inner('/room/?for=shoot');

  // No room yet: it says to build one first, and where
  await room.waitForSelector('text=Build your room first');
  await page.screenshot({ path: join(pictures, '1-first.png') });
  await page.setViewportSize({ width: 1440, height: 900 });

  // A room was made in the builder: it is there to pick, and Multicam's room takes its size
  const pieces = [{ id: 1, kind: 'sofa', name: 'Sofa', x: 3, y: 0.6, z: 0, turn: 0 }, { id: 2, kind: 'desk', name: 'Desk', x: 5, y: 2, z: 0, turn: 270 }, { id: 3, kind: 'light', name: 'Planned light', x: 1, y: 1 }, { id: 4, kind: 'person', name: 'Host', x: 3, y: 2 }, { id: 5, kind: 'camera', name: 'Wide', x: 3.4, y: 3.8, h: 1.4, turn: 180, lens: 28 }];
  await call(home, 'api/rooms/setups/podcast1', { name: 'Podcast corner', room: { room: { w: 6, d: 4, h: 3 }, pieces, dim: 50 } });
  await room.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
  await room.click('.rooms button:has-text("Podcast corner")');
  let now = await until(async () => { const r = (await theRoom()).rooms[0]; return r.model === 'podcast1' && r; }, 'the pick arrives');
  assert.deepEqual([now.name, now.w, now.d, now.h], ['Podcast corner', 6, 4, 3]);
  await room.waitForSelector('.shoot .chip:has-text("Key light")');
  const chips = await room.locator('.shoot .chip').allTextContents();
  assert.ok(chips.includes('Presenter') && !chips.includes('Host'), chips.join());
  // The whole plan is put down at once: the only person is the plan's, and stands where it has them. Two lights and two cameras nobody can tell apart stay faint
  const host = await until(async () => { const t = (await theRoom()).things.find((x) => x.kind === 'person'); return t.x === 3 && t; }, 'the plan is put down as the room is picked');
  assert.equal((await theRoom()).rooms[0].match['person:Host'], host.id);
  assert.deepEqual((await room.locator('.shoot .chip.faint').allTextContents()).sort(), ['Planned light', 'Wide']);
  await page.waitForTimeout(1500);
  await page.screenshot({ path: join(pictures, '2-room.png') });

  // Pressing a light opens it beside the room, and what is changed there shows in the room
  await room.click('.shoot .chip:has-text("Key light")');
  await multi.waitForSelector(`.room-open[data-thing="${key}"]`);
  await room.waitForSelector('.shoot .chip[aria-pressed=true]:has-text("Key light")', { state: 'attached' });
  assert.equal(await room.locator('#t-name').textContent(), 'Key light', "the builder's buttons are on it, with its name");
  const dot = () => room.locator('.shoot .chip:has-text("Key light") i').getAttribute('style');
  const was = await dot();
  assert.ok(was);
  await page.screenshot({ path: join(pictures, '3-light.png') });
  await call(cams, `/api/lights/${key}/state`, { on: false });
  await until(async () => !(await dot()), 'a light that goes off goes off in the room');

  // Dragging it by its name says where it stands
  const before = (await theRoom()).things.find((t) => t.id === key);
  const spot = await room.locator('#t-name').boundingBox();
  await page.mouse.move(spot.x + spot.width / 2, spot.y + spot.height / 2);
  await page.mouse.down();
  await page.mouse.move(spot.x + spot.width / 2 + 40, spot.y + spot.height / 2 + 30, { steps: 6 });
  await page.mouse.up();
  const after = await until(async () => { const t = (await theRoom()).things.find((x) => x.id === key); return (t.x !== before.x || t.y !== before.y) && t; }, 'a drag arrives');
  assert.ok(after.placed && after.z === before.z && after.yaw === before.yaw, 'only where it stands');
  assert.equal(JSON.stringify((await call(home, 'api/rooms')).setups[0].room.pieces), JSON.stringify(pieces), "the builder's own room is as it was");

  // Set up from the plan: what is only planned is faint, each is matched to a real one, and "It's there" puts that one where the plan has it
  await multi.click('[data-key=plan]');
  await multi.waitForSelector('.plan-row');
  assert.deepEqual(await multi.locator('.plan-row b').allTextContents(), ['Wide', 'Planned light', 'Host']);
  const real = (key) => multi.locator(`[data-planned="${key}"] select`), press = (key, what) => multi.click(`[data-planned="${key}"] [data-key=${what}]`);
  assert.equal(await real('light:Planned light').inputValue(), '?', 'two lights and nothing to go by: a person says');
  assert.equal(await real('person:Host').inputValue(), 'me', 'the only person');
  await room.waitForSelector('.shoot .chip.faint:has-text("Planned light")');
  await real('light:Planned light').selectOption({ label: 'Colour light' });
  await until(async () => (await theRoom()).rooms[0].match['light:Planned light'] === found[1].id || Object.keys((await theRoom()).rooms[0].match).length === 2, 'the match is kept');
  await page.waitForTimeout(800);
  await page.screenshot({ path: join(pictures, '6-plan.png') });
  const colour = (await theRoom()).things.find((t) => t.name === 'Colour light'), lit = async () => (await call(cams, '/api/lights')).lights.find((l) => l.id === colour.id).state.on, on = await lit();
  await press('light:Planned light', 'plan-flash');
  await until(async () => (await lit()) !== on, 'Flash switches the real one');
  await until(async () => (await lit()) === on, 'and back');
  await press('light:Planned light', 'plan-there');
  const put = await until(async () => { const t = (await theRoom()).things.find((x) => x.id === colour.id); return t.placed && t; }, "It's there places it");
  assert.deepEqual([put.x, put.y], [1, 1]);
  await multi.waitForSelector('[data-planned="light:Planned light"].there');
  await until(async () => !(await room.locator('.shoot .chip.faint:has-text("Planned light")').count()), 'and it is no longer faint');
  await multi.waitForSelector('[data-planned="person:Host"].there');

  // Lining up a camera: its planned shot, drawn by the room, beside or over its live picture
  await real('camera:Wide').selectOption({ label: 'Camera 1' });
  const kept = page.waitForResponse((r) => r.url().endsWith('/api/rooms/shots'));
  await press('camera:Wide', 'plan-line');
  await multi.waitForSelector('.line.drawn');
  assert.equal((await kept).status(), 200, 'Studio keeps it, for an AI to look at');
  const colours = (which) => multi.locator(which).evaluate((c) => new Set(new Uint32Array(c.getContext('2d').getImageData(0, 0, c.width, c.height).data.buffer)).size);
  assert.ok(await colours('.line-plan') > 20, 'the planned shot has a picture in it');
  await until(async () => await colours('.line-real canvas') > 20, "so has the camera's");
  await page.screenshot({ path: join(pictures, '10-line.png') });
  await multi.click('[data-key=line-over]');
  await multi.locator('.line-mix input').fill('60');
  assert.equal(await multi.locator('.line-plan').evaluate((c) => getComputedStyle(c).opacity), '0.6');
  await page.waitForTimeout(400);
  await page.screenshot({ path: join(pictures, '11-over.png') });
  await multi.click('[data-key=line-done]');
  const wide = await until(async () => { const t = (await theRoom()).things.find((x) => x.name === 'Camera 1'); return t.placed && t; }, 'It matches places it');
  assert.deepEqual([wide.x, wide.y, wide.z, wide.yaw], [3.4, 3.8, 1.4, 0]);
  assert.ok(await room.locator('.shoot .chip:has-text("Colour light")').count(), 'and the room is as it was');
  await multi.waitForSelector('text=Everything is where the plan has it.');
  await multi.click('[data-key=plan-scene]');
  await multi.fill('#sceneBody [name=name]', 'As planned');
  await page.waitForTimeout(300);
  await page.screenshot({ path: join(pictures, '12-scene.png') });
  await multi.click('#sceneBody [type=submit]');
  assert.ok(await until(async () => (await call(cams, '/api/scenes')).scenes.find((s) => s.name === 'As planned'), 'it is a scene'));
  await page.waitForTimeout(500);
  await page.screenshot({ path: join(pictures, '7-there.png') });

  // As in the builder: the keys and buttons on a chosen light raise, tilt and turn it, and Multicam keeps that. Nothing real moves
  await multi.click('[data-key=plan-done]');
  const thing = async (id) => (await theRoom()).things.find((t) => t.id === id), k0 = await thing(key);
  if (!(await room.locator('#tools').isVisible())) await room.click('.shoot .chip:has-text("Key light")');
  await room.waitForSelector('#tools:visible');
  // Height and tilt by their keys (their sliders are in Settings), the turn by its button
  for (const key of ['r', 'r', 't']) await room.evaluate((key) => { dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true })); }, key);
  await room.click('#t-right');
  const k1 = await until(async () => { const t = await thing(key); return t.yaw !== k0.yaw && t; }, 'what the buttons did arrives');
  assert.deepEqual([Math.round((k1.z - k0.z) * 100), k1.tilt - k0.tilt, (k1.yaw - k0.yaw + 360) % 360, k1.x, k1.y], [10, 2, 5, k0.x, k0.y]);
  assert.match(await room.locator('.shoot .says').textContent(), /Key light: 2\.00 m high/);
  // In its own card: which piece of the plan it is, and Flash
  assert.equal(await multi.locator('[data-key=card-plan]').inputValue(), '', 'not in the plan yet');
  await multi.waitForSelector('[data-key=card-flash]');
  // Through a camera: its real picture lies over the room's, it is moved from where it looks, and locked in
  { // in a window this small another name can lie over part of it, so press a part that shows
    const chip = room.locator('.shoot .chip:has-text("Camera 1")'), position = await chip.evaluate((c) => { const r = c.getBoundingClientRect(); for (let x = 3; x < r.width; x += 4) for (const y of [r.height / 2, 4, r.height - 4]) if (document.elementFromPoint(r.left + x, r.top + y) === c) return { x, y }; return null; });
    assert.ok(position, "some of Camera 1's name shows"); await chip.click({ position });
  }
  await room.click('#t-through');
  await room.waitForSelector('.shoot .looking:visible');
  await multi.waitForSelector('.room3d-real');
  const c0 = await thing('1') || (await theRoom()).things.find((t) => t.name === 'Camera 1');
  assert.equal(await multi.locator('.room3d-real').evaluate((c) => getComputedStyle(c).opacity), '0.5');
  await until(async () => await colours('.room3d-real') > 20, 'the real picture is in it');
  const lies = await multi.locator('.room3d-real').boundingBox(), shot = await room.locator('#shot').boundingBox();
  assert.ok(Math.abs(lies.x - shot.x) < 3 && Math.abs(lies.y - shot.y) < 3 && Math.abs(lies.width - shot.width) < 3, `it lies on the shot: ${JSON.stringify([lies, shot])}`);
  assert.match(await multi.locator('.room3d-real').evaluate((c) => c.style.clipPath), /evenodd.*Z.*M.*Z/, 'with holes where the buttons are');
  await page.waitForTimeout(600);
  await page.screenshot({ path: join(pictures, '13-through.png') });
  await page.mouse.move(shot.x + shot.width / 2, shot.y + shot.height / 2);
  await page.mouse.down(); await page.mouse.move(shot.x + shot.width / 2 + 80, shot.y + shot.height / 2 + 20, { steps: 5 }); await page.mouse.up();
  await room.locator('.looking [data-go=fwd]').click();
  await room.locator('.looking .mix input').fill('80');
  await until(async () => (await multi.locator('.room3d-real').evaluate((c) => getComputedStyle(c).opacity)) === '0.8', 'how much of it shows');
  await room.click('[data-key=lock]');
  const c1 = await until(async () => { const t = (await theRoom()).things.find((x) => x.name === 'Camera 1'); return t.yaw !== c0.yaw && (t.x !== c0.x || t.y !== c0.y) && t; }, 'locked in, it is kept as it was seen');
  assert.ok(c1.tilt !== c0.tilt, 'tilted too');
  await until(async () => !(await multi.locator('.room3d-real').count()), 'and the real picture is taken off');
  assert.ok(!(await room.locator('.shoot .looking').isVisible()));
  // Saved as shot: a set-up of its own with the real things where they stand, under the plan's names. The plan is as it was made
  await multi.click('[data-key=as-shot]');
  const shotAs = await until(async () => (await call(home, 'api/rooms')).setups.find((s) => s.name.startsWith('Podcast corner, as shot')), 'it is kept');
  const cam = shotAs.room.pieces.find((p) => p.kind === 'camera' && p.name === 'Wide');
  assert.ok(cam && Math.abs(cam.x - c1.x) < 0.02 && Math.abs(cam.y - c1.y) < 0.02 && shotAs.room.pieces.some((p) => p.kind === 'sofa'), JSON.stringify(shotAs.room.pieces.map((p) => [p.kind, p.name, p.x, p.y])));
  assert.equal(JSON.stringify((await call(home, 'api/rooms')).setups.find((s) => s.id === 'podcast1').room.pieces), JSON.stringify(pieces), 'the plan is untouched');
  await page.waitForTimeout(400);
  await page.screenshot({ path: join(pictures, '14-as-shot.png') });

  // Checked against the cameras by an AI: the room draws what each real camera would see, and what the AI thinks shows faint, to take or leave
  const ai = (await call(home, 'api/connector/ais', { name: 'Claude', can: 'look' })).key;
  const tool = async (name, args) => (await (await fetch(`${home}mcp`, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: `Bearer ${ai}` }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }) })).json()).result;
  const drawn = await tool('check_room', {});
  assert.ok(!drawn.isError, JSON.stringify(drawn).slice(0, 400));
  const drawings = drawn.content.filter((c) => c.type === 'image');
  assert.ok(drawings.length >= 1 && drawings[0].data.length > 3000, 'a drawing for each placed camera');
  writeFileSync(join(pictures, '15-as-drawn.jpg'), Buffer.from(drawings[0].data, 'base64'));
  const k2 = await thing(key);
  const hinted = await tool('suggest_moves', { moves: [{ thing: key, x: 2.2, y: 2, why: 'In the wide shot it is right of the sofa' }] });
  assert.ok(!hinted.isError, JSON.stringify(hinted));
  await room.waitForSelector('.shoot .tip:has-text("Key light")');
  assert.deepEqual([(await thing(key)).x, (await thing(key)).y], [k2.x, k2.y], 'nothing has moved by it');
  await page.waitForTimeout(600);
  await page.screenshot({ path: join(pictures, '16-suggested.png') });
  await room.click('.shoot .tip [data-key=take]');
  await until(async () => { const t = await thing(key); return t.x === 2.2 && t.y === 2; }, 'taken, it is where the AI thought');
  await until(async () => !(await room.locator('.shoot .tip').count()), 'and the card is gone');
  await tool('suggest_moves', { moves: [{ thing: key, x: 4, y: 1 }] });
  await room.waitForSelector('.shoot .tip:has-text("Key light")');
  await room.click('.shoot .tip [data-key=leave]');
  await page.waitForTimeout(2500);
  assert.ok(!(await room.locator('.shoot .tip').count()) && (await thing(key)).x === 2.2, 'left, nothing changes and it stays away');

  // Its lighting as a look: the room shows it, and the real light changes only when somebody goes to it
  await multi.click('[data-key=plan]');
  await multi.click('[data-key=plan-look]');
  await multi.waitForSelector('.room-look:has-text("Podcast corner")');
  const light = async () => (await call(cams, '/api/lights')).lights.find((l) => l.id === colour.id).state, still = await light();
  assert.notEqual(still.brightness, 70);
  await page.waitForTimeout(500);
  await page.screenshot({ path: join(pictures, '9-look.png') });
  await multi.click('.room-look .btn.primary');
  await until(async () => (await light()).brightness === 70, 'going to it changes the real one');

  // The map is a press away, and stays
  await multi.click('[data-room-tab=map]');
  await multi.waitForSelector('#roomCanvas');
  assert.ok(!(await multi.isVisible('#room3d')));
  await multi.click('[data-room-tab="3d"]');
  assert.ok(await multi.isVisible('#room3d'));

  // On a phone, by touch: a press opens the light, and a finger moves it
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }), small = await phone.newPage();
  small.setDefaultTimeout(30000);   // the room is a good deal more to draw now, and here nothing but the processor draws it
  small.on('pageerror', (e) => wrong.push(e.message));
  await small.goto(home);
  await small.waitForSelector('#showme .sm-card');
  await small.keyboard.press('Escape');
  await small.click('button:visible:has-text("More") >> nth=-1');
  await small.click('[data-to=lights]:visible');
  const within = (part) => until(() => small.frames().find((f) => f.url().includes(part)), `no frame with ${part} on the phone`);
  const hand = await within('/room/?for=shoot'), chip = hand.locator('.shoot .chip:has-text("Key light")');
  await chip.waitFor();
  await small.waitForTimeout(1500);
  await small.screenshot({ path: join(pictures, '4-phone.png') });
  const at = await chip.boundingBox(), x = at.x + at.width / 2, y = at.y + at.height / 2, from = (await theRoom()).things.find((t) => t.id === key);
  assert.ok(at.x >= 0 && at.x + at.width <= 390, 'its name is on the screen');
  const finger = await phone.newCDPSession(small), touch = (type, ...touchPoints) => finger.send('Input.dispatchTouchEvent', { type, touchPoints });
  await touch('touchStart', { x, y });
  for (let i = 1; i <= 6; i++) await touch('touchMove', { x: x - i * 6, y: y + i * 4 });
  await touch('touchEnd');
  await until(async () => { const t = (await theRoom()).things.find((q) => q.id === key); return t.x !== from.x || t.y !== from.y; }, 'a finger moves it');
  await small.waitForTimeout(400);
  await chip.tap();
  await (await within(':8095/')).waitForSelector(`.room-open[data-thing="${key}"]`);
  await small.waitForTimeout(400);
  await small.screenshot({ path: join(pictures, '5-phone-light.png') });
  await (await within(':8095/')).click('[data-key=plan]');
  await (await within(':8095/')).waitForSelector('.plan-row');
  await small.waitForTimeout(600);
  await small.screenshot({ path: join(pictures, '8-phone-plan.png') });
  await phone.close();

  // The room was deleted in the builder: it asks again
  await call(home, 'api/rooms/setups/podcast1/remove', {});
  await room.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
  await room.waitForSelector('text=Which room are you in?');      // the one saved as shot is still there
  assert.deepEqual(wrong, []);

  // Only this machine's own pages may show it in a frame, and only as the room
  const csp = async (path) => (await fetch(home + path)).headers.get('content-security-policy');
  assert.match(await csp('room/?for=shoot'), /frame-ancestors 'self' http:\/\/127\.0\.0\.1:\*/);
  assert.match(await csp('room/'), /frame-ancestors 'none'/);
  console.log('ok: the 3D room on the Room page. Pictures in', pictures);
} finally {
  await browser.close();
  hub.kill();
  multicam.kill();
  await new Promise((r) => setTimeout(r, 400));
  rmSync(dir, { recursive: true, force: true });
}
