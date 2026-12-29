// The Podcast page. It starts with who's taking part: everyone in the room, each with a microphone of their own or sharing one, or a guest by a
// link (interview.js). For a room, PiPrompter records the sound and says who is talking, and Multicam films (internal/hub/podcast.go).
import { px } from './art.js';
import { button, dot, interviewDrawn, interviewPage, minutes, switchRow, title } from './interview.js';
import { esc, visit } from './page.js';

const MOST = 8;
let now = null; // what /api/podcast/now said last
let devices = null; // what microphones there are, null until they were asked for
let tick = 0; // goes up with each look, so that a camera's still is fetched afresh

const length = (s) => minutes(0, s * 1000);
const names = (people) => people.map((p) => p.name).join(', ').replace(/, ([^,]*)$/, ' and $1');
const sharing = (people, p) => people.filter((other) => other !== p && other.channel === p.channel);
/** What a person's fields are called by: their input, with a number after it for everyone but the first who shares it. */
const key = (people, i) => { const n = people.slice(0, i).filter((p) => p.channel === people[i].channel).length; return people[i].channel + (n ? `-${n + 1}` : ''); };
const cameraName = (data, id) => data.cameras.find((c) => c.id === id)?.name;

export function podcastPage({ data, interview, ui, here }) {
  if (!data || !interview) return '';
  const wrong = data.error || interview.error;
  if (wrong) return title('Podcast') + `<p>${esc(wrong)}</p>`;
  const talk = interview.interview, s = data.show;
  // One was made elsewhere, by Claude or on a phone: its link is what this page is for now.
  if ('talk' in ui && talk && talk.id !== ui.talk && talk.phase === 'invited') { ui.who = ''; ui.meet = false; }
  ui.talk = talk?.id;
  if (ui.who === 'link') return interviewPage({ data: interview, ui, here });
  if (s.phase === 'recording') return during(data, ui);
  if (ui.who) return who(data, interview, ui);
  if (talk && (talk.phase !== 'over' || !s.phase)) return interviewPage({ data: interview, ui, here });
  if (s.phase === 'ready') return ui.podGo ? during(data, ui) : setUp(data, ui, here);
  return s.phase === 'over' ? after(data, here) : who(data, interview, ui);
}

// ---- Who's taking part

function who(data, interview, ui) {
  const card = (what, picture, name, under) => `<button class="who panel" data-do="${what}"><span class="who-pic">${picture}</span><span class="whot">${name}</span><span class="m">${under}</span></button>`;
  const last = data.show.setup, talk = interview.interview;
  const back = data.show.phase || talk ? button('podback', `Back to ${esc(data.show.phase ? last.name || 'the last one' : talk.name)}`, 'q') : '';
  const near = ui.podNear ??= !!last.device; // where they were last time
  const again = near && last.device && last.people?.length ? `<section class="panel again"><div><p style="font-weight:600">Same as last time</p><p class="m">${esc(names(last.people))} in the room${last.chapters ? ', with chapters' : ''}${last.music && data.music ? ' and your music' : ''}.</p></div>${button('podagain', 'Set it up again')}</section>` : '';
  const at = (on, text) => `<button data-do="podnear" data-near="${on ? '1' : ''}" aria-pressed="${on === near}">${text}</button>`;
  return `<div class="titled">${px('interview', 4)}${title('Podcast', 'For podcasts, interviews and any other talk. Where is everyone?')}</div>
<div class="wheres" role="group" aria-label="Where everyone is">${at(false, 'Online')}${at(true, 'Same Wi-Fi')}</div>
<div class="whos">${near ? `${card('podroom', px('interview', 4) + px('interview', 4), 'All in this room', 'A mic each, so Studio can film whoever’s talking. You can share one too.')}
${card('podlink', px('interview', 4) + px('tablet', 4), 'A guest on this Wi-Fi', 'They join from another device here. Nothing goes over the internet.')}`
    : card('podlink', px('interview', 4) + px('laptop', 4), 'A guest by link', 'They open it on their own phone or computer, on any network. Each of you is recorded on your own device.')}</div>${again}${back ? `<div>${back}</div>` : ''}`;
}

