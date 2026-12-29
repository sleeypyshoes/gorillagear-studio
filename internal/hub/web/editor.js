// The Editor page: an edit in the person's own app, as it goes. Where it is made and who helps, then what has been done, the videos
// that come out of it, and the words each one goes out with (internal/hub/editor.go). Studio never uploads anything from here.
import { icon, px } from './art.js';
import { button, minutes, title } from './interview.js';
import { esc } from './page.js';
import { soundsActions, soundsPage } from './sounds.js';

const APPS = { premiere: 'Premiere Pro', resolve: 'DaVinci Resolve', finalcut: 'Final Cut Pro' };
const STEPS = [['cut', 'Cut it down', 'cutting it down'], ['graphics', 'Graphics', 'adding the graphics'], ['sound', 'Sound', 'setting the sound'], ['subtitles', 'Subtitles', 'adding the subtitles'], ['shorts', 'Shorts', 'making the shorts']];
const UPLOAD = { YouTube: 'https://www.youtube.com/upload', TikTok: 'https://www.tiktok.com/upload', Instagram: 'https://www.instagram.com/', Facebook: 'https://www.facebook.com/' };
const FEW = 5; // of what has been done, before See more
const QUIET = 10 * 60e3; // this long with nothing done, and it isn't said to be at it

const ok = (text) => `<p class="iv-state n"><span class="oktick">${icon.tick}</span><span>${text}</span></p>`;
const doing = (text) => `<p class="iv-state n" role="status"><i class="now"></i><span>${esc(text)}</span></p>`;
const plain = (text) => `<p class="iv-state n"><i></i><span>${text}</span></p>`;
const warn = (text, more = '') => `<div class="pj-warn">${icon.warn}<div><p>${text}</p>${more}</div></div>`;
const length = (s) => (s ? minutes(0, Math.round(s) * 1000) : '');
const clock = (at) => { const d = new Date(at), today = new Date().toDateString() === d.toDateString(); return today ? d.toTimeString().slice(0, 5) : d.toLocaleDateString([], { day: 'numeric', month: 'short' }); };
const stamp = (at) => { const day = clock(at), time = new Date(at).toTimeString().slice(0, 5); return day === time ? time : `${day}, ${time}`; };
const picks = (list, label) => `<div class="iv-qs" role="group" aria-label="${label}">${list.map(([what, name, under, on, more = '']) => `<button class="iv-q wq" data-do="${what}"${more} aria-pressed="${!!on}"><span>${name}<small>${under}</small></span></button>`).join('')}</div>`;
const sayIt = (words) => `<div class="iv-row iv-on"><p>“${esc(words)}”</p>${button('copytext', 'Copy', '', ` data-text="${esc(words)}"`)}</div>`;

export function editorPage({ data, ui, here, org }) {
  if (!data) return '';
  if (data.error) return title('Editor') + `<p>${esc(data.error)}</p>`;
  if (!data.now && ui.edTab === 'sounds') return `<button class="b q pj-back" data-do="edtab" data-to="edit">${icon.back}<span>Editor</span></button>${soundsPage({ ui, here })}`;
  if (!data.now || ui.edSetup) return connect(data, ui, here);
  const e = data.now, tab = ui.edTab || 'edit';
  if (tab === 'out') return `<button class="b q pj-back" data-do="edtab" data-to="posts">${icon.back}<span>Posts</span></button>${out(data, e, ui)}`;
  const good = e.videos.filter((v) => v.approved).length;
  const one = (id, name, n = '') => `<button class="b" data-do="edtab" data-to="${id}" aria-pressed="${tab === id}">${name}${n && `<span class="tn">${n}</span>`}</button>`;
  const head = `<div class="pj-head">${title(esc(e.name), `In ${APPS[e.app]}${e.named ? `, with ${esc(e.named)}` : ''}${data.other ? `, on ${esc(data.machine)}` : ''}`)}<div class="pj-buttons">${button('edsetup', 'Change app or AI', 'q')}${button('edother', 'Another project', 'q')}</div></div>
<div class="seg ed-tabs" role="group" aria-label="Editor">${one('edit', 'Edit')}${one('videos', 'Videos', e.videos.length || '')}${one('posts', 'Posts', e.videos.length ? `${good} of ${e.videos.length}` : '')}${one('sounds', 'Sounds')}</div>`;
  return head + (tab === 'videos' ? videos(data, e, ui, org) : tab === 'posts' ? posts(data, e, ui) : tab === 'sounds' ? soundsPage({ ui, here, other: data.other && data.machine, within: true }) : edit(data, e, ui));
}

// ---- Where, and who

function chosen(data, ui) {
  const e = ui.edSetup ? data.now : null, list = data.projects;
  const app = ui.edApp || e?.app || 'premiere';
  const helper = ui.edHelper ?? (e ? e.helper || '' : data.helpers.find((h) => h.can !== 'look')?.id || '');
  const project = ui.edProject ?? (list.find((p) => p.synced) || list[0])?.id ?? (data.premiere.open?.path ? 'open' : '');
  return { e, app, helper, project };
}

