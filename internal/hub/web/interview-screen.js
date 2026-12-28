// The call screen: the guest's picture with the questions under it, on Studio's own machine or on the device the host is using. It is the
// host's end of the call, and records the host and a copy of the call's sound. The copy is what the two recordings are lined up by.
import { Across } from './interview-across.js';
import { asker, Call, clock, Ear, stayAwake } from './interview-call.js';
import { canRecord, Recordings } from './interview-record.js';
import { esc } from './page.js';

const $ = (id) => document.getElementById(id);
// On another device than Studio's own it comes by the guest's door, as a browser needs https for the camera. The key is only in this page's address.
const key = location.hash.slice(1), base = key ? '/host' : '/api/interview', ask = asker(base, key ? { 'X-Host': key } : {});
const kept = { get: (k) => localStorage.getItem(`interview ${k}`) || '', set: (k, v) => localStorage.setItem(`interview ${k}`, v) };
let now = {}, mirror = false, mine = null, call = null, recordings = null, sound = null, making = null, stopping = null, picture = null, said = '', done = false, leaving = false;
const ears = {}; // how loud each end is

// In the app on a phone or tablet this page is in Studio's own place, so it has the way back, and buttons for what a clicker does.
const inApp = new URLSearchParams(location.search).get('in') === 'app';
document.body.classList.toggle('in-app', inApp);
// On a prompter's screen on a machine with no desktop there may be nobody to press anything: it begins by itself, and closes when it's over.
const onPrompter = new URLSearchParams(location.search).get('in') === 'prompter', opened = Date.now();
const borrow = () => ask('/microphone', { json: {} }).catch(() => {});
let touched = !onPrompter, begins = 0, closing = 0;
function closeSoon(wait) {
  closing ||= setTimeout(() => {
    if (recordings && (!recordings.count().all || theirsComing())) { closing = 0; return; } // the rest of it is still being sent: drawing asks again
    halt(); release(); window.close();
  }, wait);
}
if (onPrompter) {
  for (const e of ['pointerdown', 'keydown']) addEventListener(e, () => { touched = true; clearInterval(begins); if ($('by')) $('by').textContent = ''; });
  setInterval(borrow, 8000);
  setInterval(async () => { // before the call has begun it hears no news
    if (call) return;
    const s = await ask('').catch(() => null);
    if ((s && !s.interview) || (!touched && Date.now() - opened > 90000)) closeSoon(0); // or it covers the script for nothing
  }, 3000);
}
const leave = inApp ? '<button class="b shut" type="button" data-do="leave">Back to Studio</button>' : '<button class="b shut" type="button" data-do="close">Close</button>';
// Until Ready is pressed the call hasn't begun, so Studio is told in another way that this is open.
const here = () => { if (!$('setup').hidden && !call) ask('/getting-ready', { json: {} }).catch(() => {}); };
setInterval(here, 2000);

// ---- Choosing the camera and microphone

const raw = () => { const clean = !$('phones')?.checked; return { echoCancellation: clean, noiseSuppression: false, autoGainControl: false }; };
const NOTHING = 'none', LIVE = 'live:';
let trying = 0;

async function setup(problem = '') {
  if (!call) { // opened again after the call, for what a guest from away still has to send
    const s = (await ask(key ? '/state' : '').catch(() => null))?.interview;
    if (s?.away && s.phase === 'over' && s.waiting) { receive(); return; }
  }
  if (!window.isSecureContext || !canRecord()) {
    $('setup').hidden = false;
    $('setup').innerHTML = `<form><h1 class="j">Open this on the machine itself.</h1><p>${window.isSecureContext ? `${inApp ? 'It can’t record here. Bring it up to date in its Settings, under General, then try again.' : 'This browser can’t record. Studio needs Chrome, Edge or Chromium for the call.'}` : 'A browser only lets a page use the microphone there. In Studio, press “Open the call screen”.'}</p>${leave}</form>`;
    return;
  }
  $('setup').hidden = false;
  $('setup').innerHTML = `<form><h1 class="j">Your side of the call</h1><p class="m" id="by"></p><video id="see" muted playsinline autoplay></video>
<label class="f">Microphone<select id="mic"></select></label><div class="meter" role="img" aria-label="How loud your microphone is"><i id="loud"></i></div><p id="hush" role="status"></p>
<label class="f">What your guest sees<select id="cam"></select></label><p class="m" id="about"></p>
<label class="t"><input type="checkbox" id="phones"${kept.get('phones') ? ' checked' : ''}><span>I’m wearing headphones or an earpiece<br><span class="m">Or your guest’s voice is in your recording too.</span></span></label>
<p class="wrong" role="alert" id="wrong">${esc(problem)}</p><button class="b p" id="go" disabled>Ready</button>${leave}</form>`;
  here();
  const form = $('setup').firstElementChild;
  form.addEventListener('change', (e) => { if (e.target.id === 'phones') kept.set('phones', e.target.checked ? '1' : ''); if (e.target.id === 'mic') kept.set('mic', e.target.value); if (e.target.id === 'cam') kept.set('cam', e.target.value); choose(); });
  form.addEventListener('submit', (e) => { e.preventDefault(); if (mine) begin(); });
  if (onPrompter) await borrow();
  await choose();
}

