// The guest's page: agree, join, talk, and send in what this device recorded.
import { Across } from './interview-across.js';
import { asker, Call, clock, Ear, frames, stayAwake } from './interview-call.js';
import { FarGuest } from './interview-far.js';
import { canRecord, Recordings } from './interview-record.js';

const page = document.getElementById('page');
// An ordinary link opens this on GORILLAGEAR's website, with the interview's key behind the #. Studio's own links have it in the path.
const key = location.pathname.includes('/i/') ? '' : location.hash.slice(1).replace(/[^a-z0-9]/gi, '').toUpperCase();
const base = key ? `/i/${key}` : location.pathname.replace(/\/$/, ''), KEPT = `guest ${base}`;
const away = !!key || import.meta.url.includes('/i/'); // from another network
const line = key ? new FarGuest(key) : null;
const asking = (token) => (line ? line.asker(token) : asker(base, token ? { 'X-Guest': token } : {}));
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const $ = (id) => document.getElementById(id);
const brand = '<div class="brand"><span class="j">GORILLAGEAR Studio</span></div>';
let token = localStorage.getItem(KEPT) || '', ask = asking(token);
let about = null, mine = null, call = null, recordings = null, now = {}, making = null, muted = false, ended = false, theirs = null, across = null, rate = 0, ear = null, moved = Date.now(), had = -1;

let shows = '';
const simple = (title, text, more = '') => {
  const html = `${brand}<h1 class="j">${title}</h1><p>${text}</p>${more}`;
  if (html === shows && page.querySelector('h1')?.innerHTML === title) return; // it's said again and again while it waits
  shows = html;
  page.className = '';
  page.innerHTML = html;
};

const SOON = 6000; // finding somebody who is there takes a few seconds
async function open() {
  try { about = await ask('/welcome'); } catch (e) {
    if (e.status === 410) simple('This link has finished.', 'Ask the person who sent it for a new one.');
    else if (line && !line.failed && !(Date.now() - line.reached > SOON && line.reached)) { simple('One moment.', 'Looking for whoever invited you.'); setTimeout(open, 500); }
    else if (line?.reached) { simple('You’re here first.', 'Whoever invited you hasn’t opened their side yet. Keep this page open, and it carries on by itself when they do.', '<p class="m">Been waiting a while? Ask them whether the link is still the right one.</p>'); setTimeout(open, 1000); }
    else { simple('Studio isn’t answering.', `${away ? 'Check your internet connection.' : 'Check that you’re on the same Wi-Fi.'} This page keeps trying.`); setTimeout(open, 3000); }
    return;
  }
  if (about.away) across ||= new Across({ host: false, busy: () => now.phase === 'talking' || now.phase === 'recording', told: () => recordings && sending() });
  document.title = `${about.name} with ${about.host}`;
  if (about.taken) return simple('Someone has joined already.', `This link works for one person. If that was you, open it in the browser you used before. If it wasn’t, tell ${esc(about.host)}.`);
  if (!canRecord()) return simple('This browser can’t record.', 'Open the link in Chrome or Edge, or in Safari on an iPhone, iPad or Mac, kept up to date.');
  if (about.mine) return about.over ? finish() : back();
  if (about.over) return simple('This interview has finished.', `Ask ${esc(about.host)} for a new link.`);
  welcome();
}

// ---- Before the call

const why = (e) => ({ NotAllowedError: 'Your browser isn’t letting this page use the camera and microphone. Allow both in the browser’s settings for this page, then try again.',
  NotFoundError: 'No camera and microphone were found on this device.', NotReadableError: 'Another app is using the camera or microphone. Close it, then try again.' }[e.name] || 'The camera and microphone couldn’t be started. Try again.');

async function camera(headphones) {
  mine?.getTracks().forEach((t) => t.stop());
  const clean = !headphones; // with headphones nothing has to be taken out of the sound
  mine = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: clean, noiseSuppression: false, autoGainControl: false, channelCount: 1 }, video: { facingMode: 'user', width: { ideal: 1920 }, height: { ideal: 1080 }, frameRate: { ideal: 30, max: 30 } } });
  return mine;
}

