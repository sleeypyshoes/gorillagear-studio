/* suite-app
{
  "suite": 1,
  "id": "gorillagear.dji-rs",
  "name": "DJI RS gimbal",
  "what": "Pan and tilt a DJI RS gimbal over Bluetooth, on a tripod or on a slider",
  "kind": "plugin",
  "type": "kit",
  "by": "GORILLAGEAR",
  "version": "0.3.1",
  "for": ["multicam"],
  "kit": { "device": "gimbal", "connect": { "how": "bluetooth", "names": ["RS 2", "RS 3", "RS 4", "RS 5", "DJI RS"] } }
}
*/

// The messages (the frame, the joystick, staying connected) are from nk-gimbal, https://github.com/nk-pwr/nk-gimbal,
// Copyright (c) 2026 Nk Lab, MIT License, recorded there from an RS 2. The numbers below were measured on an RS 4.
//
// The gimbal takes a speed for each axis, like a joystick, and says where it is only once a second. So this adds up what it was told to do
// since then, which is where it is now, and five times a second it corrects the speed by how far that is from the line of the move.

const WRITE = 'fff5', SAYS = 'fff4';
const TICK = 200, MIDDLE = 1024, MOST = 398;      // MOST: the furthest that was seen
const FASTEST = 18;                               // degrees a second we ask for at most
const RATE = 0.049;                               // degrees a second for each step of the joystick. The gimbal's own speed setting may change it
const DELAY = 170;                                // ms from telling it to hearing that it moves
const LOST = 3500;                                // ms without hearing where it is
const OFF = 15;                                   // degrees from the line: something is wrong
const CLOSE = 0.3;                                // degrees: it is there
const RANGE = { pan: [-170, 170], tilt: [-50, 50] };
const AXES = ['pan', 'tilt'];

let seq = 0, battery = null, at = null, heardAt = 0, line = null, waiting = [], ticking = false, still = 0;
let told = [{ time: 0, pan: 0, tilt: 0 }], going = { pan: 0, tilt: 0 };      // degrees it was told to go, all added up, and the joystick now
let base = null, rate = { pan: RATE, tilt: RATE }, before = null;            // where it is = base + told
const seen = {};

function crc(bytes, value, poly) {
  for (const b of bytes) {
    value ^= b;
    for (let i = 0; i < 8; i++) value = value & 1 ? (value >> 1) ^ poly : value >> 1;
  }
  return value;
}
const low = (n) => [n & 255, (n >> 8) & 255];

function frame(to, type, id, payload, set = 0x04, number = (seq = (seq + 1) & 0xffff)) {
  const head = [0x55, ...low(0x0400 | (13 + payload.length))];
  const all = [...head, crc(head, 0x77, 0x8c), 0x02, to, ...low(number), type, set, id, ...payload];
  return [...all, ...low(crc(all, 0x3692, 0x8408))];
}
const joystick = (pan, tilt) => frame(0x04, 0x40, 0x01, [...low(MIDDLE + Math.round(tilt)), ...low(MIDDLE), ...low(MIDDLE + Math.round(pan)), 0, 0, 2]);
const HERE = [0x66, 0x24, 0xc0, 0x1d, 0, 0, 0x1c, 0x10, 0x51, 1, 0, 0, 0, 0x0c, 0, 0, 0x50, 0, 0xf1, 3];
const send = (bytes) => link.write(WRITE, bytes, { answer: false });

// What it says comes in pieces, which may hold a part of a message or several of them
function heard(bytes) {
  waiting.push(...bytes);
  while (waiting.length > 3) {
    const size = (waiting[1] | (waiting[2] << 8)) & 0x3ff;
    if (waiting[0] !== 0x55 || size < 13 || crc(waiting.slice(0, 3), 0x77, 0x8c) !== waiting[3]) { waiting.shift(); continue; }
    if (waiting.length < size) return;
    const one = waiting.splice(0, size), sum = crc(one.slice(0, -2), 0x3692, 0x8408);
    if ((one[size - 2] | (one[size - 1] << 8)) === sum) {
      // "Are you there?", once a second. It hangs up after 60 of these with no answer
      if (one[9] === 0 && one[10] === 0 && one[8] & 0x40) send(frame(one[4], 0x80, 0x00, [0], 0x00, one[6] | (one[7] << 8))).catch(() => {});
      else message(one[9], one[10], one.slice(11, -2));
    }
  }
}
const degrees = (p, i) => (((p[i] | (p[i + 1] << 8)) << 16) >> 16) / 10;
function message(set, id, p) {
  const name = `${set.toString(16)}/${id.toString(16)}`;
  if (!seen[name]) { seen[name] = true; console.log(`says ${name}: ${p.map((b) => b.toString(16).padStart(2, '0')).join(' ')}`); }
  // Bytes 1 and 2 are its voltage. Sometimes everything in this one is 0: then it doesn't say how full it is
  if (set === 0x0d && id === 0x02 && (p[1] || p[2]) && p[20] <= 100 && p[20] !== battery) device.battery(battery = p[20]);
  if (set !== 0x04 || id !== 0x05 || p.length < 6) return;      // where it is: tilt (level is 180), roll, pan
  const up = 180 - degrees(p, 0);
  measured({ pan: degrees(p, 4), tilt: up > 180 ? up - 360 : up });
}