// Counts down, for a screen that nobody may be at.
function byItself() {
  if (touched) return;
  let left = 8;
  clearInterval(begins);
  const say = () => { $('by').textContent = `Starts by itself in ${left}`; };
  say();
  begins = setInterval(() => { if (--left > 0) { say(); return; } clearInterval(begins); if (mine) { touched = true; begin(); } }, 1000);
}

async function choose() {
  const turn = ++trying;
  const wrong = (text) => { $('wrong').textContent = text; };
  wrong('');
  $('go').disabled = true;
  release();
  try {
    let stream = await navigator.mediaDevices.getUserMedia({ audio: { ...raw(), ...(kept.get('mic') && { deviceId: { ideal: kept.get('mic') } }) } });
    const [devices, live] = await Promise.all([navigator.mediaDevices.enumerateDevices(), ask('/cameras').catch(() => [])]);
    const cams = devices.filter((d) => d.kind === 'videoinput'), mics = devices.filter((d) => d.kind === 'audioinput');
    const pictures = [...live.map((c) => [LIVE + c.id, `${c.name}, from Multicam`]), ...cams.map((d, i) => [d.deviceId, d.label || `Camera ${i + 1}`]), [NOTHING, 'Nothing, only my voice']];
    const cam = pictures.some(([id]) => id === kept.get('cam')) ? kept.get('cam') : pictures[0][0];
    const fill = (el, list, on) => { el.innerHTML = list.map(([id, name]) => `<option value="${esc(id)}"${id === on ? ' selected' : ''}>${esc(name)}</option>`).join(''); };
    fill($('mic'), mics.map((d, i) => [d.deviceId, d.label || `Microphone ${i + 1}`]), stream.getAudioTracks()[0].getSettings().deviceId);
    fill($('cam'), pictures, cam);
    let show = null;
    if (cam.startsWith(LIVE)) show = await fromMulticam(cam.slice(LIVE.length));
    else if (cam !== NOTHING) show = await navigator.mediaDevices.getUserMedia({ video: { deviceId: { ideal: cam }, width: { ideal: 1920 }, height: { ideal: 1080 }, frameRate: { ideal: 30, max: 30 } } });
    if (turn !== trying) { [stream, show].forEach((s) => s?.getTracks().forEach((t) => t.stop())); return; }
    mine = new MediaStream([...stream.getAudioTracks(), ...(show?.getVideoTracks() || [])]);
    mine.own = !!show && !cam.startsWith(LIVE); // its picture is only recorded here if nothing else does
    $('see').srcObject = show;
    $('see').hidden = !show;
    $('about').textContent = cam.startsWith(LIVE) ? 'That camera records itself, so your picture will be on the camera. Only your voice is recorded here.' : show ? 'Your picture is recorded here too.' : 'Only your voice is recorded here. If you want a picture of yourself, film it with a camera of your own.';
    $('go').disabled = false;
    meter(turn);
    byItself();
  } catch (e) {
    if (turn !== trying) return;
    wrong(e.name === 'NotAllowedError' ? inApp ? 'Studio isn’t allowed to use them. Allow the camera and the microphone for Studio in this device’s Settings.' : 'The browser isn’t letting Studio use them. Press the picture of a camera or a lock in the address bar, or look in the system’s privacy settings.' : e.name === 'NotFoundError' ? 'No microphone was found. Plug one in, then choose it.' : e.said ? e.message : 'That one couldn’t be started. If it’s in Cameras too, choose the one marked “from Multicam”. If not, close any other app that’s using it.');
    if (!$('cam').options.length) { $('cam').innerHTML = `<option value="${NOTHING}">Nothing, only my voice</option>`; }
    setTimeout(() => { if (turn === trying && !$('setup').hidden && !mine) choose(); }, 4000);
  }
}

