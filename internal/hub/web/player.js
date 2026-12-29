// Playing a recording: a slim player at the foot of the list, or a larger one on its part's own page. The clips are shown
// where the page can play them, and otherwise the prompter plays the sound and its waveform is shown. Never both.
import { icon } from './art.js';
import { esc } from './page.js';

const FILM = 'pj-film', BAR = 'pj-heard'; // one of each on a page, so the picture carries on while the page is drawn again
const time = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, '0')}`;
const clipsOf = (h) => h.films[h.cam].clips;
const how = (h) => `${h.of ? (100 * Math.min(h.at / h.of, 1)).toFixed(2) : 0}%`;
const says = (h) => (h.of ? `${time(h.at)} / ${time(h.of)}` : time(h.at));

/** The round button that plays a recording, or pauses it while it plays. In a line that is a button itself it is only drawn. */
export function playPress(r, name, ui, tag = 'button') {
  const on = ui.heard?.rec === r.id && ui.heard.on, drawn = on ? icon.pause : icon.play;
  return tag === 'button' ? `<button class="pj-pl" data-do="pjplay" data-rec="${esc(r.id)}" data-name="${esc(r.name)}" aria-label="${on ? 'Pause' : 'Play'} ${esc(name)}">${drawn}</button>` : `<span class="pj-pl" aria-hidden="true">${drawn}</span>`;
}

function picture(h, big) {
  const src = `/api/recordings/${encodeURIComponent(h.rec)}/films/${h.films[h.cam].n}/${h.clip}`;
  const cams = h.films.length > 1 ? h.films.map((f, i) => `<button class="b" data-do="pjcam" data-n="${i}" aria-pressed="${i === h.cam}">${esc(f.camera)}</button>`).join('') : '';
  return `<span class="pj-screen${big ? ' big' : ''}"><video id="${FILM}" src="${esc(src)}" playsinline preload="metadata" aria-label="${esc(h.name)}"></video>${big ? `<span class="pj-cams">${cams}${h.clip + 1 < clipsOf(h).length ? '<button class="b" data-do="pjnext">Next clip</button>' : ''}<button class="b" data-do="pjfull">Full screen</button></span>` : '<button class="pj-grow" data-do="pjbig" aria-label="Bigger picture"></button>'}</span>`;
}

function wave(h) {
  const drag = `<input type="range" min="0" max="${h.of || 1}" step="0.1" value="${h.at}" data-pj="at" aria-label="Where in ${esc(h.name)}">`;
  if (h.films) return `<span class="pj-wave thin">${drag}</span>`;
  const w = h.shape.map((v, i) => `<rect x="${i * 4}" y="${50 - Math.max(3, v / 2)}" width="2.6" height="${Math.max(6, v)}" rx="1"/>`).join(''), box = `viewBox="0 0 ${h.shape.length * 4} 100" preserveAspectRatio="none" aria-hidden="true"`;
  return `<span class="pj-wave"><svg ${box}>${w}</svg><svg class="done" ${box}>${w}</svg>${drag}</span>`;
}

const pause = (h) => `<button class="pj-pl" data-do="pjpause" aria-label="${h.on ? 'Pause' : 'Carry on with'} ${esc(h.name)}">${h.on ? icon.pause : icon.play}</button>`;
const clipSays = (h) => (h.films && clipsOf(h).length > 1 ? `Clip ${h.clip + 1} of ${clipsOf(h).length}` : '');

/** The slim player, over the foot of the list so nothing in it moves. */
export function player(data, ui) {
  const h = ui.heard;
  if (!h) return '';
  const of = data.projects.flatMap((p) => p.parts.filter((x) => x.recordings.some((r) => r.id === h.rec)).map((x) => [p.name, x.name]))[0];
  const under = [of?.[0], clipSays(h)].filter(Boolean).join(', ');
  return `<section class="pj-heard" id="${BAR}" aria-label="Playing" style="--at:${how(h)}">${pause(h)}${h.films ? picture(h, !!ui.big) : ''}<span class="pj-what"><strong>${esc(of ? of[1] : h.name)}</strong>${under ? `<span class="m">${esc(under)}</span>` : ''}</span>${wave(h)}<span class="m" id="pj-time">${says(h)}</span>${h.films ? `<button class="b pj-bigger" data-do="pjbig" aria-pressed="${!!ui.big}">${ui.big ? 'Smaller' : 'Bigger'}</button>` : ''}<button class="ic" data-do="pjhush" aria-label="Stop ${esc(h.name)}">${icon.shut}</button></section>`;
}

/** The larger one, for a part's own page: what is playing of the part, or else its newest recording, ready to play. */
export function closeUp(newest, part, data, ui) {
  const h = part.recordings.some((r) => r.id === ui.heard?.rec) ? ui.heard : null;
  if (!h) return `<section class="panel pj-close"><div class="pj-ctl">${playPress(newest, newest.name, ui)}<span class="pj-what"><strong>${esc(newest.name)}</strong><span class="m">Press play to hear it</span></span></div></section>`;
  const under = clipSays(h);
  return `<section class="panel pj-close" id="${BAR}" aria-label="Playing" style="--at:${how(h)}">${h.films ? picture(h, true) : ''}<div class="pj-ctl">${pause(h)}${part.recordings.length > 1 || under ? `<span class="pj-what"><strong>${esc(h.name)}</strong>${under ? `<span class="m">${under}</span>` : ''}</span>` : ''}${wave(h)}<span class="m" id="pj-time">${says(h)}</span></div></section>`;
}

/** What the player's buttons do. */
export function screens({ ui, call, show, say, el }) {
  let turn = 0; // counts what was asked for, so an answer that comes late is left alone
  const cannot = new Set(); // recordings whose clips this page couldn't play
  const film = () => document.getElementById(FILM);
  const hush = () => call('/api/play/stop', {}).catch((e) => say(e.message));

  // The line moves without the page being drawn again
  function moved(h) {
    const bar = document.getElementById(BAR);
    if (!bar) return;
    bar.style.setProperty('--at', how(h));
    const drag = bar.querySelector('.pj-wave input');
    if (drag && !h.dragging) drag.value = h.at;
    document.getElementById('pj-time').textContent = says(h);
  }

  // What the prompter is playing, looked at while it plays
  async function follow(mine) {
    while (ui.heard?.on && mine === turn) {
      await new Promise((r) => setTimeout(r, 400));
      const h = ui.heard;
      if (!h || mine !== turn) return;
      let now;
      try { now = await call('/api/play'); } catch { now = { playing: false }; }
      if (h !== ui.heard || mine !== turn) return;
      if (!now.playing) { ui.heard = null; show(); return; }
      if (h.dragging) continue;
      h.at = Math.min(now.at, h.of);
      moved(h);
    }
  }
  async function listen(rec, name, at) {
    const mine = ++turn;
    film()?.pause();
    await call(`/api/recordings/${encodeURIComponent(rec)}/play`, at ? { at } : {});
    let now = {};
    try { now = await call('/api/play?shape=1'); } catch { /* a prompter from before it could say */ }
    if (mine !== turn) return;
    // One that can't show it still plays it
    if (!now.shape?.length || !now.of) { ui.heard = null; show(); say(`Playing ${name}`, hush, 'Stop'); return; }
    ui.heard = { rec, name, at: now.at, of: now.of, shape: now.shape, on: true };
    show();
    follow(mine);
  }

  function roll() {
    const h = ui.heard, v = film();
    if (!v || !h?.films) return;
    v.play().catch((e) => { if (e.name === 'NotAllowedError' && ui.heard === h) { h.on = false; show(); } });
  }
  function goTo(h, change) {
    Object.assign(h, change);
    show();
    moved(h);
    if (h.on) roll();
  }

  async function open(rec, name, on) {
    const mine = ++turn, was = ui.heard;
    if (was?.on && !was.films) await hush();
    let films = [];
    if (!cannot.has(rec)) try { films = (await call(`/api/recordings/${encodeURIComponent(rec)}/films`)).films?.map((f, n) => ({ ...f, n })) || []; } catch { /* its sound may still play */ }
    if (mine !== turn) return;
    if (films.length) { goTo(ui.heard = { rec, name, films, cam: 0, clip: 0, at: 0, of: 0 }, { on }); return; }
    if (on) await listen(rec, name, 0);
  }

  // Clips this page can't play: another camera's, or else the sound
  function lost(h) {
    h.films = h.films.filter((_, i) => i !== h.cam);
    if (h.films.length) { goTo(h, { cam: 0, clip: 0, at: 0, of: 0 }); return; }
    cannot.add(h.rec);
    ui.heard = null;
    show();
    if (h.on) listen(h.rec, h.name, 0).catch((e) => say(e.message));
  }

  const heard = {
    loadedmetadata(v, h) {
      if (!v.videoWidth) { lost(h); return; }
      h.of = Number.isFinite(v.duration) ? v.duration : 0;
      if (h.at) v.currentTime = h.at;
      show();
      moved(h);
      if (h.on && v.paused) roll();
    },
    timeupdate(v, h) { if (!h.dragging && v.readyState) { h.at = v.currentTime; moved(h); } },
    play(v, h) { if (!h.on) { h.on = true; show(); } },
    pause(v, h) { if (h.on && !v.ended) { h.on = false; show(); } },
    ended(v, h) {
      if (h.clip + 1 < clipsOf(h).length) goTo(h, { clip: h.clip + 1, at: 0, of: 0 });
      else { v.currentTime = 0; goTo(h, { on: false, at: 0 }); }
    },
    error(v, h) { lost(h); },
  };
  // These don't bubble, so they are caught on their way down
  for (const [type, act] of Object.entries(heard)) el.addEventListener(type, (e) => { if (e.target.id === FILM && ui.heard?.films) act(e.target, ui.heard); }, true);

  const stop = () => { const h = ui.heard; turn++; ui.heard = null; return h?.on && !h.films ? hush() : undefined; };
  const does = {
    pjplay: async (d) => {
      if (ui.heard?.rec === d.rec) return does.pjpause();
      try { await open(d.rec, d.name, true); } catch (e) { ui.heard = null; show(); say(e.message); }
    },
    pjpause: async () => {
      const h = ui.heard;
      if (!h) return;
      try {
        if (h.films) { if (h.on) film()?.pause(); else goTo(h, { on: true }); return; }
        if (!h.on) { await listen(h.rec, h.name, h.at); return; }
        turn++;
        h.on = false;
        show();
        await call('/api/play/stop', {});
      } catch (e) { say(e.message); }
    },
    pjhush: () => { const stopped = stop(); show(); return stopped; },
    pjbig: () => { ui.big = !ui.big; show(); },
    pjcam: (d) => { const h = ui.heard; if (h?.films?.[d.n] && Number(d.n) !== h.cam) { const cam = Number(d.n), clip = Math.min(h.clip, h.films[cam].clips.length - 1); goTo(h, { cam, clip, at: clip === h.clip ? h.at : 0 }); } },
    pjnext: () => { const h = ui.heard; if (h?.films && h.clip + 1 < clipsOf(h).length) goTo(h, { clip: h.clip + 1, at: 0, of: 0 }); },
    pjfull: () => { const v = film(); return v?.requestFullscreen ? v.requestFullscreen().catch((e) => say(e.message)) : v?.webkitEnterFullscreen?.(); },
  };
  return {
    does,
    /** Going somewhere else: what was playing stops. */
    leave() { stop(); },
    /** A part's page: its picture is there before anybody presses play. */
    ready: (r) => open(r.id, r.name, false).catch(() => {}),
    /** The line is being dragged: a picture goes along with it, and a sound follows once it is let go. */
    sliding(at) { const h = ui.heard; if (!h) return; Object.assign(h, { dragging: true, at }); if (h.films && film()) film().currentTime = at; moved(h); },
    to(at) {
      const h = ui.heard;
      if (!h) return;
      Object.assign(h, { dragging: false, at });
      if (h.films) { if (film()) film().currentTime = at; moved(h); } else if (h.on) listen(h.rec, h.name, at).catch((e) => { ui.heard = null; say(e.message); }); else show();
    },
  };
}
