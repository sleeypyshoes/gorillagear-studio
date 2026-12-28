// The Podcast page with a guest by a link (podcast.js has the rest): invite them, let them in, record, and go through the
// questions. It can be open on a phone while the call itself is on the machine's own screen (interview-screen.js).
import { esc, visit } from './page.js';

export const title = (text, under = '') => `<div class="pj-title"><h1 class="j">${text}</h1>${under && `<p class="m">${under}</p>`}</div>`;
export const button = (what, text, kind = '', more = '') => `<button class="b${kind && ` ${kind}`}" data-do="${what}"${more}>${text}</button>`;
export const dot = (kind, text) => `<p class="iv-state"><i class="${kind}"></i><span>${text}</span></p>`;
export const switchRow = (what, on, text, under, more = '') => `<div class="iv-row" style="align-items:center"><div><p style="font-weight:600">${text}</p><p class="m" style="font-size:14px">${under}</p></div><button class="sw" data-do="${what}"${more} aria-pressed="${on}" aria-label="${text}"><span class="track"></span><span class="swt">${on ? 'On' : 'Off'}</span></button></div>`;

export function interviewPage({ data, ui, here }) {
  const v = data.interview;
  if (!v || ui.who) return ui.meet ? meeting(data, ui) : invite(data, ui);
  return (v.phase === 'over' ? after : during)(v, data, ui, here);
}

// Setting up the meeting point, once: how a guest who isn't on this Wi-Fi gets here.
function meeting(data, ui) {
  const m = data.meeting, making = m.making || ui.making;
  return `${title('Guests from anywhere', 'Set this up once. Your guest then gets an ordinary link that opens on any network.')}
<section class="panel iv-new"><p>Studio puts a small meeting point on the internet, in a free Cloudflare account of your own. It only introduces the two of you. The call and the recordings go straight between you and your guest, and nothing on your network is opened.</p>
<ol class="iv-steps"><li><p><strong>Make a free Cloudflare account</strong>, or use the one you have.</p><a class="b" href="https://dash.cloudflare.com/sign-up" target="_blank" rel="noopener">Open Cloudflare</a></li>
<li><p><strong>Make a key for Studio.</strong> Cloudflare calls it an API token. It needs these, which the button fills in:</p><ul><li>Account, <strong>Workers Scripts</strong>, Edit</li><li>Account, <strong>Account Settings</strong>, Read</li></ul><p>For strict networks, such as some offices, press <strong>Add more</strong> and add a third: Account, <strong>Realtime</strong>, Edit. Under Account Resources, pick your own account by name. Then press <strong>Continue to summary</strong> and <strong>Create Token</strong>, and copy it straight away, as Cloudflare shows it only once.</p><a class="b" href="${esc(m.key_page)}" target="_blank" rel="noopener">Make the key</a></li>
<li><form data-ask="ivmeeting" class="iv-f"><label for="iv-key"><strong>Paste the key here.</strong></label><input class="field" id="iv-key" type="password" autocomplete="off" spellcheck="false" maxlength="400"${making ? ' disabled' : ''}><span class="m">Studio uses it now and doesn’t keep it.</span>
<div class="iv-acts"><button class="b p"${making ? ' disabled' : ''}>${making ? 'Setting it up' : 'Set it up'}</button>${making ? '' : button('ivmeetback', 'Back', 'q')}</div><p class="m" role="status">${making ? 'This can take a minute or two the first time.' : ''}</p></form></li></ol></section>`;
}

const anywhere = (data, ui) => data.meeting.set && (ui.away ?? true);

// A home address can't have a certificate that browsers trust. A web address of the person's own can, and works from anywhere.
const first = `<section class="panel iv-new"><h2>Get a link that simply opens</h2><p>For now Studio can only make a link for your own Wi-Fi, and your guest’s browser says “Your connection is not private” first. Set this up once and your guests get an ordinary web address that opens on any network, with no warning. It’s free.</p><div class="iv-acts">${button('ivmeet', 'Set it up', 'p')}</div></section>`;