function release() { mine?.getTracks().forEach((t) => t.stop()); picture?.stop(); mine = picture = null; }

// Multicam's cameras come as one photo after another. They are drawn here, and the drawing is what is sent.
async function fromMulticam(id) {
  const img = new Image(), canvas = document.createElement('canvas');
  await new Promise((ok, no) => { img.onload = ok; img.onerror = () => no(Object.assign(new Error('That camera has no live picture now.'), { said: true })); img.src = `${base}/camera/${encodeURIComponent(id)}${key && `?${new URLSearchParams({ key })}`}`; setTimeout(img.onerror, 8000); });
  const fit = Math.min(1, 1280 / img.naturalWidth);
  Object.assign(canvas, { width: Math.round(img.naturalWidth * fit / 2) * 2, height: Math.round(img.naturalHeight * fit / 2) * 2 });
  const pen = canvas.getContext('2d', { alpha: false });
  const drawing = setInterval(() => { try { pen.drawImage(img, 0, 0, canvas.width, canvas.height); } catch { /* between two cameras */ } }, 33);
  img.hidden = true;
  document.body.append(img); // one that isn't on the page may stop moving
  picture = { stop: () => { clearInterval(drawing); img.src = ''; img.remove(); } };
  return canvas.captureStream(30);
}

const HUSHED = { quiet: 'You sound quiet. Turn your microphone up, or move closer to it.', silent: 'Nothing is coming from your microphone. Check that it’s on.' };
const hushed = (ear) => (ear?.silent ? HUSHED.silent : ear?.quiet ? HUSHED.quiet : '');

function meter(turn) {
  const sound = new AudioContext(), ear = new Ear(sound, new MediaStream(mine.getAudioTracks()));
  const tick = setInterval(() => {
    if (turn !== trying || $('setup').hidden) { clearInterval(tick); sound.close(); return; }
    ear.hear();
    $('loud').style.width = `${ear.part}%`;
    $('hush').textContent = hushed(ear);
  }, 100);
}

// How loud both ends are, all through the call.
setInterval(() => {
  if (!ears.you || !call) return;
  ears.them?.hear();
  ears.you.hear(ears.them?.now);
  const bars = $('ears').querySelectorAll('i');
  for (const [bar, ear] of [[bars[0], ears.you], [bars[1], ears.them]]) { bar.style.width = `${ear?.part || 0}%`; bar.classList.toggle('low', !!ear?.quiet); }
}, 100);
async function fare() {
  if (!mine || !call || done || !now.phase || now.phase === 'over') return;
  const v = mine.getVideoTracks()[0], a = mine.getAudioTracks()[0], size = v?.getSettings() || {};
  await ask('/health', { json: { camera: v?.readyState === 'live', camera_records_itself: !!v && !mine.own, microphone: a?.readyState === 'live', width: size.width, height: size.height, loudest_db: Math.round(ears.you?.peak ?? -100), too_quiet: !!hushed(ears.you), connected: call.pc?.connectionState === 'connected' } }).catch(() => {});
}

// ---- The call

// A guest from away sends their recording straight to this screen, which hands it on to Studio.
const across = new Across({ host: true, take: (path, bytes) => {
  if (!/^\/pieces\/guest-[0-9a-z-]+\/\d+\?/.test(path)) throw Object.assign(new Error('That isn’t a recording.'), { said: true });
  return ask(path.replace('/pieces/', '/passed/'), { bytes });
} });
const theirsComing = () => now.away && now.phase === 'over' && now.waiting > 0;
const howFar = () => { const of = (now.sending || []).filter((p) => p.who === 'guest'), made = of.reduce((n, p) => n + p.made, 0); return made ? ` ${Math.min(99, Math.floor(100 * of.reduce((n, p) => n + p.have, 0) / made))}% so far.` : ''; };

function receive() {
  $('setup').hidden = true;
  recordings ||= new Recordings(ask, draw);
  call = new Call({ ask, host: true, news: hear, theirs: () => {}, across });
  call.listen();
  setInterval(draw, 500);
  stayAwake();
}

