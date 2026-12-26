// The top of the page in a real browser, from a big screen to a phone: everything fits, also when the Wi-Fi is marked and says why.
//   node internal/hub/status.test.mjs <the hub, built> <the stand-ins, built> [folder for pictures]
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [hub, standins, pictures = join(tmpdir(), 'status')] = process.argv.slice(2);
mkdirSync(pictures, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), 'hub-status-')), home = 'http://127.0.0.1:8099/';
const running = [spawn(standins, ['-dir', dir, '-scene', 'working'], { stdio: 'ignore' }), spawn(hub, ['--service', '--port', '8099', '--dir', join(dir, 'studio')], { stdio: 'ignore' })];
const browser = await chromium.launch();
// what PiPrompter says, and what is then read at the top
const cases = [['', '92%'], ['No internet', 'No internet'], ['Losing 100% of packets', 'Unsteady']];
try {
  for (let i = 0; ; i++) { try { if ((await (await fetch(`${home}api/state`)).json()).status.wifi) break; } catch (e) { if (i > 80) throw e; } if (i > 80) throw new Error('the stand-ins never showed'); await new Promise((r) => setTimeout(r, 100)); }
  for (const locale of ['en-GB', 'en-US']) { // 14:05, and the longer 02:05 PM
    for (const width of [1920, 1799, 1700, 1699, 1560, 1400, 1300, 1240, 1140, 1100, 1024, 980, 900, 800, 390, 360]) {
      for (const [note, reads] of cases) {
        const page = await browser.newPage({ locale, viewport: { width, height: 800 } });
        await page.route('**/api/state*', async (route) => {
          const response = await route.fetch(), json = await response.json();
          json.status.wifi = { connected: true, hotspot: false, band: '2.4', signal: 92, bars: 4, ...(note && { level: 'low', note }) };
          await route.fulfill({ response, json });
        });
        await page.goto(home);
        await page.waitForSelector('.st .bars', { state: 'attached' });
        const what = `${width} wide, ${locale}, ${note || 'all well'}`;
        const { clash, wide, wifi, title } = await page.evaluate(() => {
          const all = [...document.querySelectorAll('.top .brand, .top .nav .b, .status > *, .tools .b')].map((x) => [x.textContent.trim() || x.className, x.getBoundingClientRect()]).filter(([, r]) => r.width);
          const st = document.querySelector('.bars').parentElement;
          return {
            clash: all.flatMap(([a, r], i) => all.slice(i + 1).filter(([, q]) => r.left < q.right - 1 && q.left < r.right - 1 && r.top < q.bottom - 1 && q.top < r.bottom - 1).map(([b]) => `${a} / ${b}`)),
            wide: all.filter(([, r]) => r.right > innerWidth + 1).map(([a]) => a), wifi: st.innerText, title: st.title,
          };
        });
        assert.deepEqual(clash, [], `${what}: things along the top overlap`);
        assert.deepEqual(wide, [], `${what}: something runs off the side`);
        if (note) assert.ok(wifi.includes(reads), `${what}: the reason can be read, not "${wifi}"`);
        assert.ok(title.includes(note || reads), `${what}: ${title}`);
        if (locale === 'en-GB' && note === 'No internet') await page.screenshot({ path: join(pictures, `${width}.png`) });
        await page.close();
      }
    }
  }
  console.log('ok');
} finally {
  await browser.close();
  for (const p of running) p.kill();
  rmSync(dir, { recursive: true, force: true });
}