function invite(data, ui) {
  const head = title('A guest by link', 'Send someone a link and talk to them on the prompter. Each of you is recorded on your own device, so a bad connection doesn’t spoil it.');
  if (!data.ready) return `${head}<section class="panel iv-new"><h2>Where do your shoots go?</h2><p>The interview is saved beside them. Choose the folder in Settings first.</p><div class="iv-acts">${button('page', 'Go to Settings', 'p', ' data-to="settings" data-at="storage"')}</div></section>`;
  return `${head}${data.meeting.set ? '' : first}<form class="panel iv-new" data-ask="interview" id="iv-new">
<div class="iv-f"><label for="iv-name">What’s it about?</label><input class="field" id="iv-name" maxlength="80" autocomplete="off" placeholder="Winter rides"><span class="m">Your guest sees this.</span></div>
${data.meeting.set ? `<div class="iv-f"><span id="iv-where">Which link?</span><div class="seg" style="align-self:flex-start" role="group" aria-labelledby="iv-where"><button type="button" class="b" data-do="ivaway" data-on="true" aria-pressed="${anywhere(data, ui)}">For anywhere</button><button type="button" class="b" data-do="ivaway" data-on="false" aria-pressed="${!anywhere(data, ui)}">My Wi-Fi only</button></div></div>` : ''}
<div class="iv-f"><label for="iv-host">Your name</label><input class="field" id="iv-host" maxlength="60" autocomplete="off" value="${esc(data.host)}"></div>
<div class="iv-f"><label for="iv-questions">Your questions, one on each line</label><textarea class="field" id="iv-questions" placeholder="How did it start?"></textarea><span class="m">They show under your guest’s picture. Your guest never sees them. You can leave this empty.</span></div>
<div class="iv-acts"><button class="b${data.meeting.set ? ' p' : ''}">${data.meeting.set ? 'Make the link' : 'Make a Wi-Fi link'}</button>${button('podwho', 'Back', 'q')}</div>
${data.meeting.set ? `<p class="m" style="font-size:14px">${anywhere(data, ui) ? 'It opens on any network, yours too, with no warning. The call goes straight between you, so each of your devices can see the other’s internet address.' : 'Your guest has to be on this Wi-Fi, and their browser warns them first that the connection isn’t private. Nothing goes over the internet.'}</p>` : ''}</form>
${data.meeting.set ? `<div class="iv-new iv-acts">${button('ivmeet', 'Set up the meeting point again', 'q')}</div>` : ''}`;
}

function link(v, data) {
  if (data.problem && (!v.away || !data.link)) return `<section class="panel"><h2>The link isn’t working</h2><p>${esc(data.problem)}</p></section>`;
  return `<section class="panel"><h2>Send this to your guest</h2><div class="iv-link">${data.qr ? `<svg viewBox="-4 -4 ${data.qr_size + 8} ${data.qr_size + 8}" role="img" aria-label="QR code of the link" shape-rendering="crispEdges"><path d="${esc(data.qr)}" fill="#000"/></svg>` : ''}<div><code id="iv-link">${esc(data.link)}</code>${button('copytext', 'Copy the link', 'p', ` data-text="${esc(data.link)}"`)}</div></div>
${v.away ? `${data.problem ? dot('warn', esc(data.problem)) : data.checked === 'ok' ? dot('ok', 'Checked: it opens from the internet, with no warning') : data.checked ? dot('warn', esc(data.checked)) : dot('', 'Checking that it opens')}<p>It opens on any network, in Chrome, Edge or Safari. Keep Studio open here: the link needs it.</p>
<p>${data.meeting.relay ? '' : 'There’s no relay, so a few strict networks, such as some offices, may not let the call through. '}Keep your call screen open afterwards too, until your guest’s recording is in.</p>` : `<p>They need to be on your Wi-Fi. Their browser says first that the connection isn’t private. That is expected here: your home address can’t have a public certificate. They press <strong>Advanced</strong> or <strong>Show details</strong>, then go on to the page.</p><p class="m">${data.meeting.set ? 'To be rid of that, cancel this one and make a link for anywhere. It works on your Wi-Fi too.' : 'To be rid of that, cancel this one, then choose Set it up.'}</p>`}
<p class="m">It works for one person, for a day.</p></section>`;
}

