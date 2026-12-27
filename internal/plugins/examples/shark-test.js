/* suite-app
{
  "suite": 1,
  "id": "mine.shark-test",
  "name": "Shark test",
  "what": "Slide and pan an iFootage Shark Slider Nano II over Bluetooth",
  "kind": "plugin",
  "type": "kit",
  "by": "GORILLAGEAR",
  "version": "0.1.0",
  "for": ["multicam"],
  "kit": { "device": "slider", "connect": { "how": "bluetooth", "names": ["Nano_II"] } }
}
*/

// The messages were worked out from a recording of the maker's own app with one slider. Only messages that the app sent are used here:
// saying hello and goodbye, and the joystick. The slider never says where it is, so this adds up how far it was told to go.

const WRITE = 'fff2', SAYS = 'fff1';
const TICK = 100;                                 // ms between messages, as in the app
const SPEED = { slide: 14, pan: 180 };            // cm and degrees a second at full joystick (the maker's figures, NOT MEASURED YET)
const PLUS = { slide: 1, pan: 1 };                // 1 if more is to the right, seen from the front of the slider, or -1 (pan NOT CHECKED YET)
const MOST = 100, QUIET = 1500;                   // the furthest the joystick goes, and ms without an answer before it is stopped
const LENGTHS = { 460: 23, 660: 43, 860: 63 };    // how far each model slides, in cm
const TURN = 180;
const REPEAT = 20;                                // how often it is told to let go, at most
const AXES = ['slide', 'pan'];

const TABLE = Array.from({ length: 256 }, (_, n) => { for (let i = 0; i < 8; i++) n = n & 1 ? (n >>> 1) ^ 0xedb88320 : n >>> 1; return n >>> 0; });
function crc(list) {
  let c = 0xffffffff;
  for (const b of list) c = TABLE[(c ^ b) & 255] ^ (c >>> 8);
  c = (c ^ 0xffffffff) >>> 0;
  return [c >>> 24, (c >>> 16) & 255, (c >>> 8) & 255, c & 255];
}

let count = 0, at = null, line = null, joy = { slide: 0, pan: 0 }, since = 0, still = 0, ticking = false, answered = 0, quiet = false, zero = 0, waiting = [], own = false, awake = null;
const answers = {};                               // counter: what waits for it
const kept = { model: '460', at: null, ...(device.kept || {}) };

function frame(kind, command, data) {
  count = count % 255 + 1;                        // never 0
  const body = [kind, command, 0, data.length + 1, count, ...data];
  return [0xaa, 0xbb, ...body, ...crc(body), 0xbb, 0xaa];
}
const send = (bytes) => link.write(WRITE, bytes, { answer: false });

// Sends one and waits until it is agreed to
async function say(command, data) {
  const bytes = frame(0x03, command, data), mine = count;
  let yes = null;
  answers[mine] = (reply) => { yes = reply[1] === 1; };
  await send(bytes);
  for (let i = 0; i < 20 && yes === null; i++) await sleep(50);
  delete answers[mine];
  if (!yes) throw new Error('The slider didn’t answer. Is the Moco app closed on your phone?');
}
const control = (on) => [255, 255, 255, 255, 255, 255, 255, on ? 1 : 0, 255];

function heard(bytes) {
  waiting.push(...bytes);
  while (waiting.length > 5) {
    if (waiting[0] !== 0xaa || waiting[1] !== 0xbb) { waiting.shift(); continue; }
    const size = 12 + ((waiting[4] << 8) | waiting[5]);
    if (size > 200) { waiting.shift(); continue; }
    if (waiting.length < size) return;
    const body = waiting.slice(2, size - 6), sum = crc(body);
    if (sum.some((b, i) => b !== waiting[size - 6 + i])) { waiting.shift(); continue; }
    waiting.splice(0, size);
    if (body[0] === 0x03) {
      answered = Date.now();
      if (body[1] === 0x04 && (body[4] - zero + 255) % 255 < 30) quiet = true;
      if (answers[body[4]]) answers[body[4]](body.slice(5));
    } else if (body[0] === 0x06 && body[1] === 0x02) {
      if (awake !== body[5]) console.log(`06 02 says ${body[5]}`);
      awake = body[5];
    } else if (body[0] === 0x16 && !own) {        // it plays a move of its own, from its screen or the app
      own = true;
      device.note('It was moved by itself. Put it where it was, or say again where it is.');
    }
  }
}

const way = (k) => PLUS[k] * (k === 'slide' && kept.round ? -1 : 1);

