/* suite-app
{
  "suite": 1,
  "id": "gorillagear.shark-nano",
  "name": "Shark Nano II slider",
  "what": "Slide and pan an iFootage Shark Slider Nano II over Bluetooth",
  "kind": "plugin",
  "type": "kit",
  "by": "GORILLAGEAR",
  "version": "0.4.1",
  "for": ["multicam"],
  "kit": { "device": "slider", "connect": { "how": "bluetooth", "names": ["Nano_II"] } }
}
*/

// The messages were worked out from recordings of the maker's own app with one slider. Only messages that the app sent are used here:
// hello and goodbye, the joystick, and setting its keyframe A, as it answers that one with where it is. So keyframe A on the slider is
// always the last place it stood still. While it moves, this adds up how far it was told to go, and puts that right once it stands still.

const WRITE = 'fff2', SAYS = 'fff1';
const TICK = 100;                                 // ms between messages, as in the app
const RATE = 20000;                               // steps a second at full joystick, for both (measured from the recordings)
const STEPS = { slide: 10000, pan: 65536 / 360 }; // in a cm (until both its ends are known) and a degree (NOT CHECKED YET)
const AHEAD = 32768;                              // what it says when it faces straight ahead
const SPEED = { slide: RATE / STEPS.slide, pan: RATE / STEPS.pan };      // cm and degrees a second at full joystick
const PLUS = { slide: 1, pan: 1 };                // 1 if more is to the right, seen from the front of the slider, or -1 (pan NOT CHECKED YET)
const MOST = 100, QUIET = 1500;                   // the furthest the joystick goes, and ms without an answer before it is stopped
const LENGTHS = { 460: 23, 660: 43, 860: 63 };    // how far each model slides, in cm
const LESS = 1;                                   // to the left it goes this much slower than the joystick says (measured on one slider)
const TURN = 180;
const REPEAT = 20;                                // how often it is told to let go, at most
const REST = 400;                                 // ms after letting go before it is asked where it is
const OFF = { slide: 0.1, pan: 0.4 }, TRIES = 2;  // further off than this it goes there again, so often
const WRONG = { slide: 3, pan: 30 };              // so far off that it was stopped, or moved by hand: left alone
const EVERY = 120000;                             // ms after which a long move waits a moment for it, to see where it really is
const AXES = ['slide', 'pan'];

const TABLE = Array.from({ length: 256 }, (_, n) => { for (let i = 0; i < 8; i++) n = n & 1 ? (n >>> 1) ^ 0xedb88320 : n >>> 1; return n >>> 0; });
function crc(list) {
  let c = 0xffffffff;
  for (const b of list) c = TABLE[(c ^ b) & 255] ^ (c >>> 8);
  c = (c ^ 0xffffffff) >>> 0;
  return [c >>> 24, (c >>> 16) & 255, (c >>> 8) & 255, c & 255];
}

let count = 0, at = null, line = null, joy = { slide: 0, pan: 0 }, since = 0, still = 0, ticking = false, answered = 0, quiet = false, zero = 0, waiting = [], own = 0, awake = null;
let look = null, due = 0, goal = null, tries = 0, told = null;      // look: asked where it is. due: when to ask. told: what the joystick did since the last answer
const answers = {};                               // counter: what waits for it
const kept = { model: '460', left: null, right: null };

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
      if (body[1] === 0x03) heard_place(body.slice(5));
      if (body[1] === 0x04 && (body[4] - zero + 255) % 255 < 30) quiet = true;
      if (answers[body[4]]) answers[body[4]](body.slice(5));
    } else if (body[0] === 0x06 && body[1] === 0x02) {
      if (awake !== body[5]) { awake = body[5]; console.log(`its motors: ${awake}`); says(); if (awake !== 0) due = Date.now() + REST; }
    } else if (body[0] === 0x06 && body[1] === 0x03) {
      const now = hex(body.slice(5));
      if (now !== slots) { slots = now; console.log(`its keyframes: ${now}`); }
    } else if (body[0] === 0x16) own = Date.now();      // it plays a move of its own, from its screen
  }
}

const straight = (to, seconds) => (k, from, time) => from + (to[k] - from) * Math.min(1, time / seconds);

const way = (k) => PLUS[k] * (k === 'slide' && kept.round ? -1 : 1);