function begin() {
  trying++;
  $('setup').hidden = true;
  sound?.close();
  sound = new AudioContext();
  sound.resume();
  sound.copy = sound.createMediaStreamDestination();
  const voice = new MediaStream(mine.getAudioTracks());
  sound.createMediaStreamSource(voice).connect(sound.copy);
  Object.assign(ears, { you: new Ear(sound, voice), them: null });
  recordings ||= new Recordings(ask, draw);
  if (!call) {
    call = new Call({ ask, host: true, news: hear, theirs: guest, state: draw, across });
    call.use(mine);
    call.listen();
    stayAwake();
    setInterval(draw, 500);
    setInterval(look, 2000);
    setInterval(fare, 5000);
    look();
  } else {
    call.use(mine);
    if ($('them').srcObject) guest($('them').srcObject);
  }
  mine.getTracks().forEach((t) => t.addEventListener('ended', () => { said = t.kind === 'audio' ? 'Your microphone has gone. Check its cable.' : 'Your camera has gone. Your voice is still recorded.'; draw(); }));
  awake();
}

function guest(stream) {
  $('them').srcObject = stream;
  $('them').play().catch(() => {});
  if (!stream.getAudioTracks().length) return;
  sound.guest?.disconnect(); // of a call that broke
  sound.guest = sound.createMediaStreamSource(new MediaStream(stream.getAudioTracks()));
  sound.guest.connect(sound.copy);
  ears.them?.close();
  ears.them = new Ear(sound, new MediaStream(stream.getAudioTracks()));
}

async function look() { // what isn't part of the call's own news
  if (done) return;
  const s = await ask(key ? '/state' : '').catch(() => null);
  if (s && mirror !== s.mirror) { mirror = s.mirror; $('glass').classList.toggle('flip', mirror); draw(); }
}

function hear(n) {
  if (n.out || (n.lost && key && now.phase === 'over' && recordings.count().all)) { // the door shuts once everything is in
    done = true;
    call.stop();
    halt();
    release();
    $('bar').hidden = $('glass').hidden = $('setup').hidden = true;
    ended(n.out);
    return;
  }
  if (n.lost) { now.lost = true; draw(); return; }
  if (n.moved) { halt(); release(); $('bar').hidden = true; $('glass').hidden = true; $('setup').hidden = false; $('setup').innerHTML = '<form><h1 class="j">The call is open in another window.</h1><p>Carry on there. You can close this one.</p></form>'; return; }
  now = n;
  if (n.phase === 'over' && !mine) $('setup').hidden = true;
  if (onPrompter && !n.phase) closeSoon(0);
  if (n.id) recordings.talk = n.id;
  const want = n.phase === 'recording';
  if (making && (!want || making.take !== n.take)) halt();
  if (want && !making) start(n.take);
  if (n.phase === 'over' || n.phase === 'invited') $('them').srcObject = null;
  draw();
}

async function start(take) {
  const m = making = { take, all: [], off: false };
  await stopping;
  try {
    const own = mine.own ? mine : new MediaStream(mine.getAudioTracks());
    for (const [who, stream] of [['call', sound.copy.stream], ['host', own]]) {
      const r = await recordings.start(who, take, stream);
      if (m.off) r.stop(); else m.all.push(r);
    }
  } catch { said = 'Your side isn’t being recorded. Stop, then record again.'; draw(); }
}
function halt() {
  if (!making) return;
  making.off = true;
  stopping = Promise.all(making.all.map((r) => r.stop()));
  making = null;
}

const act = (json) => ask('/do', { json }).then(() => { said = ''; }, (e) => { said = e.message; }).then(draw);
const doing = {
  close: () => {
    if (making) {
      if (!confirm('You’re recording. Close anyway? Your side isn’t recorded until you open the call screen again.')) return;
    } else if (now.phase === 'talking' && now.peer) {
      if (!confirm(`Close the call screen? ${now.guest || 'Your guest'} can’t see or hear you until you open it again.`)) return;
    } else if (!saved() && !confirm(`${theirsComing() ? `${now.guest}’s recording is` : 'Your side is'} still being saved. Close anyway? It carries on when you open the call screen again.`)) return;
    leaving = true;
    halt();
    release();
    window.close(); // a browser may not allow it
    setTimeout(() => { if (key && !inApp) { done = true; call?.stop(); $('bar').hidden = $('glass').hidden = $('setup').hidden = true; $('end').hidden = false; $('end').innerHTML = '<section><h1 class="j">All done.</h1><p>You can close this tab.</p></section>'; } else location.assign('/#podcast'); }, 400);
  },
  open: () => ask('/folder', { json: {} }).catch((e) => { said = e.message; draw(); }),
  letin: () => act({ do: 'letin' }), refuse: () => act({ do: 'refuse' }), record: () => act({ do: 'record' }), stop: () => act({ do: 'stop' }),
  end: () => { if (confirm('End the interview? Your guest’s recording carries on being sent.')) act({ do: 'end' }); },
  mirror: async () => { await ask('/settings', { json: { mirror: !mirror } }).catch(() => {}); look(); },
  devices: () => { setup(); },
  full: () => (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => {}),
  leave: () => {
    const left = recordings?.count();
    if (left && !left.all && !confirm('Your side is still being saved. Go back anyway? It carries on when you open the call screen again.')) return;
    if (theirsComing() && !confirm(`${now.guest}’s recording is still coming in. Go back anyway? It stops until you open the call screen again.`)) return;
    if (now.phase === 'talking' && now.peer && !confirm('Go back to Studio? Your guest can’t see or hear you until you open the call screen again.')) return;
    location.assign('/');
  },
  before: () => doing.move(-1), after: () => doing.move(1),
  move: (by) => act({ do: 'question', at: now.at + by }),
};