// A phone in low light gives fewer frames for a brighter picture. It is asked for steady ones, and if it can't, the guest is
// asked for more light. Only before the recording: a change in the middle of one would show.
const LOW = 24;
async function steady() {
  const track = mine?.getVideoTracks()[0];
  if (!track) return;
  const count = async () => { const n = await frames($('me')); if (n) rate = n; return n; };
  const fast = { frameRate: { min: 25, ideal: 30, max: 30 } }, big = { width: { ideal: 1920 }, height: { ideal: 1080 } };
  let n = await count();
  for (const size of [big, { width: { ideal: 1280 }, height: { ideal: 720 } }]) {
    if (!n || n >= LOW || making || track.readyState !== 'live') return;
    try { await track.applyConstraints({ ...size, ...fast }); } catch { continue; } // this camera has no such way
    if (making) return;
    await new Promise((ok) => setTimeout(ok, 700));
    n = await count();
  }
  if (n && n < LOW && !making) await track.applyConstraints({ ...big, frameRate: { ideal: 30, max: 30 } }).catch(() => {}); // the big picture then, as it was
}

// How this end is doing, for the host to see.
async function fare() {
  if (ended || sendingPage || !mine) return;
  const v = mine.getVideoTracks()[0], a = mine.getAudioTracks()[0], size = v?.getSettings() || {};
  if (v && !document.hidden && $('me')) rate = await frames($('me'), 1500) || rate;
  await ask('/health', { json: { camera: v?.readyState === 'live', microphone: a?.readyState === 'live', muted, frames_a_second: Math.round(rate * 10) / 10, width: size.width, height: size.height, loudest_db: Math.round(ear?.peak ?? -100), too_quiet: !muted && !!ear?.quiet, connected: call?.pc?.connectionState === 'connected' } }).catch(() => {});
}

// While the browser asked for the camera the line may have gone. It comes back by itself, if the call screen is open.
async function sure(path, more) {
  for (const end = Date.now() + 20000; ;) {
    try { return await ask(path, more); } catch (e) { if (!e.unsent || Date.now() > end) throw e; }
    await new Promise((ok) => setTimeout(ok, 500));
  }
}

function welcome(problem = '') {
  page.className = '';
  page.innerHTML = `${brand}<h1 class="j">${esc(about.host)} wants to interview you.</h1>
<video class="me" id="me" muted playsinline autoplay hidden></video>
<section class="panel"><h2>You’ll be recorded</h2><p>Your picture and voice are saved on this device, then sent to ${esc(about.host)}.</p><p>${esc(about.host)} also keeps a copy of the call’s sound as it happens.</p><p class="m">Nothing is recorded until ${esc(about.host)} starts. You can stop at any time.</p></section>
<form id="join"><label class="f">Your name<input class="field" id="name" autocomplete="name" maxlength="60" required></label>
<label class="t"><input type="checkbox" id="phones"><span>I’m wearing headphones<br><span class="m" style="font-weight:400">It sounds much better if you do.</span></span></label>
<label class="t"><input type="checkbox" id="agree"><span>I agree to be recorded for “${esc(about.name)}”</span></label>
<p class="wrong" role="alert" id="wrong">${esc(problem)}</p><button class="b p" id="go" disabled>Join</button></form>`;
  const form = $('join'), can = () => { $('go').disabled = !$('agree').checked || !$('name').value.trim(); };
  form.addEventListener('input', can);
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if ($('go').disabled) return;
    $('go').disabled = true;
    $('wrong').textContent = '';
    const name = $('name').value.trim(), headphones = $('phones').checked;
    try { await camera(headphones); } catch (err) { $('wrong').textContent = why(err); can(); return; }
    try {
      ({ token } = await sure('/join', { json: { name, agreed: $('agree').checked, headphones } }));
      localStorage.setItem(KEPT, token);
      localStorage.setItem(`${KEPT} phones`, headphones ? '1' : '');
      about.guest = name;
      ask = asking(token);
      join();
    } catch (err) { $('wrong').textContent = err.said ? err.message : err.unsent ? `${about.host}’s call screen isn’t open. Ask them to open it, then press Join again.` : 'Studio isn’t answering. Try again.'; can(); }
  });
}

// The page was closed, or opened again. Browsers want a press before a page may play sound.
function back(problem = '') {
  simple(`Welcome back, ${esc(about.guest)}.`, `${esc(about.host)} is still there. What you’ve recorded so far is safe on this device, and carries on being sent.`, `<p class="wrong" role="alert">${esc(problem)}</p><button class="b p" id="again">Go back in</button>`);
  record();
  $('again').addEventListener('click', async () => {
    $('again').disabled = true;
    try { await camera(!!localStorage.getItem(`${KEPT} phones`)); join(); } catch (e) { back(why(e)); }
  });
}