function connect(data, ui, here) {
  const { e, app, helper, project } = chosen(data, ui), p = data.premiere, open = p.open, now = data.projects.find((x) => x.id === project);
  const settings = button('page', 'Open Settings', '', ' data-to="settings" data-at="accounts"');
  const about = {
    premiere: !p.installed ? warn('The Premiere part isn’t on this computer, so Studio can’t see into it. On Windows, run the Studio installer again and tick “Editing in Premiere Pro”. You can still use this page by hand.')
      : !p.on ? warn('Editing in Premiere is switched off, so Studio can’t see into it.', data.other ? '' : `<div class="iv-acts" style="margin-top:10px">${settings}</div>`)
        : !open ? '' : !open.looked ? '<p class="m">Looking at Premiere.</p>' : open.problem ? now?.synced ? plain('Studio opens Premiere for you, once you’ve started.') : warn(esc(open.problem)) : ok(`Premiere Pro is open, with ${esc(open.name)} in it.`),
    resolve: warn('Studio can’t work in Resolve yet. You edit there, and keep track of the videos and their posts here.'),
    finalcut: warn('Studio can’t work in Final Cut. You bring the edit in and out as files, and keep track of the videos and their posts here.'),
  }[app];
  const apps = [['premiere', 'On this computer'], ['resolve', 'By hand for now'], ['finalcut', 'On a Mac, by passing files']].map(([id, under]) => ['edapp', APPS[id], under, app === id, ` data-to="${id}"`]);
  const people = data.helpers.map((h) => ['edhelper', esc(h.name), h.can === 'look' ? 'Set to only look, so it can’t edit. Settings has that.' : 'Connected. You talk to it in its own app.', helper === h.id, ` data-to="${esc(h.id)}"`]);
  const none = data.helpers.length ? '' : `<div class="iv-row iv-on"><p style="font-weight:400">Claude, ChatGPT and others can do the edit with you. Connect one first.</p>${settings}</div>`;
  const options = [...data.projects.map((x) => [x.id, x.name]), ...(open?.path ? [['open', `${open.name}, open in Premiere`]] : [])];
  const what = e ? `<h2>${esc(e.name)}</h2><p class="m">What’s been done so far stays as it is.</p><div class="iv-acts">${button('edstart', 'Use these', 'p wide')}${button('edsetup', 'Back', 'q wide')}</div>`
    : options.length ? `<h2>What are you editing?</h2><select class="field" id="ed-project" aria-label="Project">${options.map(([id, name]) => `<option value="${esc(id)}"${id === project ? ' selected' : ''}>${esc(name)}</option>`).join('')}</select>
${now ? (now.synced ? ok(`Synced, ${now.parts} part${now.parts === 1 ? '' : 's'}`) : plain('Not synced yet. You can start all the same.')) : ''}${app === 'premiere' && helper ? '<p class="m">The AI works on a copy of your timeline. The one you have stays as it is.</p>' : ''}<div class="iv-acts">${button('edstart', 'Start this edit', 'p wide')}</div>`
      : `<h2>Nothing to edit yet</h2><p>Make a project first, or open one in Premiere.</p><div class="iv-acts">${button('page', 'Go to Projects', 'p', ' data-to="projects"')}</div>`;
  const earlier = !e && data.edits.length ? `<section class="panel" id="ed-earlier"><h2>Go back to one</h2><div class="iv-qs">${data.edits.slice(0, 8).map((x) => `<button class="iv-q" data-do="edshow" data-to="${x.id}"><span>${esc(x.name)}</span><span class="m">${clock(x.started)}</span></button>`).join('')}</div></section>` : '';
  return `<div class="titled">${px('edit', 4)}${title('Editor', 'Edit in your own app. Studio shows how it’s going and gets the posts ready.')}</div>
<div class="iv"><div><section class="panel" id="ed-app"><h2>Where do you edit?</h2>${picks(apps, 'Editing app')}${about}</section>
<section class="panel" id="ed-who"><h2>Who’s helping? <span class="m opt">Optional</span></h2>${picks([...people, ['edhelper', 'Nobody, I’ll do it myself', 'Studio still keeps the list, and you write the posts.', !helper, ' data-to=""']], 'Who helps')}${none}</section></div>
<div><section class="panel" id="ed-what">${what}</section>${earlier}<section class="panel" id="ed-sounds"><h2>Sounds and music</h2><p class="m">Listen to what comes with Studio, and add your own.</p><div class="iv-acts">${button('edtab', 'Open the sounds', '', ' data-to="sounds"')}</div></section></div></div>`;
}

// ---- The edit

const helped = (e) => !!e.helper;
const began = (e) => !!e.last;

function lanes(e) {
  const long = Math.max(1, ...e.lanes.flatMap((l) => l.pieces.map((p) => p[1]))), v = e.videos.find((x) => x.kind === 'long');
  if (!e.lanes.length) return '';
  const place = ([from, to]) => `left:${(from / long * 100).toFixed(2)}%;width:${Math.max(0.25, (to - from) / long * 100).toFixed(2)}%`;
  return `<div class="lanes" role="img" aria-label="The timeline, ${length(long)} long">${e.lanes.map((l) => `<div class="ln"><span class="m" title="${esc(l.name)}">${esc(l.name)}</span><div class="lt">${l.pieces.map((p) => `<i class="${l.kind}" style="${place(p)}"></i>`).join('')}</div></div>`).join('')}</div>
<div class="iv-row m sm ed-under"><span class="iv-time">0:00</span><span>${esc(v?.name || '')}</span><span class="iv-time">${length(long)}</span></div>`;
}