function questionList(v, ui) {
  if (ui.ivEdit) return `<form class="panel" data-ask="ivquestions" id="iv-qform"><h2>Questions</h2><textarea class="field" id="iv-edit" aria-label="Questions, one on each line">${esc(v.questions.join('\n'))}</textarea><div class="iv-acts"><button class="b p">Save</button>${button('ivedit', 'Cancel', 'q')}</div></form>`;
  const say = (i) => (i === v.at ? 'On now' : i === v.at + 1 ? 'Next' : '');
  return `<section class="panel"><div class="iv-row" style="align-items:center"><h2>Questions</h2>${button('ivedit', v.questions.length ? 'Change' : 'Add some')}</div>${v.questions.length ? `<div class="iv-qs">${v.questions.map((q, i) => `<button class="iv-q" data-do="ivask" data-at="${i}" aria-pressed="${i === v.at}"><span>${esc(q)}</span><span>${say(i)}</span></button>`).join('')}</div>` : '<p class="m">None yet.</p>'}</section>`;
}

// What a producer can put on the call screen, from any device that has this page open.
const QUICK = ['Five minutes left', 'Wrap up', 'Slow down', 'Ask them to say more'];
function messages(v) {
  return `<section class="panel"><h2>Message on the call screen</h2>${v.message ? `<div class="iv-row iv-on"><p>${esc(v.message)}</p>${button('ivsay', 'Take it off', '', ' data-text=""')}</div>` : ''}
<form class="iv-say" data-ask="ivmessage"><input class="field" id="iv-message" maxlength="140" autocomplete="off" aria-label="Message" placeholder="Ask about the crash"><button class="b p">Show it</button></form>
<div class="iv-acts">${QUICK.map((t) => button('ivsay', t, '', ` data-text="${t}"`)).join('')}</div>
<p class="m">${v.screen ? 'Your guest never sees it. It stays until you take it off, or until the next question.' : 'The call screen isn’t open, so nobody will see it yet.'}</p></section>`;
}

// Where the call can be: on the device in hand, and on the screen of the machine Studio is on, if it has one.
function ways(data, here) {
  const mine = data.on_this_device, there = data.can_open_screen;
  if (!mine && !there) return `<p>${['iphone', 'android'].includes(here.machine.kind) ? 'Open it in the Studio app itself, on this page.' : 'Open this page on a device that’s on the same Wi-Fi as Studio, and the call can be on that one.'}</p>`;
  const link = mine ? `<a class="b${data.on_prompter ? '' : ' p'}" href="${esc(mine)}" target="_blank" rel="noopener">Open it on this device</a>` : '';
  const screen = !there ? '' : data.on_prompter ? button('ivscreen', 'On the prompter’s screen', 'p', ' data-full="true"') : button('ivscreen', here.here ? 'Open the call screen' : `On ${esc(here.machine.name)}’s screen`, mine ? '' : 'p', ' data-full="true"') + (mine || (here.here && !here.windows) ? '' : button('ivscreen', 'In a window', '', ' data-full="false"'));
  return `<div class="iv-acts">${data.on_prompter ? screen + link : link + screen}</div>${mine?.startsWith('https:') ? '<p class="m">On this device it uses the camera and microphone you have here. Your browser says first that the connection isn’t private, as your guest’s does. Press <strong>Advanced</strong> or <strong>Show details</strong>, then go on.</p>' : ''}${data.on_prompter ? '<p class="m">On the prompter’s screen it starts by itself, over the script, and goes away when the interview is over.</p>' : ''}`;
}

function screenPart(v, data, here) {
  const open = v.screen ? dot('ok', 'The call screen is open') : data.getting_ready ? dot('warn', 'The call screen is open. Press Ready on it.') : `${dot('warn', 'The call screen isn’t open')}<p class="m">It shows your guest and your questions, and it’s what records your side.</p>${ways(data, here)}`;
  return `<section class="panel"><h2>Your side</h2>${open}${switchRow('ivmirror', data.mirror, 'Mirrored for the glass', 'On when you read it through a prompter’s glass.')}${data.multicam ? switchRow('ivcameras', data.cameras, 'Record my cameras too', 'Record starts and stops every camera in Multicam.') : ''}</section>`;
}

