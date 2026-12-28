// A shoot's timeline on Home in a real browser: every camera with clips is drawn, also when the take knows it by another name.
//   node internal/hub/timeline.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'timeline')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-timeline-')), home = 'http://127.0.0.1:8098/';
const save = (path, what) => { mkdirSync(join(path, '..'), { recursive: true }); writeFileSync(path, JSON.stringify(what)); };

// a finished shoot: what its folder calls the cameras, what the take calls them, and the cuts
function shoot(name, ts, devices, cameras, events = []) {
  const at = join(dir, 'shoots', name);
  save(join(at, 'take.json'), { format: 'take', version: 1, id: '1', started: { ts: 1000 }, ended: { ts: 11000 }, cameras, events });
  save(join(at, 'shoot.json'), { format: 'shoot', version: 1, name, started: { ts }, takes: [{ id: '1', log: 'take.json' }],
    devices: [...devices.map(([id, called]) => ({ id, kind: 'camera', name: called })), { id: 'prompter-mic', kind: 'recorder', name: 'Prompter mic' }] });
  save(join(at, 'jobs.json'), { format: 'jobs', version: 1, steps: [{ step: 'sync', app: 'anysync', state: 'done' }], notes: [] });
  save(join(at, 'Premiere', `${name}.prproj`), '');
  writeFileSync(join(at, 'Premiere', `${name}.prproj`), gzipSync(`<PremiereData>${events.length ? '<Sequence ObjectUID="1"/>' : ''}</PremiereData>`)); // with cuts it has them in it
  save(join(at, 'XML', `${name} - Premiere.xml`), '');
}
shoot('From a card', 5e12, [['camera-a', 'ILCE-7M4']], [{ id: '4f297b6d', name: 'A7 IV' }]);
shoot('Two cameras', 4e12, [['camera-a', 'ILCE-7M3'], ['camera-b', 'ILCE-7M4']], [{ id: '1', name: 'A7 IV' }, { id: '2', name: 'A7 III' }],
  [{ kind: 'switch', camera_id: '1', ts: 1000 }, { kind: 'switch', camera_id: '2', ts: 6000 }]);
shoot('And an action camera', 3e12, [['1', 'Main'], ['camera-b', 'GoPro']], [{ id: '1', name: 'Main' }], [{ kind: 'switch', camera_id: '1', ts: 1000 }]);
shoot('One stayed off', 2e12, [['1', 'Main'], ['2', 'Close']], [{ id: '1', name: 'Main' }, { id: '2', name: 'Close' }]);

const running = [spawn(standins, ['-dir', dir, '-scene', 'empty'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', '8098', '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
const browser = await chromium.launch();
try {
  for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).shoots.length === 4) break; } catch (e) { if (i > 80) throw e; } if (i > 80) throw new Error('the shoots never showed'); await new Promise((r) => setTimeout(r, 100)); }
  const page = await browser.newPage({ viewport: { width: 1400, height: 800 } });
  // as on the machine's own screen, which can open the edit
  await page.route('**/api/state*', async (route) => { const response = await route.fetch(), json = await response.json(); json.folders = true; await route.fulfill({ response, json }); });
  await page.goto(home);
  // each lane as [how much of it is clip, how much is the picture in the edit], in tenths
  const lanes = () => page.$$eval('.job .lane', (all) => all.map((lane) => ['.base', '.in'].map((kind) => Math.round([...lane.querySelectorAll(kind)].reduce((n, c) => n + parseFloat(c.style.width), 0) / 10))));
  for (const [name, want] of [
    ['From a card', [[10, 10], [10, 0]]],
    ['Two cameras', [[10, 5], [10, 5], [10, 0]]],
    ['And an action camera', [[10, 10], [10, 0], [10, 0]]],
    ['One stayed off', [[10, 0], [10, 0], [10, 0]]], // two cameras and no cuts: it can't say which is the picture
  ]) {
    await page.selectOption('#pickshoot', { label: name });
    await page.waitForFunction((n) => { const s = document.querySelector('#pickshoot'); return s.selectedOptions[0].text === n; }, name);
    await page.waitForTimeout(200);
    assert.deepEqual(await lanes(), want, name);
    assert.equal(await page.getByText('Premiere opens an empty project').count(), name === 'From a card' || name === 'One stayed off' ? 1 : 0, `${name}: what to bring in`);
    await page.locator('.job').screenshot({ path: join(pictures, `${name}.png`) });
  }
  console.log('ok');
} finally {
  await browser.close();
  for (const p of running) p.kill();
  rmSync(dir, { recursive: true, force: true });
}