// Premiere, with this edit in it. Studio makes the project there if it has to (internal/hub/premiere_open.go).
function opening(data, e) {
  const p = data.premiere, o = p.edit;
  if (e.app !== 'premiere' || !p.on || !o) return '';
  if (o.say && !o.video) return `<div class="ed-open">${doing(`${o.say}. Premiere can take a few minutes to start.`)}</div>`;
  if (!o.can) return `<div class="ed-open"><p class="m">There’s no edit of this one to open yet. Make it on its project’s page first.</p>${button('page', 'Go to Projects', '', ' data-to="projects"')}</div>`;
  return `<div class="ed-open">${o.done && !o.video ? ok('It’s on the screen in Premiere') : ''}${o.problem && !o.video ? warn(esc(o.problem)) : ''}<div class="iv-acts">${button('edpremiere', 'Open in Premiere', e.ready || e.videos.some((v) => v.timeline) ? '' : 'p')}</div>${o.newer ? `<p class="m">There’s a newer edit than the one in Premiere. Bringing it in adds new timelines, and what you’ve done stays.</p>${button('edpremiere', 'Bring in the newer one', '', ' data-on="true"')}` : ''}</div>`;
}

function edit(data, e, ui) {
  const name = esc(e.named || ''), app = APPS[e.app], now = STEPS.find(([id]) => e.steps[id]?.state === 'now'), quiet = data.at - (e.last || 0) > QUIET && !data.busy;
  let say, under, act = '';
  if (e.ready) [say, under] = ['The edit is ready to watch', `Watch it through in ${app} and change what you like, then look at the videos.`];
  else if (!helped(e)) [say, under] = ['Your edit', 'Tick the steps as you go, if that helps. When you’re done, add your videos.'];
  else if (e.paused) [say, under, act] = ['You’ve taken over', data.busy ? `${name} is finishing one last thing. Wait a moment before you change anything.` : `It’s all yours in ${app}. Nothing changes until you press Carry on, and then ${name} looks at what you did first.`, button('edresume', 'Carry on', 'p')];
  else {
    say = !began(e) ? `Tell ${name} to start` : quiet ? 'Nothing is happening right now' : now ? `${name} is ${now[2]}` : `${name} is on it`;
    under = !began(e) ? `You talk to ${name} in its own app. What it does shows up here.` : quiet ? `The last thing was at ${clock(e.last)}. Ask ${name} to carry on, in its own app.` : `You can change anything in ${app} too. Press the button first, so you’re not both moving things.`;
    if (began(e)) act = button('edpause', 'Stop, I’ll take over');
  }
  const ask = !helped(e) ? '' : `<section class="panel" id="ed-ask"><h2>${began(e) ? 'Ask for a change' : 'What to say'}</h2><p class="m">Say it in ${name}, in your own words. For example:</p>${sayIt(began(e) ? 'Make the intro shorter and keep the joke' : `Edit “${e.name}” with Studio: cut it down, add subtitles, make three shorts and write the posts`)}</section>`;
  const step = ([id, label]) => {
    const s = e.steps[id] || {}, note = s.note ? `<small>${esc(s.note)}</small>` : '';
    if (!helped(e)) return `<button class="ed-step" data-do="edstep" data-step="${id}" data-on="${s.state !== 'done'}" aria-pressed="${s.state === 'done'}">${s.state === 'done' ? `<span class="oktick">${icon.tick}</span>` : '<i></i>'}<span><b>${label}</b>${note}</span></button>`;
    return `<div class="ed-step">${s.state === 'done' ? `<span class="oktick">${icon.tick}</span>` : `<i${s.state === 'now' ? ' class="now"' : ''}></i>`}<span><b>${label}</b>${note}${s.state === 'now' ? '<span class="unseen">, now</span>' : ''}</span></div>`;
  };
  const ready = !helped(e) && !e.ready ? button('edready', 'It’s finished', '', ' data-on="true"') : '';
  return `<div class="iv"><div><section class="panel" id="ed-now"><div class="iv-row ed-nowline"><h2 role="status">${say}</h2>${act}</div><p class="m">${under}</p>${opening(data, e)}${lanes(e)}
${e.ready || e.videos.length ? `<div class="iv-acts">${button('edtab', 'See the videos', e.ready ? 'p' : '', ' data-to="videos"')}${ready}</div>` : `<div class="iv-acts">${helped(e) ? '' : button('edtab', 'Add your videos', data.premiere.edit?.can && e.app === 'premiere' ? '' : 'p', ' data-to="videos"')}${ready}</div>`}</section>
<section class="panel" id="ed-log"><h2>What’s been done</h2><div>${e.log.slice(0, ui.edAll ? undefined : FEW).map((l) => `<div class="did"><span>${esc(l.what)}</span><span class="m">${esc(l.by || 'You')}</span><span class="iv-time m">${stamp(l.at)}</span></div>`).join('')}</div>${e.log.length > FEW ? button('edlog', ui.edAll ? 'See less' : `See more (${e.log.length - FEW})`, 'q', ` aria-expanded="${!!ui.edAll}"`) : ''}</section></div>
<div><section class="panel" id="ed-steps"><h2>Steps</h2>${STEPS.map(step).join('')}</section>${ask}</div></div>`;
}

// ---- The videos

const picture = (data, v, cls = '') => (v.picture && !data.other ? `<img class="shot ${cls}" src="/api/editor/picture/${v.id}?n=${v.picture}" alt="">` : `<span class="shot none ${cls}">${px('edit', 3)}</span>`);

