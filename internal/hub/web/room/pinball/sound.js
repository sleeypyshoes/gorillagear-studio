// Gorilla Box Pinball sound: a few CC0 recordings, everything else (blips and the tune) is made here in code.
const FILES = { latch: 'metal-latch', joke: 'bah-dum-tss', over: 'sad-horn-wah-wah', won: 'success-fanfare', drain: 'slide-whistle-down' };
const hz = n => 440 * 2 ** ((n - 69) / 12);
// The tune, written for GORILLAGEAR's games. Sixteen steps a bar, four bars, 0 = rest, numbers are MIDI notes.
const LEAD = [
  69, 0, 72, 0, 0, 74, 0, 72, 69, 0, 67, 0, 69, 0, 0, 0,
  69, 0, 72, 0, 0, 76, 0, 74, 72, 0, 74, 0, 72, 69, 0, 0,
  65, 0, 69, 0, 0, 72, 0, 69, 65, 0, 69, 0, 72, 0, 74, 0,
  76, 0, 74, 0, 71, 0, 67, 0, 68, 0, 71, 0, 74, 0, 76, 0,
];
const BASS = [
  45, 0, 0, 45, 0, 0, 52, 0, 45, 0, 0, 43, 0, 0, 45, 0,
  45, 0, 0, 45, 0, 0, 52, 0, 45, 0, 0, 48, 0, 0, 50, 0,
  41, 0, 0, 41, 0, 0, 48, 0, 41, 0, 0, 41, 0, 0, 48, 0,
  43, 0, 0, 43, 0, 0, 50, 0, 40, 0, 0, 40, 0, 44, 47, 0,
];
const DRUM = 'k.h.s.hkk.h.s.hh';
const SCALE = [0, 2, 4, 7, 9, 12, 14, 16, 19, 21, 24];