let slots = '';                                   // which of its own keyframes are set, 01 for each, A first
const hint = () => {
  if (awake === 0) return 'Its motors are off, so you can slide it by hand. Press its two buttons together to turn them on again';
  if (!known && !device.pretend) return 'It hasn’t said where it is yet. Move it a little with the joystick.';
  return kept.left === null ? 'Slide it gently to its left end with the joystick, then press “It’s at the left end”. The same on the right.'
    : kept.right === null ? 'Now slide it gently to its right end, and press “It’s at the right end”.' : '';
};
const says = () => device.note(hint(), { off: awake === 0 });
// Until both its ends are known it isn't held back at either, or a person couldn't take it there
function axes() {
  const all = LENGTHS[kept.model], free = !device.pretend && (kept.left === null || kept.right === null);
  device.axes([
    { key: 'slide', label: 'Slide', min: free ? -all : 0, max: free ? 2 * all : all, unit: 'cm', fastest: SPEED.slide * 0.8 },
    { key: 'pan', label: 'Pan', min: -TURN, max: TURN, unit: '°', fastest: SPEED.pan * 0.8 },
  ]);
}
function controls() {
  if (!ready) return;
  const main = kept.left === null || kept.right === null;      // under the cameras too, until they were pressed
  device.controls([
    { key: 'left', label: 'It’s at the left end', type: 'button', main },
    { key: 'right', label: 'It’s at the right end', type: 'button', main },
    { key: 'round', label: 'The camera faces the other way', type: 'switch', value: !!kept.round },
    { key: 'model', label: 'Which one', type: 'choice', options: Object.keys(LENGTHS) },
  ]);
}