// ---- Setting a room up

const picker = (id, label, list, on) => `<label class="pk" for="${id}"><span class="m">${label}</span><select class="field" id="${id}" data-pod>${list.map(([value, name]) => `<option value="${esc(value)}"${String(value) === String(on) ? ' selected' : ''}>${esc(name)}</option>`).join('')}</select></label>`;
const still = (id) => (id ? `<img class="shot" src="/api/podcast/still/${encodeURIComponent(id)}?n=${tick}" alt="">` : `<span class="shot none">${px('cameras')}</span>`);
const cameras = (data, on) => [['', 'No camera'], ...data.cameras.map((c) => [c.id, c.name]), ...(on && !cameraName(data, on) ? [[on, 'Not connected']] : [])];

const freeInput = (people, inputs) => Array.from({ length: inputs }, (_, i) => i + 1).find((c) => !people.some((p) => p.channel === c));

const heard = (i) => now?.room?.people?.[i];
function level(p, name) {
  const part = p?.level == null ? 0 : Math.max(0, Math.min(100, Math.round((p.level + 60) / 0.6)));
  return `<div class="lv${p?.too_loud ? ' hot' : ''}" role="img" aria-label="${esc(name)}’s sound level"><i style="width:${part}%"></i></div>`;
}

/** For one more person when every input has somebody: what each way of doing it gives. */
function ways(people, inputs, here) {
  const way = (does, label, name, under) => `<div class="iv-row"><div><p style="font-weight:600">${name}</p><p class="m">${under}</p></div>${does ? button(does, label) : ''}</div>`;
  const app = ['iphone', 'android'].includes(here.machine.kind);
  return `<section class="addone" id="pod-ways"><div class="iv-row"><h3>Add a person</h3>${button('podways', 'Cancel', 'q')}</div>
${way('podshare', 'Share', inputs === 1 ? 'Share this mic' : 'Share a mic', `You’re recorded together, in one file. Studio can’t tell who’s talking${inputs === 1 ? '' : ' at that mic'}, so choose a camera that shows ${inputs === 1 && people.length === 1 ? 'you both' : 'everyone who shares it'}.`)}
${way('podbylink', 'Use a link', 'Send a link instead', 'For you and one guest, who joins on their own phone or computer. Each of you is recorded separately.')}
${way('', '', 'A mic each', app ? 'This needs Studio on a computer or a Raspberry Pi, with an audio interface or a wireless receiver that has an input for each mic.' : 'Plug in an audio interface, or a wireless receiver, that has an input for each mic. Then choose it above.')}</section>`;
}