// ---- In the call

function record() { recordings ||= new Recordings((path, more) => (across && more?.bytes ? across.send(path, more.bytes) : ask(path, more)), sending, !!across); }

function join() {
  record();
  stayAwake();
  page.className = 'call';
  page.innerHTML = `<div class="top" id="top" role="status"><span id="how"></span><span id="time"></span></div>
<div class="see"><video class="them" id="them" playsinline autoplay></video><p class="say" id="say"></p><video class="small" id="me" muted playsinline autoplay></video></div>
<div class="foot"><div><p style="font-weight:600" id="safe"></p><p class="m" id="sent"></p><p id="dark" hidden>Your picture is a bit jerky, which phones do in low light. Turn a light on, or face a window.</p></div><div class="acts"><button class="b" id="mute" aria-pressed="false">Mute</button><button class="b" id="stop" hidden>Stop my recording</button></div></div>`;
  $('me').srcObject = mine;
  $('mute').addEventListener('click', () => { muted = !muted; mine.getAudioTracks().forEach((t) => { t.enabled = !muted; }); $('mute').textContent = muted ? 'Unmute' : 'Mute'; $('mute').setAttribute('aria-pressed', muted); });
  $('stop').addEventListener('click', async () => { if (!confirm(`Stop recording you? ${about.host} will see that you did.`)) return; halt(); now.stopped = true; draw(); for (;;) { try { await ask('/stop', { json: {} }); return; } catch (e) { if (e.said) return; await new Promise((ok) => setTimeout(ok, 1000)); } } });
  call = new Call({ ask: (...a) => ask(...a), host: false, news: hear, theirs: (s) => { theirs = s; $('them').srcObject = s; $('them').play().catch(() => {}); draw(); }, state: () => draw(), across });
  call.use(mine);
  call.listen();
  setInterval(draw, 1000);
  const sound = new AudioContext();
  ear = new Ear(sound, new MediaStream(mine.getAudioTracks()));
  setInterval(() => ear.hear(), 100);
  steady().then(fare);
  setInterval(fare, 6000);
}

const halt = () => { const m = making; making = null; return m?.stop(); };

function hear(n) {
  if (sendingPage && n.out) { recordings.over = true; call.stop(); sending(); return; } // the call is over, and only the recording was still going
  if (n.lost) { now.lost = true; draw(); return; } // it goes on being recorded: that needs nobody else
  if (n.moved) { halt(); leave(); simple('The call is open in another tab.', 'Carry on there. You can close this one.'); return; }
  if (n.out) {
    halt();
    leave();
    if (now.phase === 'knocking') { localStorage.removeItem(KEPT); simple(`${esc(about.host)} can’t take the call now.`, 'Ask them when to try again, then open the link once more.'); } else simple('This interview has finished.', 'Thank you. You can close this page.');
    return;
  }
  now = { ...n, stopped: n.stopped || now.stopped && n.take === now.take };
  recordings.talk = n.id;
  const want = n.phase === 'recording' && !now.stopped;
  if (making && (!want || making.take !== n.take)) halt();
  if (want && !making) {
    const m = making = { take: n.take, stop: async () => (await m.ready)?.stop() };
    m.ready = recordings.start('guest', n.take, mine).catch(() => { recordings.problem = 'This browser couldn’t start recording. Reload the page and go back in.'; draw(); });
  }
  if (n.phase === 'over') finish(); else draw();
}

function leave() { ended = true; call?.stop(); across?.close(); line?.stop(); mine?.getTracks().forEach((t) => t.stop()); }

const minutes = (s) => (s < 60 ? `${Math.round(s)} seconds` : `${Math.floor(s / 60)} minute${s < 120 ? '' : 's'}`);