export function makeSound(base = '', tune = null) { // tune: a music file under base, or null for the tune written in code
  let ctx, out, tunes, noise, timer = 0, step = 0, next = 0, bpm = 112, playing = false, muted = false;
  const files = {}, last = {};
  // A music file can be named by the page; with none, the 8-bit tune written below plays.
  // If the file is missing or won't play, the tune written in code below plays instead.
  let track = null;
  if (tune && globalThis.Audio) { try { track = new Audio(base + tune); track.loop = true; track.volume = .45; track.preload = 'auto'; track.addEventListener('error', () => { track = null; if (playing) { playing = false; music(true); } }); } catch { track = null; } }
  function start() { // browsers only allow sound after a press
    if (ctx) { if (ctx.state === 'suspended') ctx.resume().catch(() => {}); return; }
    const AC = globalThis.AudioContext || globalThis.webkitAudioContext; if (!AC) return;
    ctx = new AC(); out = ctx.createGain(); out.gain.value = muted ? 0 : .8;
    const squash = ctx.createDynamicsCompressor(); out.connect(squash); squash.connect(ctx.destination);
    tunes = ctx.createGain(); tunes.gain.value = .42; tunes.connect(out);
    noise = ctx.createBuffer(1, ctx.sampleRate / 2, ctx.sampleRate); const d = noise.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
    for (const [k, f] of Object.entries(FILES)) fetch(`${base}sounds/${f}.mp3`).then(r => r.arrayBuffer()).then(b => ctx.decodeAudioData(b)).then(b => { files[k] = b; }).catch(() => {});
    if (playing) { playing = false; music(true); }
  }
  function tone(note, at, len, { type = 'square', vol = .12, to = 0, dest = out } = {}) {
    const o = ctx.createOscillator(), g = ctx.createGain(); o.type = type; o.frequency.setValueAtTime(hz(note), at);
    if (to) o.frequency.exponentialRampToValueAtTime(hz(to), at + len);
    g.gain.setValueAtTime(0, at); g.gain.linearRampToValueAtTime(vol, at + .004); g.gain.exponentialRampToValueAtTime(.0008, at + len);
    o.connect(g); g.connect(dest); o.start(at); o.stop(at + len + .02);
  }
  function hiss(at, len, vol, freq, dest = out) {
    const s = ctx.createBufferSource(), f = ctx.createBiquadFilter(), g = ctx.createGain(); s.buffer = noise; f.type = 'bandpass'; f.frequency.value = freq;
    g.gain.setValueAtTime(vol, at); g.gain.exponentialRampToValueAtTime(.0008, at + len); s.connect(f); f.connect(g); g.connect(dest); s.start(at, Math.random() * .2, len);
  }
  function file(k, vol, rate = 1) { if (!files[k]) return false; const s = ctx.createBufferSource(), g = ctx.createGain(); s.buffer = files[k]; s.playbackRate.value = rate; g.gain.value = vol; s.connect(g); g.connect(out); s.start(); return true; }
  const run = (notes, gap, len, o) => { const t = ctx.currentTime; notes.forEach((n, i) => tone(n, t + i * gap, len, o)); };

  function tick() {
    const wait = 60 / bpm / 4;
    if (next < ctx.currentTime - .3) next = ctx.currentTime + .05; // the tab was asleep
    while (next < ctx.currentTime + .15) {
      const i = step % 64, t = next, verse = Math.floor(step / 64) % 4;
      if (BASS[i]) tone(BASS[i], t, wait * 2.1, { type: 'triangle', vol: .42, dest: tunes });
      if (LEAD[i] && verse !== 2) tone(LEAD[i] + 12, t, .2, { vol: .075, dest: tunes });
      if (verse === 2 && i % 2 === 0) tone(BASS[i - i % 16] + 24 + [0, 7, 12, 7, 16, 12, 7, 12][i % 16 >> 1], t, .1, { vol: .06, dest: tunes });
      if (verse === 3 && LEAD[i]) tone(LEAD[i] + 19, t + wait / 2, .1, { vol: .035, dest: tunes });
      const d = DRUM[i % 16];
      if (d === 'k') tone(46, t, .13, { type: 'sine', vol: .5, to: 28, dest: tunes }); else if (d === 's') hiss(t, .1, .22, 1900, tunes); else if (d === 'h') hiss(t, .035, .09, 8000, tunes);
      step++; next += wait;
    }
  }
  function music(on, speed) {
    if (speed) bpm = speed; if (track) { track.playbackRate = Math.min(1.25, bpm / 112); track.muted = muted; } if (on === playing) return; playing = on; if (!ctx) return;
    if (track) { if (on) track.play().catch(() => {}); else track.pause(); return; }
    clearInterval(timer); if (on) { step = 0; next = ctx.currentTime + .08; timer = setInterval(tick, 40); }
  }

  const now = () => ctx.currentTime;
  const PLAY = {
    flip() { tone(38, now(), .05, { vol: .2, to: 30 }); hiss(now(), .03, .16, 2600); },
    bump(n = 0) { tone(72 + n * 4, now(), .09, { vol: .13, to: 60 + n * 4 }); tone(48, now(), .08, { type: 'sine', vol: .3, to: 36 }); },
    sling() { tone(81, now(), .06, { vol: .1, to: 69 }); hiss(now(), .04, .14, 4200); },
    wall() { hiss(now(), .025, .07, 1500); },
    target(n = 0) { run([76 + n, 83 + n], .05, .09, { vol: .12 }); },
    bank() { run([72, 76, 79, 84, 88], .06, .16, { vol: .12 }); },
    knock(n = 1) { tone(50 + n * 3, now(), .08, { type: 'triangle', vol: .5, to: 40 }); tone(50 + n * 3, now() + .11, .08, { type: 'triangle', vol: .4, to: 40 }); },
    latch() { file('latch', .8); run([60, 67, 72], .07, .14, { vol: .1 }); },
    slam() { tone(40, now(), .25, { type: 'sine', vol: .7, to: 22 }); hiss(now(), .18, .4, 500); },
    lock() { run([67, 72, 76, 79, 84, 79, 84], .07, .15, { vol: .12 }); },
    jackpot() { run([84, 88, 91, 96, 91, 96, 100, 103], .055, .14, { vol: .13 }); },
    won() { file('won', .5) || PLAY.jackpot(); },
    launch() { tone(45, now(), .3, { vol: .12, to: 81 }); hiss(now(), .2, .12, 3000); },
    lane(n = 0) { tone(72 + SCALE[n % 4 + 2], now(), .1, { type: 'triangle', vol: .3 }); },
    spin() { tone(88, now(), .035, { vol: .07 }); },
    orbit(n = 1) { run([0, 4, 7, 12].map(d => 67 + d + Math.min(8, n) * 2), .045, .14, { vol: .12 }); },
    drain() { file('drain', .6) || tone(72, now(), .7, { vol: .15, to: 36 }); },
    over() { file('over', .6); },
    go() { run([57, 64, 69, 76, 81], .07, .16, { vol: .12 }); },
    gorilla() { tone(43, now(), .16, { type: 'sawtooth', vol: .22, to: 31 }); hiss(now(), .1, .2, 300); },
    rage() { run([45, 45, 52, 57, 64, 69], .08, .2, { type: 'sawtooth', vol: .14 }); },
    joke() { file('joke', .55) || PLAY.bank(); },
    squeak() { tone(96, now(), .07, { vol: .07, to: 103 }); tone(98, now() + .1, .07, { vol: .07, to: 105 }); },
    buzz() { tone(54, now(), .5, { type: 'sawtooth', vol: .06, to: 57 }); tone(54.3, now(), .5, { type: 'sawtooth', vol: .06, to: 57.4 }); },
    zap() { tone(93, now(), .3, { type: 'sawtooth', vol: .12, to: 45 }); hiss(now(), .25, .2, 2500); },
    snail() { tone(52, now(), .25, { type: 'triangle', vol: .4, to: 64 }); tone(64, now() + .2, .2, { type: 'triangle', vol: .3, to: 50 }); },
    banana() { run([67, 71, 74, 79, 83], .05, .14, { type: 'triangle', vol: .3 }); },
    nudge() { tone(36, now(), .12, { type: 'sine', vol: .6, to: 26 }); },
    tilt() { run([52, 51, 50, 49, 48, 40], .11, .22, { type: 'sawtooth', vol: .14 }); },
  };
  const GAP = { wall: .07, bump: .03, spin: .03, sling: .05, flip: .03 };
  return {
    start, music,
    play(k, n) { if (!ctx || muted || !PLAY[k]) return; const t = ctx.currentTime; if (t - (last[k] || -1) < (GAP[k] || 0)) return; last[k] = t; PLAY[k](n); },
    mute(on = !muted) { muted = on; if (track) track.muted = on; if (ctx) out.gain.value = on ? 0 : .8; return muted; },
    get muted() { return muted; },
    sleep(on) { if (track) { if (on) track.pause(); else if (playing) track.play().catch(() => {}); } if (ctx) (on ? ctx.suspend() : ctx.resume()).catch(() => {}); },
  };
}