function setUp(data, ui, here) {
  const s = data.show, on = s.setup, box = devices?.find((d) => d.name === on.device);
  const head = title('Everyone in the room', 'Give each person a mic and a camera. Say something to see your bar move.');
  if (data.prompter === 'missing') return `${head}<section class="panel iv-new"><h2>PiPrompter isn’t on this machine</h2><p>It’s what records everyone’s sound. Run the Studio installer again and tick it.</p><div>${button('podleave', 'Back', 'q')}</div></section>`;
  if (!data.ready) return `${head}<section class="panel iv-new"><h2>Where do your shoots go?</h2><p>The podcast is saved beside them. Choose the folder in Settings first.</p><div class="iv-acts">${button('page', 'Go to Settings', 'p', ' data-to="settings" data-at="storage"')}${button('podleave', 'Back', 'q')}</div></section>`;
  const inputs = Math.max(box?.inputs || 0, ...on.people.map((p) => p.channel));
  const full = !freeInput(on.people, inputs);
  const mics = Array.from({ length: Math.min(inputs, 64) }, (_, i) => [i + 1, `Input ${i + 1}`]);
  const row = (p, i) => { const at = key(on.people, i), others = sharing(on.people, p); return `<div class="who-row" id="row-${at}">${still(p.camera)}<div class="who-f"><div class="iv-row"><input class="field nm" id="pn-${at}" data-pod maxlength="40" autocomplete="off" aria-label="Name" value="${esc(p.name)}">${on.people.length > 1 ? button('podless', 'Remove', 'q', ` data-at="${i}" aria-label="Remove ${esc(p.name)}"`) : ''}</div>
<div class="pks">${picker(`pm-${at}`, 'Mic', mics, p.channel)}${picker(`pc-${at}`, 'Camera', cameras(data, p.camera), p.camera)}</div>${level(heard(i), p.name)}${heard(i)?.too_loud ? '<p class="m">Too loud. Turn it down on the box.</p>' : ''}${others.length ? `<p class="m">Shares a mic with ${esc(names(others))}, so they’re in one file.</p>` : ''}</div></div>`; };
  const listed = [...(devices || []).map((d) => [d.name, `${d.label}, ${d.inputs} input${d.inputs === 1 ? '' : 's'}`]), ...(on.device && devices && !box ? [[on.device, 'The one from last time, not connected']] : [])];
  const people = !devices ? `<p class="m">${data.prompter === 'closed' ? 'Opening the prompter, which records the sound.' : 'Looking for your microphones.'}</p>` : !listed.length ? `<p>No microphone was found. Plug one in, then look again.</p><div>${button('poddevices', 'Look again', 'p')}</div>`
    : `${picker('pod-dev', 'Where the mics are plugged in', listed, on.device)}${now?.problem ? `<div role="alert">${dot('warn', esc(now.problem))}</div>` : ''}${on.people.map(row).join('')}
${on.people.length >= MOST ? '' : ui.podWays && full ? ways(on.people, inputs, here) : `<div>${button('podmore', 'Add a person')}</div>`}
<div class="who-row">${still(on.wide)}<div class="who-f"><p style="font-weight:600">The whole room</p><p class="m">Used now and then, and when two people talk at once.</p><div class="pks">${picker('pod-wide', 'Camera', cameras(data, on.wide), on.wide)}</div></div></div>
${inputs > 1 ? '<p class="m" style="font-size:14px">Everyone’s mic goes into the same box: an audio interface, or a wireless receiver that shows up with an input for each mic.</p>' : ''}`;
  return `${head}<div class="iv-acts">${button('podgo', 'Go to recording', 'p', on.device && now?.room ? '' : ' disabled')}${button('podleave', 'Back', 'q')}</div>
<div class="iv"><div><section class="panel" id="pod-people"><h2>People</h2>${people}</section>
<section class="panel" id="pod-about"><h2>What it’s about</h2><div class="iv-f"><label for="pod-name">Name</label><input class="field" id="pod-name" data-pod maxlength="80" autocomplete="off" placeholder="Winter rides" value="${esc(on.name)}"></div>
<div class="iv-f"><label for="pod-q">Questions, one on each line</label><textarea class="field" id="pod-q" data-pod>${esc(on.questions.join('\n'))}</textarea><span class="m">They show here while you record. You can leave this empty.</span></div></section></div>
<div>${extras(data)}</div></div>`;
}

function extras(data) {
  const on = data.show.setup;
  const music = `<div class="iv-row iv-on"><p>${data.music ? esc(data.music) : 'No music chosen yet'}</p><label class="b" for="pod-music">${data.music ? 'Change' : 'Choose a file'}</label><input type="file" id="pod-music" accept="audio/*,.wav,.mp3,.m4a,.aac,.flac,.ogg,.aif,.aiff" class="unseen"></div>`;
  return `<section class="panel" id="pod-extras"><h2>The finished episode</h2>
${switchRow('podextra', on.chapters, 'Chapters', 'Each question starts one. You can add more as you go.', ' data-what="chapters"')}
${switchRow('podextra', on.sound, 'Sound-only version', 'One file for podcast apps, as well as the video.', ' data-what="sound"')}
${on.sound ? switchRow('podextra', on.music, 'Intro and outro music', 'Your own file, in the sound-only version, faded under the first words.', ' data-what="music"') + (on.music ? music : '') : ''}
<p class="m" style="font-size:14px">Studio remembers these for next time.</p></section>`;
}

