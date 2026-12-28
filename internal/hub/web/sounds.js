// The Sounds tab of the Editor page: the stock that comes with Studio and the person's own, to listen to, with what each may be used
// for (internal/hub/sounds.go). An AI finds the same ones with find_sounds.
import { icon } from './art.js';
import { button, minutes, title } from './interview.js';
import { esc } from './page.js';

const ABOUT = 'Listen, and see what each may be used for. Your AI can search these too, and tries yours first.';
const PAGE = 40, SLOW = 250;
const KINDS = [['', 'All'], ['effect', 'Sound effects'], ['music', 'Music']];
const TAKES = '.wav,.aif,.aiff,.mp3,.flac,.m4a';
const shape = (inner) => `<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">${inner}</svg>`;
const PLAY = shape('<path d="M7 4.5v15l12.5-7.5z"/>'), STOP = shape('<rect x="6" y="6" width="12" height="12" rx="1.5"/>');
const long = (s) => (!s ? '' : s < 10 ? `${s.toFixed(1)} s` : minutes(0, Math.round(s) * 1000));
const many = (n, one) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`;

export const soundsState = () => ({ find: '', kind: '', most: PAGE, got: null, playing: '', noting: '', problem: '' });

/** What it may be used for. Only the ones with no conditions at all get the tick. */
function licence(s) {
  const from = [s.maker && !/^not /.test(s.maker) ? s.maker : '', s.source].filter(Boolean).map(esc).join(', ');
  const made = s.link ? `<a href="${esc(s.link)}" target="_blank" rel="noopener">${from || 'Where it’s from'}</a>` : from;
  if (s.free) return `<p class="iv-state n sm"><span class="oktick">${icon.tick}</span><span>Free for anything, ${esc(s.licence)}${made ? `. ${made}` : ''}</span></p>`;
  const said = s.licence !== 'Not noted';
  return `<p class="iv-state n sm"><i${said ? '' : ' class="warn"'}></i><span>${said ? `You noted: ${esc(s.licence)}` : 'Licence not noted. Check before you publish'}${made ? `. ${made}` : ''}</span></p>`;
}

const row = (s, playing) => `<div class="snd" id="snd-${s.id}"><button class="b snd-play" data-do="sndplay" data-to="${s.id}" aria-pressed="${playing}" aria-label="${playing ? 'Stop' : 'Play'} ${esc(s.title)}">${playing ? STOP : PLAY}</button>
<div class="pj-words"><h3>${esc(s.title)}</h3><p class="m">${esc([s.group, (s.about || '').split(/(?<=\.) /)[0]].filter(Boolean).join('. '))}</p>${licence(s)}</div><span class="iv-time m">${long(s.seconds)}</span></div>`;

function group(name, list, total, none, ui) {
  return `<section class="panel"><div class="iv-row"><h2>${name}</h2><span class="m">${total ? total.toLocaleString() : ''}</span></div>${list.length ? `<div class="snds">${list.map((s) => row(s, ui.playing === s.id)).join('')}</div>` : `<p class="m">${none}</p>`}${total > list.length ? `<div class="iv-acts">${button('sndmore', 'Show more')}</div>` : ''}</section>`;
}

function folders(got, ui, windows) {
  const one = (f) => {
    const name = f.given ? 'Added to Studio' : esc(f.path), count = f.gone ? 'Can’t be found right now. Is the drive plugged in?' : f.count || !got.looking ? `${many(f.count, 'sound')}${f.full ? ', and more than Studio looks at' : ''}` : 'Looking through it';
    if (f.given && !f.count) return '';
    const noted = `<p class="m">${f.licence ? `You noted: ${esc(f.licence)}` : 'Licence not noted'}</p>`;
    const acts = !got.change ? '' : `<div class="iv-acts">${button('sndnote', f.licence ? 'Change the note' : 'Note the licence', '', ` data-to="${esc(f.path)}"`)}${f.given ? '' : button('snddrop', 'Take it off', 'q', ` data-to="${esc(f.path)}"`)}</div>`;
    const say = ui.noting === f.path ? `<form class="iv-say" data-ask="sndnote"><input class="field" name="licence" maxlength="200" autocomplete="off" aria-label="What may they be used for?" placeholder="Such as: bought from Artlist" value="${esc(f.licence || '')}"><button class="b p">Save</button></form>` : acts;
    return `<div class="snd-folder"><p><b>${name}</b></p><p class="m">${count}</p>${noted}${say}</div>`;
  };
  const list = got.folders.map(one).join('');
  const choose = got.change ? `<form data-ask="sndfolder" class="snd-form"><h3>Keep up with a folder</h3><p class="m">Your files stay where they are. New ones in it show up here by themselves.</p>
<input class="field" name="folder" autocomplete="off" aria-label="Folder" placeholder="${windows ? 'D:\\Sounds' : '~/Music/Sounds'}">
<input class="field" name="licence" maxlength="200" autocomplete="off" aria-label="What may they be used for? Optional" placeholder="Licence, such as: bought from Artlist (optional)"><button class="b">Add the folder</button></form>` : `<p class="m">Folders are chosen on ${esc(got.machine)} itself.</p>`;
  return `<section class="panel" id="snd-own"><h2>Add your own</h2><p class="m">Or tell Claude, or whichever AI you use with Studio, which file or folder on this computer to add.</p>
