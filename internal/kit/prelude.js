// What a kit plug-in sees: kit(), device and link. It runs in front of the plug-in's own code, in the closed-off runner (run.go),
// which has no files, no network and no Bluetooth. Everything goes to the host as a message, and the host decides.
(function (emit, later, cancel, toText, toBytes) {
  'use strict';
  const TYPES = ['switch', 'range', 'choice', 'button', 'hold', 'text'];
  const wrong = (why) => { throw new TypeError(why); };
  const say = (what, more) => emit(JSON.stringify(Object.assign({ say: what }, more)));
  const word = (v, most) => (v === undefined || v === null ? '' : String(v).slice(0, most));
  const told = (e) => word(e && e.message ? e.message : e, 300) || 'It failed without saying why';

  const plain = (v) => (typeof v === 'boolean' || typeof v === 'string' && v.length <= 200 || typeof v === 'number' && isFinite(v));
  function control(c) {
    if (!c || typeof c !== 'object') wrong('a control must be an object');
    const { key, type } = c;
    if (typeof key !== 'string' || !/^[a-z][a-z0-9_]{0,39}$/.test(key)) wrong(`a control's key must be small letters, numbers and _, not ${JSON.stringify(key)}`);
    if (!TYPES.includes(type)) wrong(`the control ${key} needs a type: ${TYPES.join(', ')}`);
    if (typeof c.label !== 'string' || !c.label.trim() || c.label.length > 60) wrong(`the control ${key} needs a label of up to 60 letters`);
    const out = { key, type, label: c.label.trim(), main: c.main === true };
    if (type === 'range') {
      const step = c.step === undefined ? 1 : c.step;
      if (![c.min, c.max, step].every((n) => typeof n === 'number' && isFinite(n)) || c.min >= c.max || step <= 0) wrong(`the control ${key} needs numbers for min and max, min the lower`);
      Object.assign(out, { min: c.min, max: c.max, step, unit: word(c.unit, 8) });
    }
    if (type === 'choice') {
      if (!Array.isArray(c.options) || !c.options.length || c.options.length > 200) wrong(`the control ${key} needs options, a list of words`);
      out.options = c.options.map((o) => word(o, 60));
    }
    if (c.value !== undefined && c.value !== null) { if (!plain(c.value)) wrong(`the control ${key} has a value that isn't a number, a word, true or false`); out.value = c.value; }
    return out;
  }

  // Something that moves: which ways it can go, in its own units. The host has the keyframes, the speeds and the buttons.
  let axes = [];
  function axis(a) {
    if (!a || typeof a !== 'object' || typeof a.key !== 'string' || !/^[a-z][a-z0-9_]{0,39}$/.test(a.key)) wrong('an axis needs a key in small letters');
    if (typeof a.label !== 'string' || !a.label.trim() || a.label.length > 40) wrong(`the axis ${a.key} needs a label of up to 40 letters`);
    if (![a.min, a.max, a.fastest].every((n) => typeof n === 'number' && isFinite(n)) || a.min >= a.max || a.fastest <= 0) wrong(`the axis ${a.key} needs numbers for min, max and fastest (how far it can go in a second)`);
    return { key: a.key, label: a.label.trim(), min: a.min, max: a.max, fastest: a.fastest, unit: word(a.unit, 8) };
  }

  let made = null, options = {}, kept = {}, pretend = false;
  const device = Object.freeze({
    get options() { return Object.assign({}, options); },
    get kept() { return JSON.parse(JSON.stringify(kept)); },
    get pretend() { return pretend; },
    controls(list) {
      if (!Array.isArray(list) || list.length > 40) wrong('device.controls needs a list of up to 40 controls');
      const out = list.map(control);
      if (new Set(out.map((c) => c.key)).size !== out.length) wrong('two controls have the same key');
      say('controls', { controls: out });
    },
    show(values) {
      if (!values || typeof values !== 'object') wrong('device.show needs an object, such as {position: 40}');
      for (const k of Object.keys(values)) if (!plain(values[k])) wrong(`device.show: ${k} isn't a number, a word, true or false`);
      say('values', { values });
    },
    axes(list) {
      if (!Array.isArray(list) || !list.length || list.length > 6) wrong('device.axes needs a list of 1 to 6 axes');
      const out = list.map(axis);
      if (new Set(out.map((a) => a.key)).size !== out.length) wrong('two axes have the same key');
      axes = out;
      say('axes', { axes: out });
    },
    at(where, how) {
      if (!where || typeof where !== 'object') wrong('device.at needs an object, such as {slide: 40}');
      for (const k of Object.keys(where)) {
        if (!axes.some((a) => a.key === k)) wrong(`device.at: there is no axis ${k}. Call device.axes first`);
        if (typeof where[k] !== 'number' || !isFinite(where[k])) wrong(`device.at: ${k} isn't a number`);
      }
      say('at', how && how.rest === true ? { at: where, rest: true } : { at: where });
    },
    path(how) {
      const { leg, part, back, putting, of, start } = how || {}, state = ['ready', 'done'].find((k) => how && how[k] === true);
      if (state) say('path', { state });
      else if (Number.isInteger(putting) && Number.isInteger(of)) say('path', { state: 'putting', putting, of });
      else if (typeof start === 'number' && start >= 0) say('path', { state: 'start', seconds: start });
      else if (Number.isInteger(leg) && leg >= 0 && typeof part === 'number' && part >= 0 && part <= 1) say('path', { state: 'running', leg, part, back: back === true });
      else wrong('device.path needs {ready: true}, {leg: 0, part: 0.5, back: false} or {done: true}');
    },
    note(text, how) { say('note', how && how.off === true ? { text: word(text, 200), off: true } : { text: word(text, 200) }); },
    recording(on) { say('recording', { on: on === true }); },
    battery(percent) { if (typeof percent !== 'number' || !(percent >= 0 && percent <= 100)) wrong('device.battery needs a number from 0 to 100'); say('battery', { percent: Math.round(percent) }); },
    picture(p) {
      const path = p && (p.mjpeg || p.jpeg);
      if (typeof path !== 'string' || !path.startsWith('/')) wrong('device.picture needs {mjpeg: "/path"} or {jpeg: "/path"}');
      say('picture', { picture: { kind: p.mjpeg ? 'mjpeg' : 'jpeg', path: path.slice(0, 1000), port: Number(p.port) || 0, headers: heads(p.headers), fps: Math.min(30, Math.max(0.2, Number(p.fps) || 10)) } });
    },
    keep(value) {
      const text = JSON.stringify(value === undefined ? null : value);
      if (text.length > 16000) wrong('device.keep can hold up to 16,000 letters');
      kept = JSON.parse(text);
      say('keep', { value: kept });
    },
    lost(why) { say('lost', { error: told(why) }); },
  });

  // ---- the way to the device. The host checks each of these against what the person agreed to
  let asks = 0;
  const waiting = new Map(), hearing = new Map();
  const heads = (h) => Object.fromEntries(Object.entries(h || {}).slice(0, 30).map(([k, v]) => [word(k, 80), word(v, 2000)]));
  const ask = (what, more) => new Promise((yes, no) => {
    if (pretend) { no(new Error(`this is the try-out, so nothing is connected (link.${what}). Use device.pretend to act as the device would`)); return; }
    if (waiting.size >= 50) { no(new Error('too many things are being asked of the device at once')); return; }
    const id = ++asks;
    waiting.set(id, { yes, no });
    say('ask', Object.assign({ id, what }, more));
  });
  const listen = (key, fn) => { if (typeof fn !== 'function') wrong('it needs a function to call with what arrives'); hearing.set(key, fn); };
  const link = Object.freeze({
    http(r) {
      r = typeof r === 'string' ? { path: r } : r || {};
      const path = word(r.path, 2000);
      if (!path.startsWith('/')) wrong('link.http needs a path that starts with /. The address is the one the person gave');
      const headers = heads(r.headers);
      let body = r.body === undefined ? '' : toBytes(r.body);
      if (r.json !== undefined) { body = toBytes(JSON.stringify(r.json)); if (!Object.keys(headers).some((k) => k.toLowerCase() === 'content-type')) headers['Content-Type'] = 'application/json'; }
      return ask('http', { method: word(r.method || (body ? 'POST' : 'GET'), 10).toUpperCase(), path, port: Number(r.port) || 0, headers, body, timeout: Math.min(30, Math.max(0.5, Number(r.timeout) || 5)) })
        .then((a) => ({ status: a.status, ok: a.status >= 200 && a.status < 300, headers: a.headers, get bytes() { return toText.bytes(a.body); }, get text() { return toText(a.body); }, json() { return JSON.parse(toText(a.body)); } }));
    },
    send(data) { return ask('send', { body: toBytes(data) }); },
    onData(fn) { listen('', fn); },
    read(id) { return ask('read', { char: word(id, 40) }).then((a) => toText.bytes(a.body)); },
    write(id, data, how) { return ask('write', { char: word(id, 40), body: toBytes(data), answer: !how || how.answer !== false }); },
    subscribe(id, fn) { const char = word(id, 40).toLowerCase(); listen(char, fn); return ask('subscribe', { char }); },
  });

  const FUNCTIONS = ['connect', 'set', 'move', 'stop', 'mark', 'put', 'run', 'light', 'record', 'disconnect'];
  const define = (name, value) => Object.defineProperty(globalThis, name, { value, writable: false, configurable: false });
  define('device', device);
  define('link', link);
  define('kit', (what) => {
    if (made) wrong('kit() can only be called once');
    if (!what || typeof what !== 'object') wrong('kit() needs an object with its functions');
    for (const name of Object.keys(what)) if (!FUNCTIONS.includes(name)) wrong(`kit() doesn't know ${name}. It takes ${FUNCTIONS.join(', ')}`);
    for (const name of Object.keys(what)) if (typeof what[name] !== 'function') wrong(`${name} must be a function`);
    if (!what.connect) wrong('kit() needs a connect function');
    if (what.move && !what.stop) wrong('something with move() needs stop() too');
    if (what.mark && !what.put || !what.put !== !what.run || what.run && !what.move) wrong('put() and run() need each other, and move()');
    made = Object.assign({}, what);
  });
  define('setTimeout', (fn, ms) => later(() => fn(), Number(ms) || 0, false));
  define('setInterval', (fn, ms) => later(() => fn(), Number(ms) || 0, true));
  define('clearTimeout', (id) => cancel(Number(id) || 0));
  define('clearInterval', (id) => cancel(Number(id) || 0));
  define('sleep', (ms) => new Promise((done) => { later(done, Number(ms) || 0, false); }));
  define('bytes', (v) => toText.bytes(toBytes(v)));
  define('text', (v) => toText(toBytes(v)));
  const log = (...all) => say('log', { text: word(all.map((x) => (typeof x === 'string' ? x : x instanceof Error ? told(x) : JSON.stringify(x))).join(' '), 500) });
  define('console', Object.freeze({ log, info: log, warn: log, error: log }));

  const run = (id, fn, ...args) => {
    if (!fn) { say('done', { id, error: 'This plug-in can’t do that' }); return; }
    new Promise((yes) => yes(fn.apply(made, args))).then(() => say('done', { id }), (e) => say('done', { id, error: told(e) }));
  };
  // Where something should be on its way, so that it picks up speed and slows down softly: (key, from, time) => where, after that many seconds.
  // ease: {in, out: how many seconds that takes, from, to: {key: how fast it already goes at the start, and still goes at the end}}
  const alongTheWay = (to, seconds, ease) => {
    const n = (v) => (typeof v === 'number' && isFinite(v) ? v : 0), { from = {}, to: on = {} } = ease || {};
    let first = Math.max(0, n(ease && ease.in)), last = Math.max(0, n(ease && ease.out));
    if (first + last > seconds) { const less = seconds / (first + last); first *= less; last *= less; }
    const soft = (part) => part ** 3 - part ** 4 / 2;      // how far a smooth change of speed has come, 0 to a half
    return (key, start, time) => {
      const a = n(from[key]), b = n(on[key]), end = to[key];
      if (!(seconds > 0)) return end;
      const steady = (end - start - (a * first + b * last) / 2) / (seconds - (first + last) / 2);
      if (time >= seconds) return end + b * Math.min(time - seconds, 0.3);      // on its way through, until it hears where to next
      if (time <= 0) return start;
      if (time < first) return start + a * time + (steady - a) * first * soft(time / first);
      if (time > seconds - last) { const left = seconds - time; return end - b * left - (steady - b) * last * soft(left / last); }
      return start + (a + steady) * first / 2 + steady * (time - first);
    };
  };
  // Every message from the host comes in here
  return function (message) {
    const m = JSON.parse(message);
    if (m.do === 'answer') {
      const w = waiting.get(m.id);
      waiting.delete(m.id);
      if (w && m.error) w.no(new Error(m.error)); else if (w) w.yes(m);
    } else if (m.do === 'data') {
      const fn = hearing.get(m.char || '');
      if (fn) new Promise((yes) => yes(fn(toText.bytes(m.body)))).catch((e) => log('onData: ' + told(e)));
    } else if (m.do === 'connect') {
      if (!made) { say('failed', { error: 'the code never calls kit()' }); return; }
      options = m.options || {}; kept = m.kept || {}; pretend = m.pretend === true;
      say('can', { can: FUNCTIONS.filter((n) => made[n]) });
      new Promise((yes) => yes(made.connect())).then(() => {
        if (made.move && !axes.length) wrong('something with move() must call device.axes in connect()');
        say('ready');
      }).catch((e) => say('failed', { error: told(e) }));
    } else if (m.do === 'set') run(m.id, made && made.set, m.key, m.value);
    else if (m.do === 'move') run(m.id, made && made.move, m.to, m.seconds, alongTheWay(m.to, m.seconds, m.ease));
    else if (m.do === 'mark') run(m.id, made && made.mark, m.index);
    else if (m.do === 'put') run(m.id, made && made.put, m.places);
    else if (m.do === 'run') run(m.id, made && made.run, m.seconds, m.back);
    else if (m.do === 'light') run(m.id, made && made.light, m.state);
    else if (m.do === 'record') run(m.id, made && made.record, m.on);
    else if (m.do === 'stop') run(m.id, made && made.stop);
    else if (m.do === 'bye') run(m.id, made && made.disconnect || (() => {}));
  };
});