// ---- Recording

function questions(data, ui) {
  const { setup: on, at } = data.show, list = on.questions;
  if (ui.podEdit) return `<form class="panel" data-ask="podquestions" id="pod-qform"><h2>Questions</h2><textarea class="field" id="pod-q" aria-label="Questions, one on each line">${esc(list.join('\n'))}</textarea><div class="iv-acts"><button class="b p">Save</button>${button('podedit', 'Cancel', 'q')}</div></form>`;
  const say = (i) => (i === at ? 'On now' : i === at + 1 ? 'Next' : '');
  return `<section class="panel" id="pod-questions"><div class="iv-row" style="align-items:center"><h2>Questions</h2>${button('podedit', list.length ? 'Change' : 'Add some')}</div>${list.length ? `<div class="iv-qs">${list.map((q, i) => `<button class="iv-q" data-do="podask" data-at="${i}" aria-pressed="${i === at}"><span>${esc(q)}</span><span>${say(i)}</span></button>`).join('')}</div>${on.chapters ? '<p class="m" style="font-size:14px">Pressing one also starts a chapter.</p>' : ''}` : '<p class="m">None yet.</p>'}</section>`;
}

function pictures(data) {
  const live = now?.live || '', on = data.show.setup;
  if (!data.cameras.length) return `<section class="panel" id="pod-live"><h2>Cameras</h2><p class="m">No camera is connected, so this records sound only. Add them on the Cameras page.</p></section>`;
  const whose = (id) => on.people.find((p) => p.camera === id)?.name || (on.wide === id ? 'The room' : cameraName(data, id));
  const strip = data.cameras.map((c) => `<button class="cam" id="cam-${esc(c.id)}" data-do="podlive" data-camera="${esc(c.id)}" aria-label="Show ${esc(whose(c.id))}">${still(c.id)}${c.id === live ? '<span class="tag live">Live</span>' : ''}<span class="tag low">${esc(whose(c.id))}</span></button>`).join('');
  const auto = now?.auto;
  return `<section class="panel" id="pod-live">${cameraName(data, live) ? `<div class="big"><img class="shot" id="pod-big" src="/api/interview/camera/${encodeURIComponent(live)}" alt=""><span class="tag live">Live</span><span class="tag low">${esc(whose(live))}</span></div>` : ''}
<div class="cams">${strip}</div><div class="iv-row" style="align-items:center;flex-wrap:wrap"><div style="flex:1 1 260px"><p style="font-weight:600">Who chooses the camera</p><p class="m" style="font-size:14px">${auto ? 'Follows whoever’s talking. Press a picture to choose it yourself for a while.' : 'Press a picture to make it live.'}</p></div>
<div class="seg two-up" role="group" aria-label="Who chooses the camera"><span class="thumb" style="transform:translateX(${auto ? 100 : 0}%)" aria-hidden="true"></span><button data-do="podauto" data-auto="" aria-pressed="${!auto}">Me</button><button data-do="podauto" data-auto="1" aria-pressed="${!!auto}">Auto</button></div></div></section>`;
}