// How far it was told to go, up to a moment
function toldAt(time) {
  let i = told.length - 1;
  while (i > 0 && told[i].time > time) i--;
  const a = told[i], b = told[i + 1], part = b && time > a.time ? (time - a.time) / (b.time - a.time) : 0;
  const now = b ? 0 : Math.max(0, time - a.time) / 1000;      // still going, at the speed of the last message
  return Object.fromEntries(AXES.map((k) => [k, a[k] + (b ? (b[k] - a[k]) * part : going[k] * rate[k] * now)]));
}
const where = (time) => { const t = toldAt(time); return { pan: base.pan + t.pan, tilt: base.tilt + t.tilt }; };

function measured(is) {
  const now = Date.now(), then = toldAt(now - DELAY);
  heardAt = now;
  if (!base) base = { ...is };
  for (const k of AXES) {
    const off = is[k] - then[k] - base[k];
    if (before) {      // it goes faster or slower than thought: its speed is set differently
      const thought = then[k] - before.told[k], went = is[k] - before.is[k];
      if (Math.abs(thought) > 2) rate[k] = Math.max(RATE / 4, Math.min(RATE * 6, rate[k] * (1 + Math.max(-0.5, Math.min(3, went / thought - 1)) * 0.6)));
    }
    if (line && Math.abs(off) > 1.5) console.log(`${k}: ${off.toFixed(1)}° from where it was thought to be, ${rate[k].toFixed(3)} a step`);
    base[k] += off * (line ? 0.7 : 1);
  }
  before = { is, told: then };
  if (!at) at = is;
}

async function push(pan, tilt) {
  const now = Date.now(), sum = toldAt(now);
  told.push({ time: now, ...sum });
  if (told.length > 40) told.shift();
  going = { pan, tilt };
  await send(joystick(pan, tilt));
}

async function tick() {
  if (ticking) return;
  ticking = true;
  try {
    const now = Date.now();
    at = where(now - DELAY);
    device.at(at);
    if (!line) {
      if (still > 0) { still--; await push(0, 0); }      // said more than once, as nothing answers
      return;
    }
    if (now - heardAt > LOST) throw new Error('It no longer says where it is, so it was stopped.');
    const time = (now - line.began) / 1000, here = where(now), speed = { pan: 0, tilt: 0 };
    let there = time >= line.seconds;
    for (const k of Object.keys(line.to)) {
      const way = line.to[k] - line.from[k];
      const next = line.from[k] + way * Math.min(1, (time + TICK / 1000) / line.seconds);      // where it should be at the next message
      const off = next - here[k];
      if (Math.abs(off) > OFF) throw new Error('It didn’t go where it was sent, so it was stopped.');
      if (Math.abs(line.to[k] - here[k]) > CLOSE) there = false;
      const steady = time < line.seconds ? way / line.seconds : 0;
      const wanted = steady + (off - steady * TICK / 1000) * (time < line.seconds ? 1.5 : 3);
      speed[k] = Math.max(-MOST, Math.min(MOST, wanted / rate[k]));
    }
    if (there) {
      // At rest where it should be, as far as was told. Once it has said so itself, that is that.
      if (line.rest && heardAt > line.rest + 700) { rest(); return; }
      line.rest = line.rest || now;
      await push(0, 0);
      return;
    }
    if (time > line.seconds + 5) { rest(); await push(0, 0); return; }
    line.rest = 0;
    await push(speed.pan, speed.tilt);
  } catch (error) {
    rest();
    await push(0, 0).catch(() => {});
    device.lost(error.message);
  } finally {
    ticking = false;
  }
}
function rest() {
  line = null;
  still = 5;
}

kit({
  async connect() {
    if (device.pretend) at = { pan: 0, tilt: 0 };
    else {
      await link.subscribe(SAYS, heard);
      await send(frame(0xe5, 0x00, 0x12, HERE));
      for (let i = 0; i < 50 && !at; i++) await sleep(100);
      console.log(`it said: ${Object.keys(seen).join(', ') || 'nothing'}`);
      if (!at) throw new Error('It is connected, but doesn’t say where it is. Is its own app closed, and the gimbal awake?');
      setInterval(() => send(frame(0xe5, 0x00, 0x12, HERE)).catch(() => {}), 1000);
    }
    device.axes([
      { key: 'pan', label: 'Pan', min: RANGE.pan[0], max: RANGE.pan[1], unit: '°', fastest: FASTEST },
      { key: 'tilt', label: 'Tilt', min: RANGE.tilt[0], max: RANGE.tilt[1], unit: '°', fastest: FASTEST },
    ]);
    device.at(at);
    setInterval(device.pretend ? pretend : tick, device.pretend ? 50 : TICK);
  },

  async move(to, seconds) {
    line = { from: base ? where(Date.now()) : { ...at }, to, began: Date.now(), seconds: Math.max(0.2, seconds), rest: 0 };
  },

  async stop() {
    rest();
    if (!device.pretend) await push(0, 0);
  },
});

function pretend() {
  if (!line) return;
  const part = Math.min(1, (Date.now() - line.began) / 1000 / line.seconds);
  for (const k of Object.keys(line.to)) at[k] = line.from[k] + (line.to[k] - line.from[k]) * part;
  if (part === 1) line = null;
  device.at(at);
}