// ---- After it

const saved = () => !making && (!recordings || recordings.count().all) && !theirsComing();
const names = (list) => (list.length > 1 ? `${list.slice(0, -1).join(', ')} and ${list.at(-1)}` : list[0]);
function ended(out = false) {
  const c = recordings?.count() || { some: false, all: true }, theirs = (now.sending || []).filter((p) => p.who === 'guest' && !p.replaced);
  const made = theirs.reduce((n, p) => n + p.made, 0), here = theirs.reduce((n, p) => n + p.have, 0), name = now.guest || 'Your guest';
  const row = (who, whole, part) => `<div><div class="row"><span>${esc(who)}</span><span>${whole ? '✓ Saved' : `${part}%`}</span></div>${whole ? '' : `<div class="far"><i style="width:${part}%"></i></div>`}</div>`;
  const all = saved() && !now.waiting, took = c.some || theirs.length;
  const html = `<section><h1 class="j">${out && !took ? 'This call screen has stopped working.' : 'That’s a wrap.'}</h1>
<p>${out && !took ? 'Its interview is over. For a new one, open the call screen from Studio again.' : !took ? 'Nothing was recorded.' : all ? 'Everything is saved.' : saved() ? `Your side is saved. ${esc(name)}’s is still being sent to Studio, which carries on if you close this.` : 'Still being saved. Keep this open until it’s done.'}</p>
${took ? `${c.some ? row('Your side', c.all && !making, c.made ? Math.min(99, Math.floor(100 * c.sent / c.made)) : 0) : ''}${theirs.length ? row(`${name}’s own recording`, theirs.every((p) => p.done), made ? Math.min(99, Math.floor(100 * here / made)) : 0) : `<p>Nothing of ${esc(name)}’s own recording has come yet.</p>`}` : ''}
${took && mine && !mine.own ? `<p>Only your voice was recorded here. ${now.filmed?.length ? `Your picture is on ${esc(names(now.filmed))}.` : 'If a camera filmed you, your picture is on it.'}</p>` : ''}
${took && now.folder ? `<p class="m">It’s in your shoots, in “${esc(now.folder)}”.</p>` : ''}<p class="wrong" role="alert">${esc(said)}</p>
<div class="acts"><button class="b${saved() ? ' p' : ''}" type="button" data-do="close">Close</button>${took && !key && !inApp ? '<button class="b" type="button" data-do="open">Open the recording</button>' : ''}</div></section>`;
  $('end').hidden = false;
  if (html !== $('end').was) { const on = document.activeElement?.dataset?.do; $('end').was = html; $('end').innerHTML = html; if (on) $('end').querySelector(`[data-do=${on}]`)?.focus(); }
}