function during(data, ui) {
  const s = data.show, on = s.setup, rec = s.phase === 'recording', take = s.takes.at(-1), last = data.chapters.at(-1);
  const mics = on.people.map((p, i) => { if (key(on.people, i) !== String(p.channel)) return ''; const h = heard(i), who = names([p, ...sharing(on.people, p)]); return `<div class="microw"><div class="iv-row"><span style="font-weight:600">${esc(who)}</span><span class="m">${h?.too_loud ? 'Too loud' : h?.talking ? 'Talking' : h ? '' : 'No sound'}</span></div>${level(h, who)}</div>`; }).join('');
  const state = rec ? `<p class="iv-state clock"><i class="rec"></i><span class="iv-time">${minutes(take.start, (now?.now || data.now) + data.length * 1000)}</span></p>` : now?.room ? dot('ok', 'Everyone’s ready') : dot('warn', 'The mics aren’t on yet');
  return title(esc(on.name || 'Podcast'), `With ${esc(names(on.people))}.`) + `<div class="iv phrec"><div>${pictures(data)}
<section class="panel" id="pod-mics"><h2>Mics</h2>${mics}<p class="m" style="font-size:14px">Each mic is kept as a file of its own.</p></section></div>
<div><section class="panel first" id="pod-rec">${state}${now?.problem ? `<p role="alert">${esc(now.problem)}</p>` : ''}
<div class="iv-acts">${rec ? button('poddo', 'Stop recording', 'p', ' data-what="stop"') + (on.chapters ? button('poddo', 'Mark a chapter', '', ' data-what="mark"') : '') : button('poddo', s.takes.length ? 'Record more' : 'Record', 'r', ` data-what="record"${now?.room ? '' : ' disabled'}`) + button('podset', 'Back to setting up', 'q')}</div>
${rec && on.chapters && last ? `<p class="m">Chapter ${data.chapters.length}: ${esc(last.name)}</p>` : ''}${rec && data.cameras.length && !s.rolling ? '<p class="m">The cameras aren’t recording. The sound is.</p>' : ''}</section>${questions(data, ui)}</div></div>`;
}

// ---- Afterwards

function after(data, here) {
  const s = data.show, on = s.setup, folder = here.folders ? button('podfolder', 'Open the folder') : '';
  const out = (picture, name, under, does) => `<div class="outr">${px(picture)}<div><p style="font-weight:600">${name}</p><p class="m" style="font-size:14px">${under}</p></div><div class="iv-acts">${does}</div></div>`;
  const edit = data.lined_up ? out('edit', 'The edit', 'AnySync has made the timeline. It’s in SYNCS, in the podcast’s folder.', folder)
    : s.synced ? out('edit', 'The edit', 'AnySync is matching the recordings by their sound. This page says when it’s done.', '')
      : s.cameras ? out('edit', 'The edit', 'Copy your cameras’ clips into the podcast’s folder, each camera in a folder of its own. Then line them up with everyone’s sound.', folder + button('poddo', 'Line them up', 'p', ' data-what="sync"')) : '';
  const soundOnly = data.mixing ? out('interview', 'Sound only', 'Being made. It takes a few minutes for a long one.', '')
    : `${out('interview', 'Sound only', s.made ? `${esc(s.made)}, ${length(s.made_len)}, everyone at the same loudness.` : 'One file for podcast apps, everyone at the same loudness.', !s.made || data.stale ? button('poddo', s.made ? 'Make it again' : 'Make it', s.made ? 'p' : '', ' data-what="mix"') : `<a class="b" href="/api/podcast/sound" download="${esc(s.made)}">Save a copy</a>`)}${data.mix_problem ? `<p role="alert">${esc(data.mix_problem)}</p>` : ''}${s.made ? `<audio id="pod-sound" controls preload="none" src="/api/podcast/sound?of=${esc(s.made_of)}"></audio>` : ''}${data.stale ? '<p class="m">You’ve changed something since it was made.</p>' : ''}`;
  const chapters = on.chapters && data.chapters.length ? `<section class="panel" id="pod-chapters"><div class="iv-row" style="align-items:center"><h2>Chapters</h2>${button('copytext', 'Copy for YouTube', '', ` data-text="${esc(data.youtube)}"`)}</div><p class="m">Change a name here, or empty it to take the chapter out. The times are from the start of the recording, so they move if you cut something out of the video.</p>${data.youtube_problem ? `<p class="m">${esc(data.youtube_problem)}</p>` : ''}
<div class="chs">${data.chapters.map((c, i) => `<div class="chr"><span class="iv-time">${length(c.at)}</span><input class="field" id="ch-${i}" data-chapter="${i}" maxlength="100" autocomplete="off" aria-label="Chapter at ${length(c.at)}" value="${esc(c.name)}"></div>`).join('')}</div></section>` : '';
  const files = s.takes.flatMap((t, n) => t.files.map((f) => `<div><div class="iv-row"><span>${esc(f.name)}’s mic${s.takes.length > 1 ? `, ${n + 1}` : ''}</span><span class="m">${f.problem ? 'Has a problem' : length(f.seconds)}</span></div>${f.problem ? `<p class="m">${esc(f.problem)}. The file is ${esc(f.file)}.</p>` : ''}</div>`)).join('');
  return title(esc(on.name || 'Podcast'), `With ${esc(names(on.people))}. ${length(data.length)} recorded.`) + `<div class="iv"><div><section class="panel" id="pod-out"><h2>Your episode</h2>${edit}${soundOnly}${out('card', 'Each person’s own sound', 'One file for each mic, in case you want to mix it yourself.', edit.includes('podfolder') ? '' : folder)}<p class="m">In your shoots, in “${esc(data.folder)}”.</p></section>${chapters}</div>
<div>${extras(data)}<section class="panel" id="pod-files"><h2>Recordings</h2>${files || '<p class="m">No sound was kept.</p>'}</section><div class="iv-acts">${button('podwho', 'New recording', 'p')}${button('podon', 'Record more of this one')}</div></div></div>`;
}