function state(v) {
  if (v.gone) return `<p class="iv-state n"><i class="warn"></i><span>Not in the Premiere project any more</span></p>`;
  if (v.old) return `<p class="iv-state n"><i class="warn"></i><span>Changed since its file was made</span></p>`;
  if (v.posted) return ok('Posted');
  if (v.state === 'made') return ok('Made, ready to upload');
  return v.approved ? ok('Post approved') : plain(v.post.title ? 'Post not approved yet' : 'No post yet');
}

/** What can be done with a video now: the buttons on its card, and its menu. */
function can(data, e, v) {
  const made = !!v.timeline && e.app === 'premiere' && data.premiere.on && !v.gone;
  return { made, drop: !(v.timeline && !v.gone && helped(e)), own: !v.timeline, play: !!v.file && data.folder };
}

function videos(data, e, ui, org) {
  const mine = e.app === 'premiere' && data.premiere.on, long = e.videos.find((v) => v.kind === 'long'), shorts = e.videos.filter((v) => v.kind === 'short');
  // What a button here is waiting for, or why it couldn't, stays beside it: Premiere can take a while to answer
  const how = (v) => {
    const o = data.premiere.edit, its = o?.video === v.id ? o : {}, asked = ui.edAsked?.video === v.id ? ui.edAsked : {};
    return asked.now ? doing(asked.now) : its.say ? doing(its.say) : asked.wrong || its.problem ? warn(esc(asked.wrong || its.problem)) : its.done ? ok('It’s on the screen in Premiere') : '';
  };
  const acts = (v) => {
    const by = ` data-video="${v.id}"`, { made, drop } = can(data, e, v);
    return `${button('edpost', v.approved ? 'See the post' : v.post.title ? 'Check the post' : 'Write the post', 'p', by)}${made ? button('edopen', 'Open it', '', by) + button('edxml', 'Get the XML', '', by) : ''}${drop ? button('eddrop', 'Take it off', 'q', by) : ''}`;
  };
  const top = long ? `<section class="panel pj-bar" id="v-${long.id}" data-row="${long.id}">${picture(data, long, 'mini')}<div class="pj-words">${org.naming(long.id, long.name, 'h2')}<p class="m">The long one. ${length(long.seconds)}</p>${state(long)}${how(long)}</div><div class="pj-buttons">${acts(long)}${org.dots(long.id, long.name)}</div></section>` : '';
  const wait = helped(e) && !e.videos.length ? `<section class="panel pj-bar"><div class="pj-words"><h2>Not made yet</h2><p class="m">The long video, the shorts and their words show up here as ${esc(e.named)} makes them.</p></div>${button('edtab', 'See how it’s going', '', ' data-to="edit"')}</section>` : '';
  const list = shorts.length || long ? `<div class="pj-head"><div><h2 class="h2">${shorts.length ? `${shorts.length} short${shorts.length === 1 ? '' : 's'}` : 'No shorts yet'}</h2>${shorts.some((v) => v.timeline) ? '<p class="m">Each is its own timeline, so you can still move, trim or change anything in it.</p>' : ''}</div>${mine && e.videos.some((v) => v.timeline) ? button('edlook', 'Look again for my changes') : ''}</div>
${ui.edAsked && !ui.edAsked.video ? (ui.edAsked.now ? doing(ui.edAsked.now) : warn(esc(ui.edAsked.wrong))) : ''}
<div class="shorts">${shorts.map((v) => `<section class="panel sh" id="v-${v.id}" data-row="${v.id}">${picture(data, v, 'tall')}<div class="shw"><div class="shn">${org.naming(v.id, v.name, 'h3')}${org.dots(v.id, v.name)}</div><p class="m iv-time">${length(v.seconds)}</p>${state(v)}${how(v)}</div><div class="shb">${acts(v)}</div></section>`).join('')}</div>` : '';
  return top + wait + list + add(data, e, ui, mine, !!long);
}

// Adding one by hand: a timeline that is in Premiere, or only a name for one made elsewhere.
function add(data, e, ui, mine, long) {
  if (helped(e) && !ui.edAdd) return `<div>${button('edadd', 'Add one I made myself', 'q')}</div>`;
  const used = new Set(e.videos.map((v) => v.timeline)), lines = mine ? (data.premiere.open?.timelines || []).filter((t) => !used.has(t.id)) : [];
  const kind = ui.edKind || (long ? 'short' : 'long');
  const from = lines.length ? `<select class="field" id="ed-line" aria-label="Timeline">${lines.map((t) => `<option value="${esc(t.id)}">${esc(t.name)}, ${length(t.seconds)}</option>`).join('')}</select>` : `<input class="field" id="ed-name" maxlength="80" autocomplete="off" aria-label="Name" placeholder="What’s it called?">`;
  return `<form class="panel iv-new" data-ask="edadd" id="ed-add"><h2>Add a video</h2><p class="m">${lines.length ? 'Pick its timeline in Premiere.' : 'Give each video you’re making a line here, to keep its words and see what’s gone out.'}</p>
<div class="seg" style="align-self:flex-start" role="group" aria-label="Kind">${[['long', 'The long one'], ['short', 'A short']].map(([id, name]) => `<button type="button" class="b" data-do="edkind" data-to="${id}" aria-pressed="${kind === id}">${name}</button>`).join('')}</div>
${kind === 'long' && long ? '<p class="m">There’s a long one already. This takes its place, and keeps its words.</p>' : ''}<div class="iv-say">${from}<button class="b p">Add it</button></div></form>`;
}