function draw() {
  if (ended || !$('how')) return;
  const on = now.phase === 'recording', rec = on && !!making;
  $('top').classList.toggle('on', rec);
  $('how').textContent = rec ? 'You’re being recorded' : now.phase === 'knocking' ? 'Waiting to go in' : 'Not recording';
  $('time').textContent = on ? clock(now.since, call.skew) : '';
  $('stop').hidden = !rec;
  const seen = theirs && call.pc?.connectionState === 'connected';
  $('them').hidden = !seen;
  $('say').hidden = !!seen;
  $('say').textContent = now.lost ? 'The connection has gone. This page keeps trying.' : now.phase === 'knocking' ? `You’re ready. ${about.host} will let you in.` : now.phase && !now.peer ? `Waiting for ${about.host}.` : call.blocked && about.away ? 'Can’t get through from this network yet. Still trying. Another one, such as your phone’s, may work.' : 'Connecting';
  const c = recordings.count(), p = recordings.problem;
  $('safe').textContent = p || (rec && c.some ? '✓ Safe on this device' : now.stopped ? 'You stopped your recording' : '');
  $('safe').className = p ? 'wrong' : rec ? 'ok' : '';
  $('dark').hidden = rec || !rate || rate >= LOW;
  $('sent').textContent = !c.some ? '' : now.lost || recordings.away ? 'It will be sent when the connection is back. Keep this page open.' : `${minutes(c.sentSeconds)} of ${minutes(c.seconds)} sent. Keep this page open.`;
}

// ---- Afterwards

const STUCK = 20000;
let sendingPage = false;
async function finish() {
  if (sendingPage) return;
  sendingPage = true;
  moved = Date.now();
  record();
  const m = halt();
  if (call && across) { await m; ended = true; mine?.getTracks().forEach((t) => t.stop()); } // it goes on listening, to find the way again if it's lost
  else if (call) { await m; leave(); } else { // opened again afterwards: only to learn which interview this is
    const c = call = new Call({ ask: (...a) => ask(...a), host: false, across, theirs: () => {}, news: (n) => { if (n.id) recordings.talk = n.id; if (n.out) { c.stop(); recordings.over = true; sending(); } } });
    c.listen();
  }
  page.className = '';
  page.innerHTML = `${brand}<h1 class="j push">Thank you, ${esc(about.guest)}.</h1><p id="keep">One moment.</p><div class="bar" id="bar" role="progressbar" aria-label="Sent" aria-valuemin="0" aria-valuemax="100"><i style="width:0"></i></div><p id="far" style="font-weight:600"></p>
<section class="panel" id="need"><h2>Need to go?</h2><p>Open the same link again on this device, in the same browser${away ? '' : ' and on the same Wi-Fi'}. It carries on from here.</p></section>
<section class="panel" id="spare" hidden><h2>It isn’t getting through</h2><p>This page keeps trying, so you don’t have to do anything yet. As a backup you can also keep a copy on this device, to send to ${esc(about.host)} yourself.</p><p class="wrong" role="alert" id="wrong"></p><button class="b" id="save">Keep a copy</button></section>`;
  $('save').addEventListener('click', async () => {
    const files = await recordings.files().catch(() => []);
    $('wrong').textContent = files.length ? '' : 'It isn’t all on this device any more.';
    for (const f of files) { const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(f.blob), download: f.name }); a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 600000); await new Promise((ok) => setTimeout(ok, 500)); }
  });
  sending();
}

function sending() {
  if (!$('bar')) { draw(); return; }
  const c = recordings.count(), done = c.some && c.all || recordings.over, part = done ? 100 : c.made ? Math.min(99, Math.floor(100 * c.sent / c.made)) : 0;
  if (across && done) { call?.stop(); across.close(); line?.stop(); }
  $('bar').firstElementChild.style.width = `${part}%`;
  $('bar').setAttribute('aria-valuenow', part);
  if (c.sent !== had) { had = c.sent; moved = Date.now(); }
  $('bar').hidden = $('need').hidden = done || !c.some;
  $('spare').hidden = done || !c.some || Date.now() - moved < STUCK; // it is only for when the sending doesn't work
  $('far').textContent = done || !c.some ? '' : `${part}% sent`;
  $('keep').textContent = done || !c.some && recordings.talk ? `${c.some ? `✓ ${about.host} has your whole recording. There’s nothing for you to save or send. ` : ''}You can close this tab now.` : recordings.refused ? recordings.refused : across && !across.open ? `Waiting for ${about.host}’s call screen, which takes your recording. Keep this page open.` : recordings.away ? 'The connection has gone. Keep this page open, and it carries on when it’s back.' : 'Please keep this page open while the last part is sent.';
}

addEventListener('beforeunload', (e) => { if (making || $('bar') && !$('bar').hidden) e.preventDefault(); });
addEventListener('hashchange', () => location.reload());
if (!key && !location.pathname.includes('/i/')) simple('This link isn’t whole.', 'Copy all of it, or ask the person who sent it to send it again.'); else open();