// It says where it is twice when its keyframe A was empty: first where it was some time before, then where it is now.
// If it says so only once, that counts only after it has been seen to follow a push, or once both its ends are known.
const MORE = 400, NEVER = 500, ASKS = 8;                   // ms to wait for the second one, and for any. It often answers only when asked again
const SAME = 60;                                  // steps
let heardLast = '', seen = null, repeats = 0, unsaid = 0, single = null, follows = false;
const hex = (list) => list.map((b) => b.toString(16).padStart(2, '0')).join(' ');
function heard_place(data) {
  if (hex(data) !== heardLast) console.log(`place ${look ? `after ${Date.now() - look.sent} ms` : 'unasked'}: ${hex(data)}`);
  heardLast = hex(data);
  if (!look || (data.length !== 9 && data.length !== 15) || data[0] !== 0) return;
  look.said.push(data);
  look.heard = Date.now();
  unsaid = 0;
  if (look.said.length === 2 && data.length === 9) there(data);
}
// With its keyframe A set, the answer is longer: the slide in the same place, and nothing for the pan, which stays as it was added up
const places = (data) => ({ slide: ((data[4] << 16) | (data[5] << 8) | data[6]) >>> 0, pan: data.length === 9 ? (data[7] << 8) | data[8] : null });
// A single answer is where it stood when it was asked the time before. So it is asked until it says the same twice.
function again(data) {
  if (seen && Math.abs(places(seen).slide - places(data).slide) < SAME) { seen = null; once(data); return; }
  look = null;
  if (++repeats < ASKS) { seen = data; due = Date.now(); } else { console.log('it says something else every time'); unsure(); }
}
function once(data) {
  const now = places(data), gone = told && single && (single.slide - now.slide) / RATE, asked = told && told.slide / 100;
  if (told && single && told.slide) console.log(`slide went ${(gone).toFixed(3)}, told ${asked.toFixed(3)} (seconds at full joystick)`);
  if (told && single && Math.abs(asked) > 0.1 && gone / asked > 0.5 && gone / asked < 1.5) follows = true;
  single = now;
  if (bothEnds() && place(now.slide) > -WRONG.slide && place(now.slide) < LENGTHS[kept.model] + WRONG.slide) follows = true;      // it was measured against its ends before
  if (follows) there(data); else { look = null; told = { from: null, slide: 0, pan: 0, time: 0 }; }
}
function there(data) {
  const { slide, pan } = places(data), was = look.at;
  single = { slide, pan };
  if (told && (told.time || !told.from || Math.abs(slide - told.from.slide) > SAME)) console.log(`went slide ${told.from ? slide - told.from.slide : '?'} pan ${told.from && pan !== null && told.from.pan !== null ? pan - told.from.pan : '?'} in ${(told.time / 1000).toFixed(2)} s, told ${told.slide.toFixed(0)} ${told.pan.toFixed(0)} (stick x s). It is at ${slide} ${pan}`);
  told = { from: { slide, pan }, slide: 0, pan: 0, time: 0 };
  look = null;
  const moved = !(Math.abs(slide - kept.steps) < SAME);
  kept.steps = slide;
  if (kept.left === null && !known) kept.guess = slide + (kept.round ? LENGTHS[kept.model] - was.slide : was.slide) * STEPS.slide;      // it stays where it was added up to be
  const now = { slide: place(slide), pan: pan === null ? was.pan : (AHEAD - pan) / STEPS.pan * PLUS.pan };
  now.pan += Math.round((was.pan - now.pan) / 360) * 360;      // it starts again after a whole turn
  if (known && Date.now() - placed > EVERY / 2) console.log(`put right by ${(now.slide - was.slide).toFixed(3)} cm`);
  placed = Date.now();
  asking = false;
  for (const k of AXES) at[k] += now[k] - was[k];              // it may have set off again in the meantime
  if (!known) { known = true; says(); }
  if (moved) keep(); else if (ready) tell();
  if (line || !goal) return;
  if (tries < TRIES && Object.keys(goal).some((k) => Math.abs(goal[k] - at[k]) > OFF[k]) && Object.keys(goal).every((k) => Math.abs(goal[k] - at[k]) < WRONG[k])) {
    tries++;
    line = { from: { ...at }, to: goal, began: Date.now(), seconds: Math.max(0.3, ...Object.keys(goal).map((k) => Math.abs(goal[k] - at[k]) / SPEED[k] * 4)) };
    line.along = straight(line.to, line.seconds);
    answered = Date.now();
  } else goal = null;
}
const BY_HAND = 700;                              // ms between two looks while its motors are off
let looked = 0, asking = false;                   // asking: it finds out where the hand left it
let placed = 0;                                   // when it last said where it is
const tell = () => device.at({ ...at }, { rest: !device.pretend && (awake === 0 ? asking : known && Date.now() - placed > EVERY) });
const unsure = () => { placed = Date.now() - EVERY + 30000; tell(); };      // it doesn't say: the move goes on, and it is asked again later
let known = false, ready = false;                 // ready: its axes are declared
// The more it says, the further left it is
const bothEnds = () => kept.left !== null && kept.right !== null;
function ends() {
  if (bothEnds()) {
    const steps = (kept.left - kept.right) / LENGTHS[kept.model];
    if (steps > 5000 && steps < 20000) { STEPS.slide = steps; SPEED.slide = RATE / steps; }
  }
}
function place(steps) {
  const cm = ((kept.left === null ? kept.guess : kept.left) - steps) / STEPS.slide;
  return kept.round ? LENGTHS[kept.model] - cm : cm;
}
async function where() {
  due = 0;
  looked = Date.now();
  if (awake === 0 && ready && !asking) { asking = true; tell(); }
  look = { at: { ...at }, said: [], sent: Date.now() };
  await send(frame(0x03, 0x03, [1, 2, 2, 2, 2, 2, 2, 2]));
}

const real = (k, stick) => (k === 'slide' && stick < 0 ? Math.min(0, stick + LESS) : stick);

// How far it has gone since the last look
function count_up() {
  const now = Date.now(), time = (now - since) / 1000;
  since = now;
  for (const k of AXES) at[k] += real(k, joy[k]) * way(k) * SPEED[k] / 100 * time;
  if (told && (joy.slide || joy.pan)) { told.time += time * 1000; for (const k of AXES) told[k] += real(k, joy[k]) * time; }
}
async function push(want) {
  count_up();
  joy = want;
  await send(frame(0x03, 0x04, [want.slide & 255, want.pan & 255, 0, 0, 0, 0]));
}