// How each end is doing, as its own page says.
const LOW = 24; // frames a second
function health(v) {
  const g = v.guest_health, h = v.host_health, name = esc(v.guest || 'Your guest');
  const end = (who, x) => `<div class="iv-row"><span>${who}</span><span class="m">${x.camera ? x.frames_a_second ? `${Math.round(x.frames_a_second)} frames a second` : 'Camera on' : x.camera_records_itself ? 'Camera records itself' : 'No camera'}, ${!x.microphone ? 'no microphone' : x.muted ? 'muted' : x.too_quiet ? 'too quiet' : 'microphone on'}</span></div>`;
  if (!g && !h) return '';
  return `<section class="panel"><h2>Picture and sound</h2>${h ? end('You', h) : ''}${g ? end(name, g) : ''}
${g?.camera && g.frames_a_second && g.frames_a_second < LOW ? `<p>${name}’s picture is a bit jerky. Cameras do that in low light: ask them to turn a light on, or face a window.</p>` : ''}${h?.too_quiet ? '<p>You sound quiet. Turn your microphone up, or move closer to it.</p>' : ''}${g?.too_quiet ? `<p>${name} sounds quiet. Ask them to move closer.</p>` : ''}</section>`;
}

export const minutes = (from, to) => { const s = Math.max(0, Math.floor((to - from) / 1000)); return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`; };

function during(v, data, ui, here) {
  const name = esc(v.guest || 'Your guest'), rec = v.phase === 'recording', take = v.takes.at(-1);
  if (v.phase === 'invited') return title(esc(v.name), 'Waiting for your guest.') + `<div class="iv"><div>${link(v, data)}</div><div>${screenPart(v, data, here)}${questionList(v, ui)}<div>${button('ivclose', 'Cancel this interview', 'q')}</div></div></div>`;
  const phones = `<p class="m">${v.headphones ? `${name} says they’re wearing headphones.` : `${name} isn’t wearing headphones, so your voice may be in their recording.`}</p>`;
  const main = v.phase === 'knocking' ? `<section class="panel"><h2>${name} is ${v.takes.length ? 'waiting outside' : 'here'}</h2>${v.takes.length ? '' : '<p>They’ve agreed to be recorded.</p>'}${phones}<div class="iv-acts">${button('ivdo', 'Let them in', 'p', ' data-what="letin"')}${v.takes.length ? button('ivend', 'End the interview') : button('ivdo', 'Not now', '', ' data-what="refuse"')}</div></section>`
    : `<section class="panel">${rec ? dot('rec', `Recording <span class="iv-time">${minutes(take.start, v.now)}</span>`) : dot(v.guest_here ? 'ok' : 'warn', v.guest_here ? `${name} is in the call` : `${name} has dropped out. The same link brings them back.`)}
${rec && !v.guest_here ? `<p>${name}’s page isn’t answering. Their device should still be recording, and it’s sent when they’re back.</p>` : ''}${rec && v.stopped ? `<p>${name} stopped their own recording. You still have the call’s sound.</p>` : ''}${rec ? '' : phones}
<div class="iv-acts">${rec ? button('ivdo', 'Stop recording', 'p', ' data-what="stop"') : button('ivdo', v.takes.length ? 'Record again' : 'Record', 'r', ' data-what="record"')}${rec ? '' : button('ivend', 'End the interview') + button('ivdo', 'Send them out', 'q', ' data-what="remove"')}</div></section>`;
  return title(esc(v.name), `With ${name}.`) + `<div class="iv"><div>${main}${v.phase === 'knocking' || v.guest_here ? '' : link(v, data)}${v.phase === 'knocking' ? '' : messages(v)}${questionList(v, ui)}</div><div>${health(v)}${screenPart(v, data, here)}${v.recordings.length ? progress(v, data) : ''}</div></div>`;
}

const WHO = { host: 'Yours', call: 'Copy of the call’s sound' };
function progress(v, data) {
  const over = v.phase === 'over', far = (o) => {
    const of = v.recordings.filter((r) => r.who === o.who && r.take === o.take && !r.replaced && !r.done), made = of.reduce((n, r) => n + r.made, 0);
    return made ? Math.min(99, Math.floor(100 * of.reduce((n, r) => n + r.have, 0) / made)) : 0;
  };
  const rows = data.own.map((o) => {
    const now = !over && v.phase === 'recording' && o.take === v.takes.length, part = far(o);
    const said = { arrived: o.by_hand ? 'Added by you' : o.who === 'guest' ? 'Arrived' : 'Saved', 'cut short': o.who === 'guest' ? 'Arrived, but cut short' : 'Saved, but cut short', 'not arrived': 'Nothing came', coming: now ? 'Coming in' : `${part}%` }[o.state];
    const add = over && o.who === 'guest' && o.state !== 'arrived' ? `<div class="iv-acts">${button('ivadd', 'Add the file from their device', '', ` data-take="${o.take}"`)}</div>` : '';
    return `<div><div class="iv-row"><span>${o.who === 'guest' ? `${esc(v.guest)}’s own` : WHO[o.who]}${v.takes.length > 1 ? `, ${o.take}` : ''}${o.sound_only && o.who !== 'call' ? ', sound only' : ''}</span><span class="m">${said}</span></div>${o.state === 'coming' ? `<div class="iv-bar"><i style="width:${part}%"></i></div>` : ''}${add}</div>`;
  }).join('');
  const lost = over && !v.waiting && data.own.some((o) => o.who === 'guest' && o.state !== 'arrived');
  return `<section class="panel"><h2>Recordings</h2>${rows}${lost ? `<p>What’s missing of ${esc(v.guest)}’s own recording is only in the copy of the call’s sound, with no picture. If they saved it on their device, have them send you the file and add it here.</p>` : ''}<p class="m" role="status" id="iv-adding"></p></section>`;
}

const names = (list) => list.length > 1 ? `${list.slice(0, -1).join(', ')} and ${list.at(-1)}` : list[0];
function after(v, data, ui, here) {
  const again = `<div class="iv-acts">${button('podwho', 'New recording', v.waiting ? '' : 'p')}</div>`;
  if (!v.takes.length) return title(esc(v.name), 'The interview is over. Nothing was recorded.') + again;
  const folder = `<p class="m">In your shoots, in “${esc(data.folder)}”.</p>${here.folders ? `<div class="iv-acts">${button('ivfolder', 'Open the folder')}</div>` : ''}`;
  const pictures = data.own.some((o) => o.who === 'host' && o.sound_only) ? `<p>Only your voice was recorded here. ${v.filmed?.length ? `Your picture is on ${esc(names(v.filmed))}.` : 'If a camera filmed you, your picture is on it.'}</p>` : '';
  const rest = v.waiting ? `<section class="panel"><h2>Still being sent</h2><p>Ask ${esc(v.guest)} to keep their page open. If they closed it, the same link carries on from where it was.</p>${v.away ? v.screen ? '<p>Keep your call screen open too: it takes their recording.</p>' : `${dot('warn', 'Your call screen is closed, and it’s what takes their recording. Open it again.')}${ways(data, here)}` : ''}<div class="iv-acts">${button('ivfinish', 'Finish without the rest', 'q')}</div></section>`
    : `<section class="panel"><h2>${v.synced && data.lined_up ? 'Lined up' : v.synced ? 'Being lined up' : 'Finished'}</h2>${v.synced && data.lined_up ? '<p>AnySync has made the timeline. It’s in the interview’s folder.</p>' : v.synced ? '<p>AnySync is matching the recordings by their sound. This page says when it’s done.</p>'
      : `<p>${v.cameras ? 'Your cameras recorded too. Copy their clips into the interview’s folder, each camera in a folder of its own, then line them all up.' : 'AnySync can line the recordings up by their sound.'}</p>${data.sync_problem ? `<p>${esc(data.sync_problem)}</p>` : ''}<div class="iv-acts">${button('ivsync', 'Line them up', 'p')}</div>`}${pictures}${folder}</section>`;
  return title(esc(v.name), `With ${esc(v.guest)}, ${minutes(0, v.seconds * 1000)}. The interview is over.`) + `<div class="iv"><div>${rest}${again}</div><div>${progress(v, data)}</div></div>`;
}

// A big file, with how far it has got.
function sendFile(url, file, far) {
  return new Promise((ok, no) => {
    const x = new XMLHttpRequest();
    x.open('POST', url);
    x.setRequestHeader('Content-Type', 'application/octet-stream');
    x.upload.onprogress = (e) => e.lengthComputable && far(Math.floor(100 * e.loaded / e.total));
    x.onerror = () => no(new Error('The connection went. Try again.'));
    x.onload = () => { let said = {}; try { said = JSON.parse(x.responseText); } catch { /* no words */ } if (x.status === 200) ok(); else no(new Error(said.error || 'Something went wrong. Try again.')); };
    x.send(file);
  });
}

export function interviewActions({ ui, call, refresh, show, say, data }) {
  const post = async (path, send) => { try { const { url } = await call(`/api/interview${path}`, send); if (url) visit(url); return true; } catch (e) { say(e.message); return false; } finally { await refresh(); } };
  const lines = (text) => text.split('\n').map((x) => x.trim()).filter(Boolean);
  return {
    does: {
      ivmeet: () => { ui.meet = true; show(); },
      ivmeetback: () => { ui.meet = false; show(); },
      ivaway: (d) => { ui.away = d.on === 'true'; show(); },
      ivdo: (d) => post('/do', { do: d.what }),
      ivend: () => { if (confirm('End the interview? What’s left of the recordings is still sent.')) return post('/do', { do: 'end' }); },
      ivclose: () => { if (confirm('Cancel this interview? Its link stops working.')) return post('/do', { do: 'close' }); },
      ivfinish: () => { if (confirm('Finish without the rest? What has arrived is kept, and the guest’s link stops working.')) return post('/do', { do: 'finish' }); },
      ivask: (d) => post('/do', { do: 'question', at: Number(d.at) }),
      ivsay: (d) => post('/do', { do: 'message', text: d.text }),
      ivedit: () => { ui.ivEdit = !ui.ivEdit; show(); },
      ivscreen: (d) => post('/screen', { fullscreen: d.full === 'true' }),
      ivmirror: () => post('/settings', { mirror: !data().mirror }),
      ivcameras: () => post('/settings', { cameras: !data().cameras }),
      ivfolder: () => post('/folder', {}),
      ivadd: (d) => {
        if (ui.sending) return;
        const pick = Object.assign(document.createElement('input'), { type: 'file', accept: 'video/*,audio/*,.mp4,.mov,.m4a,.wav,.webm,.mkv' });
        pick.addEventListener('change', async () => {
          const file = pick.files[0], tell = (text) => { const p = document.getElementById('iv-adding'); if (p) p.textContent = text; };
          if (!file) return;
          ui.sending = true;
          tell('Adding it');
          try { await sendFile(`/api/interview/added?${new URLSearchParams({ take: d.take, name: file.name })}`, file, (n) => tell(`Adding it, ${n}%`)); say('Added. It takes the place of what had come before.'); } catch (e) { say(e.message); } finally { ui.sending = false; await refresh(); }
        });
        pick.click();
      },
      ivsync: () => post('/sync', {}),
    },
    sent(id, form) {
      if (id === 'interview') {
        post('/invite', { name: form.elements['iv-name'].value, host: form.elements['iv-host'].value, questions: lines(form.elements['iv-questions'].value), away: anywhere(data(), ui) }).then((ok) => { if (ok) { ui.who = ''; ui.ivEdit = false; show(); } });
        return true;
      }
      if (id === 'ivmeeting') {
        const key = form.elements['iv-key'].value.trim();
        if (!key || ui.making) return true;
        ui.making = true;
        show();
        post('/meeting', { key }).then((ok) => { ui.making = false; if (ok) { ui.meet = false; ui.away = true; say(data().meeting.relay ? 'The meeting point is ready.' : 'The meeting point is ready, without the relay.'); } show(); });
        return true;
      }
      if (id === 'ivmessage') {
        const field = form.elements['iv-message'], text = field.value.trim();
        if (text) { field.value = ''; post('/do', { do: 'message', text }).then((ok) => { const now = document.getElementById('iv-message'); if (!ok && now && !now.value) now.value = text; }); }
        return true;
      }
      if (id !== 'ivquestions') return false;
      post('/do', { do: 'questions', questions: lines(form.elements['iv-edit'].value) }).then((ok) => { if (ok) { ui.ivEdit = false; show(); } });
      return true;
    },
  };
}