// ---- The posts

const current = (e, ui) => e.videos.find((v) => v.id === ui.edVideo) || e.videos.find((v) => !v.approved) || e.videos[0];
const nameOf = (e, v) => (v.kind === 'long' ? 'Long' : `${e.videos.filter((x) => x.kind === 'short').indexOf(v) + 1}`);

function posts(data, e, ui) {
  const v = current(e, ui);
  if (!v) return `<section class="panel pj-bar"><div class="pj-words"><h2>No videos yet</h2><p class="m">Each video gets its title, description and hashtags here.</p></div>${button('edtab', 'Go to the videos', '', ' data-to="videos"')}</section>`;
  const places = v.kind === 'long' ? ['YouTube', 'Facebook'] : data.places, n = e.videos.filter((x) => x.approved).length;
  const strip = e.videos.length > 1 ? `<div class="pj-strip vs" role="group" aria-label="Videos">${e.videos.map((x) => `<button data-do="edpost" data-video="${x.id}" aria-pressed="${x === v}" aria-label="${esc(x.name)}${x.approved ? ', approved' : ''}" class="${x.approved ? 'ok' : ''}"><span class="lbl">${esc(x.name)}</span><span class="sm2">${nameOf(e, x)}</span></button>`).join('')}</div>` : '';
  const by = ` data-video="${v.id}"`, f = (id) => `ed-${id}-${v.id}`;
  const wrote = v.hand ? '' : v.by ? `<p class="m">${esc(v.by)} wrote this. Read it, and change anything.</p>` : helped(e) ? `<p class="m">Write it yourself, or ask ${esc(e.named)} to.</p>` : '';
  const made = e.videos.some((x) => x.state);
  const can = e.app === 'premiere' && data.premiere.on, due = e.videos.filter((x) => x.approved && x.timeline && !x.gone && (!['waiting', 'making', 'made'].includes(x.state) || x.state === 'made' && x.old)).length;
  const next = !n ? '<p class="m">Approve a post and it can go out. You can do that from any screen signed in to Studio, your phone too.</p>'
    : `${can && due ? `<p class="m">Premiere makes the files. Nothing is posted by pressing this.</p><div class="iv-acts">${button('edmake', `Make ${due === 1 ? 'the video' : `${due} videos`}`, 'p wide')}</div>` : ''}${can ? '' : '<p class="m">Export the videos from your editing app, then upload them with these words.</p>'}${made || !can ? `<div class="iv-acts">${button('edtab', 'Get them uploaded', can && due ? 'wide' : 'p wide', ' data-to="out"')}</div>` : ''}`;
  return `${strip}<div class="iv"><div><section class="panel" id="ed-post"><div class="iv-row ed-nowline"><h2>${esc(v.name)}</h2>${v.approved ? ok('Approved') : ''}</div>${wrote}
<div class="iv-f"><div class="iv-row"><label for="${f('title')}">Title</label><span class="m" id="ed-count">${[...v.post.title].length} of 100</span></div><input class="field" id="${f('title')}" data-ed="title"${by} maxlength="100" autocomplete="off" value="${esc(v.post.title)}"></div>
<div class="iv-f"><label for="${f('words')}">Description</label><textarea class="field" id="${f('words')}" data-ed="words"${by} maxlength="5000">${esc(v.post.words)}</textarea></div>
<div class="iv-f"><label for="${f('tags')}">Hashtags</label><input class="field" id="${f('tags')}" data-ed="tags"${by} maxlength="500" autocomplete="off" placeholder="#cycling #bikereview" value="${esc(v.post.tags)}"></div>
<div class="iv-acts">${v.approved ? button('edapprove', 'Take back my approval', '', `${by} data-on=""`) : button('edapprove', 'Approve', 'p', `${by} data-on="true"`)}${helped(e) ? button('copytext', 'Ask for another go', 'q', ` data-text="${esc(`Write the post for “${v.name}” again, on Studio’s Editor page`)}"`) : ''}</div></section></div>
<div><section class="panel" id="ed-places"><h2>Where it goes</h2><div class="places" role="group" aria-label="Where it goes">${places.map((p) => `<button class="b" data-do="edplace"${by} data-to="${p}" aria-pressed="${v.post.places.includes(p)}">${p}</button>`).join('')}</div><p class="m sm">${v.kind === 'long' ? 'The long one is wide, so the short video apps are left out.' : 'On YouTube it’s a Short.'}</p></section>
<section class="panel" id="ed-next"><h2>${n ? `${n} of ${e.videos.length} approved` : 'Nothing approved yet'}</h2>${next}</section></div></div>`;
}

// ---- Going out

const listed = (names) => names.join(', ').replace(/, ([^,]*)$/, ' and $1');
const sendable = (v) => v.approved && v.state === 'made' && !v.old && !v.posted && v.approved > (v.sent || 0) && !['waiting', 'making'].includes(v.sending);