// The app asks these all the time, and without them it seems to doze off: then it answers, and doesn't move
let asked = 0;
async function ask_on() {
  if (Date.now() - asked < 1000) return;
  asked = Date.now();
  await send(frame(0x06, 0x02, []));
  await send(frame(0x06, 0x03, []));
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
        if (!still) { keep(); due = Date.now() + REST; }
      } else if (own && Date.now() - own > 2000) { own = 0; due = Date.now(); }
      else if (due && Date.now() >= due) await where();
      else if (awake === 0 && !look && Date.now() - looked > BY_HAND) { repeats = unsaid = 0; seen = null; due = Date.now(); }      // it follows the hand that slides it
      else if (look && look.said.length && (look.said[0].length > 9 || Date.now() - look.heard > MORE)) again(look.said[look.said.length - 1]);
      else if (look && Date.now() - look.sent > NEVER) { look = null; if (++unsaid < ASKS) due = Date.now(); else { console.log('it did not say where it is'); unsure(); } }
      return;
    }
    if (Date.now() - answered > QUIET) throw new Error('The slider no longer answers, so it was told to stop.');
    count_up();
    const time = (Date.now() - line.began) / 1000, want = { slide: 0, pan: 0 };
    for (const k of Object.keys(line.to)) {
      const next = line.along(k, line.from[k], time + TICK / 1000);
      const steps = (next - at[k]) / (TICK / 1000) / (SPEED[k] / 100) * way(k);
      want[k] = Math.max(-MOST, Math.min(MOST, Math.round(k === 'slide' && steps < -0.5 ? steps - LESS : steps)));
    }
    if (awake === 0) { goal = null; rest(); [want.slide, want.pan] = [0, 0]; }
    else if (time >= line.seconds && AXES.every((k) => !want[k]) || time > line.seconds + 2) rest();
    await push(want);
    tell();
  } catch (error) {
    goal = null;
    rest();
    await push({ slide: 0, pan: 0 }).catch(() => {});
    keep();
    device.lost(error.message);
  } finally {
    ticking = false;
  }
}
function rest() { [seen, repeats, unsaid] = [null, 0, 0]; line = null; still = REPEAT; quiet = false; zero = count % 255 + 1; }
function keep() { if (ready) tell(); kept.pan = Math.round(at.pan * 10) / 10; device.keep(kept); }

kit({
  async connect() {
    Object.assign(kept, device.kept);
    ends();
    at = { slide: LENGTHS[kept.model] / 2, pan: kept.pan || 0 };      // it doesn't always say how far it is panned
    since = answered = Date.now();
    if (!device.pretend) {
      await link.subscribe(SAYS, heard);
      await say(0x05, control(true));
      await say(0x02, [1]);                       // as the app does
      await push({ slide: 0, pan: 0 });
      answered = Date.now();
      await sleep(REST);
      await where();
      for (let i = 0; i < 20 && !known; i++) await sleep(50);
    }
    axes();
    ready = true;
    controls();
    device.show({ model: kept.model, round: !!kept.round });
    tell();
    says();
    setInterval(device.pretend ? pretend : tick, device.pretend ? 50 : TICK);
  },

  async set(key, value) {
    if (line) throw new Error('Wait until it stands still.');
    if (!device.pretend && (look || due || still || !known)) throw new Error('Wait a second, until it has said where it is.');
    if ((key === 'left' || key === 'right') && !device.pretend) { kept[key] = kept.steps; ends(); at.slide = place(kept.steps); axes(); controls(); console.log(`its ends: left ${kept.left}, right ${kept.right}, ${STEPS.slide.toFixed(0)} steps a cm`); }
    if (key === 'round') { kept.round = !!value; at.slide = LENGTHS[kept.model] - at.slide; }
    if (key === 'model') { kept.model = String(value); keep(); device.lost('Connecting again, for the other length.'); return; }
    says();
    keep();
  },

  async move(to, seconds, along = straight(to, seconds)) {
    if (awake === 0) throw new Error(hint());
    if (!line) answered = Date.now();
    if (!device.pretend) count_up();
    [goal, tries, due] = [{ ...to }, 0, 0];
    line = { from: { ...at }, to, began: Date.now(), seconds, along };
    if (!device.pretend) await tick();
  },

  async stop() {
    goal = null;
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
  goal = null;
  const time = (Date.now() - line.began) / 1000;
  for (const k of Object.keys(line.to)) at[k] = line.along(k, line.from[k], time);
  if (time >= line.seconds + 0.3) { line = null; keep(); }
  tell();
}