<div class="iv-on snd-files"><label class="b p wide" for="snd-files">Add sound files</label><input type="file" id="snd-files" class="unseen" multiple accept="${TAKES}"></div>${list && `<div class="snd-folders">${list}</div>`}${choose}</section>`;
}

export function soundsPage({ ui, here, other, within }) {
  const s = ui.snd, got = s.got;
  const head = `${within ? `<p class="m">${ABOUT}</p>` : title('Sounds and music', ABOUT)}${other ? `<p class="m">These are on this machine. Your edit is on ${esc(other)}, which has its own.</p>` : ''}`;
  if (s.problem) return `${head}<p>${esc(s.problem)}</p>${button('sndagain', 'Try again')}`;
  if (!got) return `${head}<p class="m">Getting the sounds.</p>`;
  const none = s.find || s.kind ? 'Nothing like that. Try another word.' : '';
  const yours = got.own_total || got.looking || s.find || s.kind ? group('Yours', got.own, got.own_total, got.looking ? 'Looking through your folders.' : none, s) : '';
  return `${head}<div class="snd-find"><input class="field" type="search" id="snd-find" data-snd="find" autocomplete="off" aria-label="Find a sound" placeholder="What’s it like? Try: old door" value="${esc(s.find)}">
<div class="seg" role="group" aria-label="Kind">${KINDS.map(([id, name]) => `<button class="b" data-do="sndkind" data-to="${id}" aria-pressed="${s.kind === id}">${name}</button>`).join('')}</div></div>
<div class="iv"><div>${yours}${group('Comes with Studio', got.stock, got.stock_total, s.kind === 'music' && !s.find ? 'No music comes with Studio yet. Add a folder of yours.' : none, s)}</div><div>${folders(got, s, here?.machine.kind === 'windows')}</div></div>`;
}

export function soundsActions({ ui, call, show, say, open }) {
  const s = ui.snd = soundsState();
  let typing = 0, asked = 0, later = 0;
  const player = new Audio();
  const quiet = () => { player.pause(); player.removeAttribute('src'); if (s.playing) { s.playing = ''; show(); } };
  player.addEventListener('ended', quiet);
  player.addEventListener('timeupdate', () => { if (!open()) quiet(); }); // the person went to another page
  async function load() {
    const mine = ++asked;
    clearTimeout(later);
    try {
      const got = await call(`/api/sounds?${new URLSearchParams({ find: s.find, kind: s.kind, most: s.most })}`);
      if (mine !== asked) return; // a newer one is on its way
      Object.assign(s, { got, problem: '' });
      if (got.looking && open()) later = setTimeout(load, 2000);
    } catch (e) { if (mine === asked) s.problem = e.message; }
    if (open()) show();
  }
  const change = async (what, done) => {
    try { await call('/api/sounds', what); if (done) say(done); s.noting = ''; await load(); return true; } catch (e) { say(e.message); return false; }
  };
  async function add(files) {
    let good = 0, wrong = '';
    for (const [i, file] of files.entries()) {
      say(files.length > 1 ? `Adding ${i + 1} of ${files.length}` : `Adding ${file.name}`);
      try {
        const res = await fetch(`/api/sounds/add?name=${encodeURIComponent(file.name)}`, { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: file });
        if (!res.ok) throw new Error((await res.json()).error);
        good++;
      } catch (e) { wrong = e.message || `${file.name} couldn’t be added.`; }
    }
    say(wrong ? (good ? `Added ${good}. ${wrong}` : wrong) : good === 1 ? 'Added' : `Added ${good}`);
    await load();
  }
  return {
    load,
    leave: quiet,
    does: {
      sndplay: async (d) => {
        if (s.playing === d.to) return quiet();
        s.playing = d.to;
        player.src = `/api/sounds/file/${encodeURIComponent(d.to)}`;
        show();
        player.play().catch((e) => { if (e.name === 'AbortError' || s.playing !== d.to) return; quiet(); say('This browser can’t play that one. It may still work in your editing app.'); });
      },
      sndkind: (d) => { Object.assign(s, { kind: d.to, most: PAGE }); show(); return load(); },
      sndmore: () => { s.most += 100; return load(); },
      sndagain: load,
      sndnote: (d) => { s.noting = d.to; show(); document.querySelector('[data-ask=sndnote] input')?.focus(); },
      snddrop: (d) => { if (confirm('Take this folder off the list? Nothing in it is changed or deleted.')) return change({ do: 'drop', folder: d.to }, 'Taken off the list'); },
    },
    typing(field) {
      if (field.dataset.snd !== 'find') return;
      Object.assign(s, { find: field.value, most: PAGE });
      clearTimeout(typing);
      typing = setTimeout(load, SLOW);
    },
    changed(field) {
      if (field.id !== 'snd-files' || !field.files.length) return;
      const files = [...field.files];
      field.value = '';
      add(files);
    },
    sent(id, form) {
      if (id !== 'sndfolder' && id !== 'sndnote') return false;
      const words = (name) => form.elements[name]?.value.trim() || '';
      if (id === 'sndnote') change({ do: 'note', folder: s.noting, licence: words('licence') }, 'Noted');
      else if (words('folder')) change({ do: 'folder', folder: words('folder'), licence: words('licence') }, 'Added').then((ok) => { if (ok) form.reset(); });
      return true;
    },
  };
}