// ---- Doing things

/** What is chosen now: what the page shows, and what was kept where the page doesn't show it. */
function chosen(data) {
  const s = data.show.setup, value = (id, or) => document.getElementById(id)?.value ?? or;
  return { ...s, name: value('pod-name', s.name), device: value('pod-dev', s.device), wide: value('pod-wide', s.wide), questions: value('pod-q', s.questions.join('\n')).split('\n'),
    people: s.people.map((p, i) => { const at = key(s.people, i); return { name: value(`pn-${at}`, p.name), channel: Number(value(`pm-${at}`, p.channel)), camera: value(`pc-${at}`, p.camera) }; }) };
}

let timer, looking = false, big = null, opened = false;
/** After every drawing: looks at the microphones twice a second for as long as somebody sees them. */
export function podcastDrawn({ data, interview, ui, call, show, refresh }) {
  if (ui.page === 'podcast' && !document.hidden) interviewDrawn({ data: interview, call, show });
  const img = document.getElementById('pod-big');
  if (big && big !== img) big.src = ''; // a picture that was taken off the page would go on being sent
  big = img;
  const wanted = () => ui.page === 'podcast' && ['ready', 'recording'].includes(data?.show?.phase) && !document.hidden;
  if (!wanted()) { clearTimeout(timer); timer = undefined; if (data?.show?.phase !== 'recording') now = null; if (ui.page !== 'podcast') { devices = null; opened = false; } return; }
  if (data.prompter === 'closed' && !opened) { opened = true; call('/api/apps/piprompter/section', { view: 'remote' }).then(refresh, () => {}); }
  if (timer || looking) return;
  timer = setTimeout(async () => {
    timer = undefined;
    looking = true;
    try {
      now = await call('/api/podcast/now');
      if (!devices && !data.prompter && data.show.phase === 'ready') await findDevices({ data, call, refresh });
    } catch (e) { now = { problem: e.message }; }
    tick++;
    looking = false;
    if (now.phase && now.phase !== data.show.phase) await refresh(); else show();
  }, 500);
}

async function findDevices({ data, call, refresh }) {
  ({ devices } = await call('/api/podcast/devices'));
  devices ||= [];
  const s = data.show.setup;
  if (s.device || !devices.length) return;
  const best = devices.reduce((a, b) => (b.inputs > a.inputs ? b : a)); // the likeliest to have everybody's
  const people = Array.from({ length: Math.min(2, best.inputs) }, (_, i) => ({ name: '', channel: i + 1, camera: data.cameras[i]?.id || '' }));
  await call('/api/podcast/setup', { ...s, device: best.name, people, wide: data.cameras[2]?.id || '', questions: s.questions || [] });
  await refresh();
}