// Postiz, for people who use it: the finished videos go there as drafts.
function postizPanel(data, e, ui, list) {
  const p = data.postiz, open = `<a class="b" href="${esc(p.site)}" target="_blank" rel="noopener">Open Postiz</a>`;
  if (!p.on) {
    const about = '<p class="m">Postiz posts to YouTube, TikTok, Instagram and Facebook for you. It’s a separate service: a paid plan, or free if you run it yourself.</p>';
    if (!ui.edPostiz) return `<section class="panel pj-bar" id="ed-postiz"><div class="pj-words"><h2>Use Postiz?</h2>${about}</div>${p.here ? button('edpostiz', 'Connect Postiz') : '<p class="m">Connect it on the computer itself.</p>'}</section>`;
    return `<form class="panel iv-new" data-ask="edpostiz" id="ed-postiz"><h2>Connect Postiz</h2>${about}<p class="m">In Postiz, open Settings, Developers, Public API, and copy the key. Studio keeps it on this computer and only sends it to Postiz.</p>
<div class="iv-f"><label for="ed-pkey">Key</label><input class="field" id="ed-pkey" type="password" autocomplete="off" maxlength="300"></div>
<div class="iv-f"><label for="ed-purl">Address <span class="m opt">Only if you run Postiz yourself</span></label><input class="field" id="ed-purl" autocomplete="off" maxlength="200" placeholder="https://postiz.example.com/api"></div>
<div class="iv-acts"><button class="b p">Connect</button>${button('edpostiz', 'Not now', 'q')}</div></form>`;
  }
  const uses = [...new Set(list.flatMap((v) => v.post.places))], many = uses.map((place) => [place, p.channels.filter((c) => c.place === place)]);
  const missing = p.looked && !p.problem ? many.filter(([, all]) => !all.length).map(([place]) => place) : [], n = list.filter((v) => sendable(v) && v.post.places.some((x) => !missing.includes(x))).length;
  const pick = many.filter(([, all]) => all.length > 1).map(([place, all]) => `<div class="iv-f"><label for="ed-ch-${place}">Which ${place}?</label><select class="field" id="ed-ch-${place}" data-edch="${place}"><option value="">Choose one</option>${all.map((c) => `<option value="${esc(c.id)}"${p.choose[place] === c.id ? ' selected' : ''}>${esc(c.name)}</option>`).join('')}</select></div>`).join('');
  return `<section class="panel iv-new" id="ed-postiz"><div class="iv-row ed-nowline"><h2>Postiz</h2>${open}</div>${p.problem ? warn(esc(p.problem)) : `<p class="m">They go there as drafts, and nobody sees them yet. You choose who can see each, and when, in Postiz.</p>`}
${missing.length ? `<p class="m">${listed(missing)} ${missing.length > 1 ? 'aren’t' : 'isn’t'} connected in Postiz, so upload to ${missing.length > 1 ? 'those' : 'that'} by hand.</p>` : ''}${pick}
<div class="iv-acts">${n ? button('edsend', n === 1 ? 'Send 1 as a draft' : `Send ${n} as drafts`, 'p') : ''}${p.here ? button('edforget', 'Disconnect', 'q') : ''}</div></section>`;
}

const words = (v) => [v.post.words, v.post.tags].filter(Boolean).join('\n\n');

function sentTo(v) {
  if (v.sending === 'waiting') return plain('Waiting to go to Postiz');
  if (v.sending === 'making') return `<p class="m">Sending it to Postiz, ${v.send_percent || 0}%</p><div class="iv-bar" role="progressbar" aria-label="Sending ${esc(v.name)}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${v.send_percent || 0}"><i style="width:${v.send_percent || 0}%"></i></div>`;
  if (v.sending === 'failed') return `<p class="iv-state n"><i class="warn"></i><span>${esc(v.send_why)}</span></p>`;
  if (!v.sent || v.posted) return '';
  return ok(`A draft in Postiz, for ${listed(v.sent_to || [])}`) + (sendable(v) ? '<p class="m">You’ve approved it again since. Sending it again makes a second draft, so delete the old one in Postiz.</p>' : '');
}

function out(data, e, ui) {
  const byHand = e.app !== 'premiere' || !data.premiere.on, list = e.videos.filter((v) => v.state || byHand && v.approved), busy = list.some((v) => ['waiting', 'making'].includes(v.state));
  if (!list.length) return title('Nothing to upload yet', 'Approve a post first.');
  const row = (v) => {
    const by = ` data-video="${v.id}"`, there = v.state === 'made' || byHand && v.approved;
    const say = v.state === 'waiting' ? 'Waiting its turn' : v.state === 'making' ? `Premiere is making it, ${v.percent || 0}%` : v.state === 'failed' ? esc(v.why) : v.old ? 'The timeline has changed since this was made. Approve it and make it again.' : `For ${listed(v.post.places) || 'nowhere yet'}${v.file ? `. ${esc(v.file)}` : ''}`;
    const bar = v.state === 'making' ? `<div class="iv-bar" role="progressbar" aria-label="${esc(v.name)}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${v.percent || 0}"><i style="width:${v.percent || 0}%"></i></div>` : '';
    const acts = there ? `<div class="iv-acts">${button('copytext', 'Copy the title', '', ` data-text="${esc(v.post.title)}"`)}${button('copytext', 'Copy the rest', '', ` data-text="${esc(words(v))}"`)}${v.post.places.map((p) => `<a class="b" href="${UPLOAD[p]}" target="_blank" rel="noopener">Open ${p}</a>`).join('')}${button('edposted', v.posted ? 'Not posted after all' : 'I’ve posted it', v.posted ? 'q' : 'p', `${by} data-on="${v.posted ? '' : 'true'}"`)}</div>` : '';
    return `<div class="out" id="o-${v.id}">${picture(data, v, v.kind === 'short' ? 'thin' : 'mini')}<div class="pj-words"><strong>${esc(v.post.title || v.name)}</strong><span class="m">${say}</span>${bar}${v.posted ? ok(`Posted, ${clock(v.posted)}`) : ''}${sentTo(v)}${acts}</div></div>`;
  };
  const folder = data.folder ? button('edfolder', 'Open the folder') : '';
  const under = busy ? 'Keep Premiere open. You can leave this page.' : !byHand && data.postiz.on ? 'The files are in the project’s Finished folder. Upload them yourself, or send them to Postiz as drafts.' : byHand ? 'Export each from your editing app, then upload it with these words. Studio doesn’t post anything itself.' : 'The files are in the project’s Finished folder. Studio doesn’t post anything itself: you upload them.';
  return `<div class="pj-head">${title(busy ? 'Making your videos' : 'Ready to upload', under)}${folder}</div><section class="panel outs">${list.map(row).join('')}</section>${byHand ? '' : postizPanel(data, e, ui, list)}`;
}