// How far it has gone since the last look
function count_up() {
  const now = Date.now(), time = (now - since) / 1000;
  since = now;
  for (const k of AXES) at[k] += joy[k] * way(k) * SPEED[k] / 100 * time;
}
async function push(want) {
  const now = Date.now(), moving = want.slide || want.pan;
  if (moving && !run) run = { began: now, sum: { slide: 0, pan: 0 }, n: 0 };
  if (run && moving) { run.sum.slide += want.slide; run.sum.pan += want.pan; run.n++; }
  if (run && !moving) { console.log(`pushed ${((now - run.began) / 1000).toFixed(2)} s, on average slide ${(run.sum.slide / run.n).toFixed(0)} pan ${(run.sum.pan / run.n).toFixed(0)}`); device.note(`Last push: ${((now - run.began) / 1000).toFixed(1)} s, slide ${(run.sum.slide / run.n).toFixed(0)}, pan ${(run.sum.pan / run.n).toFixed(0)}`); run = null; }
  count_up();
  joy = want;
  await send(frame(0x03, 0x04, [want.slide & 255, want.pan & 255, 0, 0, 0, 0]));
}

// The app asks these all the time, and without them it seems to doze off: then it answers, and doesn't move
let asked = 0, run = null;
async function ask_on() {
  if (Date.now() - asked < 1000) return;
  asked = Date.now();
  await send(frame(0x06, 0x02, []));
}

async function tick() {
  if (ticking) return;
  ticking = true;
  try {
    await ask_on();
    if (!line) {
      if (still > 0) {                            // let go: said again until it has answered one of these, as the link can be slow
        still--;
        if (still < REPEAT - 2 && quiet) still = 0;
        else await push({ slide: 0, pan: 0 });
        if (!still) keep();
      }
      return;
    }
    if (Date.now() - answered > QUIET) throw new Error('The slider no longer answers, so it was told to stop.');
    count_up();
    const time = (Date.now() - line.began) / 1000, want = { slide: 0, pan: 0 };
    for (const k of Object.keys(line.to)) {
      const next = line.from[k] + (line.to[k] - line.from[k]) * Math.min(1, (time + TICK / 1000) / line.seconds);
      const steps = (next - at[k]) / (TICK / 1000) / (SPEED[k] / 100) * way(k);
      want[k] = Math.max(-MOST, Math.min(MOST, Math.round(steps)));
    }
    if (time >= line.seconds && AXES.every((k) => !want[k]) || time > line.seconds + 2) rest();
    await push(want);
    device.at({ ...at });
  } catch (error) {
    rest();
    await push({ slide: 0, pan: 0 }).catch(() => {});
    keep();
    device.lost(error.message);
  } finally {
    ticking = false;
  }
}
function rest() { line = null; still = REPEAT; quiet = false; zero = count % 255 + 1; }
function keep() { kept.at = { ...at }; device.at({ ...at }); device.keep(kept); }

kit({
  async connect() {
    at = kept.at ? { ...kept.at } : { slide: LENGTHS[kept.model] / 2, pan: 0 };
    since = answered = Date.now();
    if (!device.pretend) {
      await link.subscribe(SAYS, heard);
      await say(0x05, control(true));
      await say(0x02, [1]);                       // as the app does
      await push({ slide: 0, pan: 0 });
      answered = Date.now();
    }
    device.axes([
      { key: 'slide', label: 'Slide', min: -2000, max: 2000, unit: 'cm', fastest: SPEED.slide },
      { key: 'pan', label: 'Pan', min: -9000, max: 9000, unit: '°', fastest: SPEED.pan },
    ]);
    device.controls([
      { key: 'left', label: 'It’s at the left end', type: 'button' },
      { key: 'ahead', label: 'It faces straight ahead', type: 'button' },
      { key: 'round', label: 'The camera faces the other way', type: 'switch', value: !!kept.round },
      { key: 'model', label: 'Which one', type: 'choice', options: Object.keys(LENGTHS) },
    ]);
    device.show({ model: kept.model, round: !!kept.round });
    device.at({ ...at });
    setInterval(device.pretend ? pretend : tick, device.pretend ? 50 : TICK);
  },

  async set(key, value) {
    if (line) throw new Error('Wait until it stands still.');
    if (key === 'left') at.slide = 0;
    if (key === 'ahead') at.pan = 0;
    if (key === 'round') { kept.round = !!value; at.slide = LENGTHS[kept.model] - at.slide; }
    if (key === 'model') { kept.model = String(value); keep(); device.lost('Connecting again, for the other length.'); return; }
    own = false;
    device.note('');
    keep();
  },

  async move(to, seconds) {
    if (!line) answered = Date.now();
    if (!device.pretend) count_up();
    line = { from: { ...at }, to, began: Date.now(), seconds: Math.max(0.1, seconds) };
    if (!device.pretend) await tick();
  },

  async stop() {
    rest();
    if (!device.pretend) await push({ slide: 0, pan: 0 });
  },

  async disconnect() {
    if (device.pretend) return;
    await push({ slide: 0, pan: 0 });
    await push({ slide: 0, pan: 0 });
    keep();
    await send(frame(0x03, 0x05, control(false)));
  },
});

function pretend() {
  if (!line) return;
  const part = Math.min(1, (Date.now() - line.began) / 1000 / line.seconds);
  for (const k of Object.keys(line.to)) at[k] = line.from[k] + (line.to[k] - line.from[k]) * part;
  if (part === 1) { line = null; keep(); }
  device.at({ ...at });
}