function draw() {
  if (!call || done) return;
  const wrap = now.phase === 'over' && !onPrompter;
  $('bar').hidden = $('glass').hidden = wrap;
  $('end').hidden = !wrap;
  if (wrap) { $('alert').hidden = true; ended(); return; }
  if (onPrompter && now.phase === 'over' && !making && recordings.count().all && !theirsComing()) closeSoon(5000);
  const q = now.questions || [], live = $('them').srcObject && call.pc?.connectionState === 'connected', rec = now.phase === 'recording', name = now.guest || 'Your guest';
  $('them').style.visibility = live ? '' : 'hidden';
  $('say').hidden = !!live;
  const connecting = call.blocked && now.away ? `Can’t get through to ${name} yet. Still trying.${call.relayed ? '' : ' Turning on the relay, under Guests from anywhere, gets past most networks.'}` : 'Connecting';
  $('say').textContent = now.lost ? 'Studio isn’t answering' : { knocking: `${name} is here`, talking: now.peer ? connecting : `Waiting for ${name}`, recording: now.peer ? connecting : `${name} has dropped out. Waiting for them.`, over: theirsComing() ? `Keep this open. ${name}’s recording is still coming in.${howFar()}` : 'That’s a wrap' }[now.phase] || (now.phase ? 'Waiting for your guest' : 'Invite someone from Studio');
  const talk = now.phase && now.phase !== 'over';
  $('note').textContent = talk ? now.message || '' : '';
  $('now').textContent = talk ? q[now.at] || '' : '';
  $('next').textContent = talk && q[now.at + 1] ? `Next: ${q[now.at + 1]}` : '';
  $('time').hidden = !rec;
  $('ears').hidden = onPrompter || !talk || !live;
  $('time').lastElementChild.textContent = rec ? clock(now.since, call.skew) : '';
  const warn = recordings?.problem || said || (rec && now.stopped ? `${name} stopped their own recording. You still have the call’s sound.` : '') || (talk && live ? hushed(ears.you) : '');
  $('alert').hidden = !warn;
  $('alert').textContent = warn;
  const b = (what, text, more = '') => `<button class="b" data-do="${what}"${more}>${text}</button>`, main = (what, text, c = 'p') => `<button class="b ${c}" data-do="${what}">${text}</button>`;
  const html = (now.phase === 'knocking' ? main('letin', 'Let them in') + b('refuse', 'Not now') : now.phase === 'talking' ? main('record', 'Record', 'r') + b('end', 'End') : rec ? main('stop', 'Stop recording') : '')
    + (rec ? '' : b('mirror', 'Mirror', ` aria-pressed="${mirror}"`) + (now.phase === 'over' ? '' : b('devices', 'Camera and mic'))) + (!inApp ? b('full', 'Full screen') + b('close', 'Close') : (talk && now.at > 0 ? b('before', 'Previous question') : '') + (talk && q[now.at + 1] ? b('after', 'Next question') : '') + (rec ? '' : b('leave', 'Back to Studio')));
  if (html !== $('bar').was) { $('bar').was = html; $('bar').innerHTML = html; if (now.phase === 'knocking') awake(); }
}

// The buttons go away by themselves, and come back with the mouse or a touch.
let rest;
function awake() { $('bar').classList.remove('away'); document.body.style.cursor = ''; clearTimeout(rest); rest = setTimeout(() => { if (onPrompter || now.phase === 'talking' || now.phase === 'recording') { $('bar').classList.add('away'); document.body.style.cursor = 'none'; } }, 4000); }
// The questions are never under the buttons, whether they show or not: the picture gives up the room.
new ResizeObserver(() => document.body.style.setProperty('--bar', onPrompter || !$('bar').offsetHeight ? '0px' : `${$('bar').offsetHeight + 34}px`)).observe($('bar'));
for (const e of ['mousemove', 'touchstart', 'focusin']) addEventListener(e, awake);
$('setup').addEventListener('click', (e) => { const b = e.target.closest('[data-do]'); if (b) doing[b.dataset.do](); });
$('bar').addEventListener('click', (e) => { const b = e.target.closest('[data-do]'); if (b) { doing[b.dataset.do](); b.blur(); } });
$('end').addEventListener('click', (e) => { const b = e.target.closest('[data-do]'); if (b) doing[b.dataset.do](); });
addEventListener('keydown', (e) => { if (e.key === 'Escape' && !e.repeat && !document.fullscreenElement) { e.preventDefault(); if (inApp) doing.leave(); else if (!leaving) doing.close(); } });
// A clicker or a pedal goes through the questions.
addEventListener('keydown', (e) => {
  if (!$('setup').hidden || !$('end').hidden || e.target.closest?.('button')) return;
  if (['ArrowRight', 'ArrowDown', 'PageDown', ' '].includes(e.key)) doing.move(1); else if (['ArrowLeft', 'ArrowUp', 'PageUp'].includes(e.key)) doing.move(-1); else return;
  e.preventDefault();
});
addEventListener('beforeunload', (e) => { if (!leaving && (making || theirsComing())) e.preventDefault(); });
if (!key) fetch('/api/state').then((r) => r.json()).then((s) => { if (s.theme) document.body.dataset.ggTheme = s.theme; }).catch(() => {});
setup();