// ---- Doing things

const last = new Map(); // what each field was sent with, so that new words from the AI show in one somebody has typed in
/** After every drawing: puts in words that have changed on the machine, unless somebody is typing in that very field. */
export function editorDrawn({ ui }) {
  if (ui.page !== 'editor') return;
  for (const f of document.querySelectorAll('[data-ed]')) {
    const now = f.tagName === 'TEXTAREA' ? f.defaultValue : f.getAttribute('value');
    if (last.get(f.id) !== now && f !== document.activeElement) { f.value = now; last.set(f.id, now); }
  }
}

export function editorActions({ ui, call, refresh, show, say, data, org }) {
  // One after another: leaving a field and pressing a button both save, and the button has to come last. What a button sends is
  // worked out once what was before it is in.
  let before = Promise.resolve();
  const post = (what, more) => (before = before.then(() => send(what, typeof more === 'function' ? more() : more)));
  const send = async (what, more = {}) => {
    try {
      const said = await call('/api/editor', { do: what, edit: data().now?.id || '', ...(data().other ? { machine: 'other' } : {}), ...more });
      if (said.report) say('Saved. Premiere may be showing a report about effects: close it there to go on');
      else if (said.say) say(said.say);
      await refresh();
      return said;
    } catch (e) { say(e.message); await refresh(); }
  };
  /** For what Premiere has to answer: nothing else on the page waits for it. */
  const asks = (what, now, more = {}) => {
    if (ui.edAsked?.now) { say('Still waiting for Premiere. One moment'); return; }
    const mine = ui.edAsked = { now, video: more.video || '' };
    show();
    const body = { do: what, edit: data().now?.id || '', ...(data().other ? { machine: 'other' } : {}), ...more };
    call('/api/editor', body).then((said) => {
      ui.edAsked = null;
      say(said.report ? 'Saved. Premiere may be showing a report about effects: close it there to go on' : said.say || '');
    }, (e) => { mine.now = ''; mine.wrong = e.message; show(); }).then(refresh);
  };
  const find = (id) => data().now?.videos.find((v) => v.id === id);
  /** The post as the page has it now, saved or not. */
  const typed = (v) => { const f = (id, or) => document.getElementById(`ed-${id}-${v.id}`)?.value ?? or; return { ...v.post, title: f('title', v.post.title), words: f('words', v.post.words), tags: f('tags', v.post.tags) }; };
  const sounds = soundsActions({ ui, call, show, say, open: () => ui.page === 'editor' && ui.edTab === 'sounds' });
  const go = (tab) => { if (tab === 'sounds') sounds.load(); else sounds.leave(); ui.edTab = tab; if (!ui.edAsked?.now) ui.edAsked = null; ui.edAdd = false; show(); scrollTo(0, 0); };
  // The videos as a list that has the menu, and the keys that go with it (organise.js)
  const page = {
    name: 'Videos', item: 'video',
    at: () => null,
    nodes: () => data().now.videos.map((v, at) => ({ key: v.id, id: v.id, kind: 'video', parent: null, name: v.name, at, of: v })),
    renames: (x) => can(data(), data().now, x.of).own,
    copies: (x) => can(data(), data().now, x.of).own,
    drops: (x) => can(data(), data().now, x.of).drop,
    entries([x]) {
      const d = { video: x.id }, may = can(data(), data().now, x.of);
      return [[may.play && ['Play', () => does.edplay(d)], may.made && ['Open in Premiere', () => does.edopen(d)], [x.of.post.title ? 'Check its post' : 'Write its post', () => does.edpost(d)], may.made && ['Get its XML', () => does.edxml(d)], data().folder && ['Open its folder', () => does.edfolder()]],
        may.own ? [['Rename', () => org().rename(x.key), 'F2'], ['Duplicate', () => org().duplicate([x.key]), 'Ctrl D']] : [],
        [may.drop && ['Take it off', () => org().away([x.key], 'delete'), 'Delete', 'bad']]];
    },
    gone: (name) => `${name} is off the list. Its timeline and files stay where they are`,
    rename: (x, name) => post('rename', { video: x.id, name }),
    async copy([x]) { const said = await post('another', { video: x.id }); return said && (() => post('drop', { video: said.video }).then((ok_) => !!ok_)); },
    async away([x]) {
      const all = data().now.videos, next = all[all.findIndex((v) => v.id === x.id) + 1]?.id || '';
      return await post('drop', { video: x.id }) && (() => post('back', { video: x.id, before: next }).then((ok_) => !!ok_));
    },
  };
  const does = {
    ...sounds.does,
    edapp: (d) => { ui.edApp = d.to; show(); },
    edhelper: (d) => { ui.edHelper = d.to; show(); },
    edsetup: () => { ui.edSetup = !ui.edSetup; ui.edApp = ''; ui.edHelper = undefined; show(); scrollTo(0, 0); },
    edother: async () => { ui.edSetup = false; ui.edApp = ''; ui.edHelper = ui.edProject = undefined; if (await post('show', { edit: '' })) scrollTo(0, 0); },
    edshow: async (d) => { ui.edTab = 'edit'; if (await post('show', { edit: d.to })) scrollTo(0, 0); },
    edstart: async () => {
      const { e, app, helper, project } = chosen(data(), ui);
      const what = e ? (e.project ? { project: e.project } : e.file ? { open: true } : {}) : project === 'open' ? { open: true } : { project };
      if (await post('start', { app, helper, ...what })) { ui.edSetup = false; go('edit'); }
    },
    edtab: (d) => go(d.to),
    edpause: () => post('pause'),
    edresume: () => post('resume'),
    edstep: (d) => post('step', { step: d.step, on: d.on === 'true' }),
    edready: (d) => post('ready', { on: d.on === 'true' }),
    edlook: () => asks('look', 'Looking at the timelines in Premiere'),
    edopen: (d) => { ui.edAsked = ui.edAsked?.now ? ui.edAsked : null; return post('open', { video: d.video }); },
    edpremiere: (d) => post('premiere', { on: d.on === 'true' }),
    edxml: (d) => asks('xml', 'Saving the XML', { video: d.video }),
    eddrop: (d) => org().away([d.video], 'delete'),
    edlog: () => { ui.edAll = !ui.edAll; show(); },
    edadd: () => { ui.edAdd = true; show(); },
    edkind: (d) => { ui.edKind = d.to; show(); },
    edpost: (d) => { ui.edVideo = d.video; go('posts'); },
    edapprove: async (d) => {
      if (!await post('approve', () => ({ video: d.video, on: !!d.on, post: typed(find(d.video)) })) || !d.on) return;
      const next = data().now.videos.find((x) => !x.approved);
      ui.edVideo = next ? next.id : d.video;
      say(next ? 'Approved. Here’s the next one' : 'That’s all of them');
    },
    edplace: (d) => post('write', () => { const p = typed(find(d.video)), on = p.places.includes(d.to); return { video: d.video, post: { ...p, places: on ? p.places.filter((x) => x !== d.to) : [...p.places, d.to] } }; }),
    edmake: async () => { if (await post('make')) go('out'); },
    edposted: (d) => post('posted', { video: d.video, on: !!d.on }),
    edpostiz: () => { ui.edPostiz = !ui.edPostiz; show(); document.getElementById('ed-pkey')?.focus(); },
    edforget: async () => { if (!confirm('Disconnect Postiz? What’s there already stays there.')) return; try { await call('/api/editor/postiz', { forget: true }); } catch (e) { say(e.message); } return refresh(); },
    edsend: () => post('send'),
    edfolder: async () => { const said = await post('folder'); if (said?.url) location.assign(said.url); },
    edplay: async (d) => { const said = await post('play', { video: d.video }); if (said?.url) location.assign(said.url); },
  };
  return {
    does,
    /** The list, while it is on the page. */
    page: () => (data()?.now && !ui.edSetup && ui.edTab === 'videos' ? page : null),
    changed(field) {
      sounds.changed(field);
      if (field.id === 'ed-project') { ui.edProject = field.value; show(); }
      if (field.dataset.edch) post('channel', { place: field.dataset.edch, channel: field.value });
      if (field.dataset.ed) { const v = find(field.dataset.video); if (v) { ui.edVideo = v.id; post('write', () => ({ video: v.id, post: typed(find(v.id)) })); } }
    },
    typing(field) { sounds.typing(field); if (field.dataset.ed === 'title') { const n = document.getElementById('ed-count'); if (n) n.textContent = `${[...field.value].length} of 100`; } },
    sent(id, form) {
      if (sounds.sent(id, form)) return true;
      if (id === 'edpostiz') {
        say('Trying the key');
        call('/api/editor/postiz', { key: form.elements['ed-pkey'].value, url: form.elements['ed-purl'].value }).then(() => { ui.edPostiz = false; say('Postiz is connected'); return refresh(); }).catch((e) => say(e.message));
        return true;
      }
      if (id !== 'edadd') return false;
      const line = form.elements['ed-line']?.value, name = form.elements['ed-name']?.value.trim(), long = data().now.videos.some((v) => v.kind === 'long');
      post('add', { kind: ui.edKind || (long ? 'short' : 'long'), ...(line ? { timeline: line } : { name: name || '' }) }).then((said) => { if (said) { form.reset(); ui.edKind = ''; ui.edAdd = false; show(); } });
      return true;
    },
  };
}