export function podcastActions({ ui, call, refresh, show, say, data }) {
  let going = 0;
  const post = async (path, send) => {
    going++;
    try { const { url } = await call(`/api/podcast${path}`, send); if (url) visit(url); return true; } catch (e) { say(e.message); return false; } finally {
      await refresh();
      // a name that was tidied, or a choice that was refused, shows as it was kept. Not while another is on its way: that one is newer
      if (!--going) for (const f of document.querySelectorAll('input[data-pod], input[data-chapter]')) if (f !== document.activeElement) f.value = f.getAttribute('value');
    }
  };
  const act = (what, more = {}) => post('/do', { do: what, ...more });
  const choose = (change) => { const s = chosen(data()); change?.(s); return post('/setup', s); };
  const ways = (on) => { ui.podWays = on; show(); };
  const begin = async (fresh) => {
    now = devices = null;
    opened = ui.podGo = ui.podEdit = ui.podWays = false;
    if (!await act('new')) return;
    ui.who = '';
    const s = data().show.setup;
    if (fresh && s.device) await post('/setup', { ...s, people: s.people.slice(0, 2).map((p) => ({ ...p, name: '' })) }); // the box stays, the people are asked for again
    show();
  };
  return {
    does: {
      podwho: () => { ui.who = 'who'; ui.ivEdit = false; show(); scrollTo(0, 0); },
      podnear: (d) => { ui.podNear = !!d.near; show(); },
      podback: () => { ui.who = ''; show(); },
      podlink: () => { ui.who = 'link'; show(); scrollTo(0, 0); },
      podroom: () => begin(true),
      podagain: () => begin(false),
      podleave: async () => { if (await act('leave')) { ui.who = data().show.phase ? '' : 'who'; show(); } },
      podgo: async () => { if (await choose()) { ui.podGo = true; show(); scrollTo(0, 0); } },
      podset: () => { ui.podGo = ui.podEdit = false; show(); },
      podon: async () => { ui.podGo = true; await act('more'); },
      poddevices: () => { devices = null; show(); },
      podmore: () => {
        const s = data().show.setup, free = freeInput(s.people, devices?.find((d) => d.name === s.device)?.inputs || 0);
        if (free) return choose((n) => { n.people.push({ name: '', channel: free, camera: '' }); });
        return ways(true);
      },
      podways: () => ways(false),
      podshare: () => { ui.podWays = false; return choose((s) => { s.people.push({ name: '', channel: s.people.at(-1).channel, camera: '' }); }); },
      podbylink: async () => { if (await choose() && await act('leave')) { ui.podWays = ui.podNear = false; ui.who = 'link'; show(); scrollTo(0, 0); } },
      podless: (d) => choose((s) => { s.people.splice(Number(d.at), 1); }),
      podextra: (d) => choose((s) => { s[d.what] = !s[d.what]; }),
      poddo: (d) => act(d.what),
      podask: (d) => act('question', { at: Number(d.at) }),
      podlive: (d) => act('live', { camera: d.camera }),
      podauto: (d) => act('auto', { auto: !!d.auto }),
      podedit: () => { ui.podEdit = !ui.podEdit; show(); },
      podfolder: () => post('/folder', {}),
    },
    changed(field) {
      if (field.id === 'pod-music' && field.files[0]) { sendMusic(field.files[0]); field.value = ''; }
      if (field.dataset.chapter) act('rename', { at: Number(field.dataset.chapter), name: field.value });
      if (!('pod' in field.dataset)) return;
      choose((s) => {
        if (field.id === 'pod-dev') { // the inputs of another box are other microphones
          const most = devices?.find((d) => d.name === s.device)?.inputs || 1;
          s.people = s.people.map((p, i) => ({ ...p, channel: Math.min(i + 1, most) })); // where there are too few, the last ones share
        }
      });
    },
    sent(id) {
      if (id !== 'podquestions') return false;
      choose().then((ok) => { if (ok) { ui.podEdit = false; show(); } });
      return true;
    },
  };

  async function sendMusic(file) {
    say('Taking the music in');
    try {
      const res = await fetch(`/api/podcast/music?name=${encodeURIComponent(file.name)}`, { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: file });
      if (!res.ok) throw new Error((await res.json()).error);
      say('That’s your music from now on');
    } catch (e) { say(e.message || 'The music couldn’t be sent.'); }
    await refresh();
  }
}
