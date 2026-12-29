// How Claude behaves: how much it says, whether it speaks during a recording, and the person's own instructions, for every
// chat and for one project. A row in Settings, Accounts and AI, a page of its own, and one for each project. See behave.go.
import { esc } from './page.js';

const SAY = {
  brief: ['Does it, says it’s done, and tells you if something went wrong. Never repeats what you asked.', 'Done.', 'Not yet. Camera B’s battery is at 8%.'],
  chatty: ['Tells you what it did and why, and what it would do next.', 'Evening glow is on, all eight lights. It’s darker than the last look, so check your exposure before you start.', 'Not yet. Camera B’s battery is at 8%, so I’d swap it now. The microphone sounds good, the script is up, and the other camera is ready.'],
};
const TAKE = { silent: 'It still does what you ask, without a word. It can speak again once you stop.', answers: 'It speaks only when you speak to it. Wear headphones, or its voice goes into the recording.' };
const NAMES = { '': 'Usual', brief: 'Brief', chatty: 'Chatty', silent: 'Silent', answers: 'Answers me' };
const TITLE = 'How Claude behaves', MOST = 2000;
const back = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 5l-7 7 7 7"/></svg>';
const capital = (s) => s && s[0].toUpperCase() + s.slice(1);

/** How it stands, in a line, for the row in Accounts and AI. */
export const behaveSay = (b) => `${NAMES[b.talk]}. ${b.take === 'silent' ? 'Silent while you record' : 'Answers you while you record'}.${b.words ? ' Your own instructions too.' : ''}`;
const differs = (p) => capital([p.talk, p.take && (p.take === 'silent' ? 'silent while you record' : 'answers you while you record'), p.words && 'its own instructions'].filter(Boolean).join(', '));

function pill(name, what, of, all, now, off) {
  return `<div class="bh-pill n${all.length}" role="group" aria-label="${name}"><i style="transform:translateX(${all.indexOf(now) * 100}%)"></i>${all.map((id) => `<button data-do="bhpick" data-of="${esc(of)}" data-what="${what}" data-to="${id}" aria-pressed="${id === now}"${off}>${NAMES[id]}</button>`).join('')}</div>`;
}
const section = (name, control, hint, more = '') => `<section class="bh-sec"><div class="bh-top"><h2>${name}</h2>${control}</div><p class="m">${hint}</p>${more}</section>`;
const words = (of, label, text, hint, under, ui, off) => `<section class="bh-sec"><div class="bh-top"><label for="bh-words">${label}</label>${ui.behaveSaved === of ? '<span class="bh-saved" role="status">Saved</span>' : ''}</div><textarea class="field" id="bh-words" data-of="${esc(of)}" maxlength="${MOST}" placeholder="${hint}"${off}>${esc(text)}</textarea><p class="m">${under}</p></section>`;
const head = (to, title, say) => `<button class="bh-back" data-do="bhback">${back}${to}</button><div class="set-hd"><h2 class="j">${title}</h2><p class="m">${say}</p></div>`;

/** The page that is open: for every chat, or for one project. c is what /api/connector said. */
export function behavePage(c, ui, projects) {
  const { at, from } = ui.behave, b = c?.behave, usual = at === 'how';
  const of = usual ? '' : at, own = !usual && b?.projects.find((p) => p.id === at) || {};
  const name = own.name || projects?.projects?.find((p) => p.id === at)?.name || 'This project';
  const top = usual ? head('Accounts and AI', TITLE, 'Set it once, and every chat starts this way.')
    : head(from === 'how' ? TITLE : 'Projects', esc(name), 'How Claude behaves while you’re working on this project.');
  if (!b) return `<div class="bh" id="behave">${top}${c?.error ? `<p>${esc(c.error)}</p>` : ''}</div>`;
  const off = c.can_change ? '' : ' disabled', why = c.can_change ? '' : `<p>${esc(c.why)}</p>`;
  if (usual) {
    const [hint, first, second] = SAY[b.talk];
    const talk = `<dl class="bh-talk"><dt>You</dt><dd>Put the evening look on.</dd><dt>Claude</dt><dd class="a">${first}</dd><dt>You</dt><dd>Are we ready to record?</dd><dt>Claude</dt><dd class="a">${second}</dd></dl>`;
    const list = b.projects.map((p) => `<div class="bh-line"><b>${esc(p.name)}</b><span class="m">${differs(p)}</span><button class="b" data-do="bhproject" data-id="${esc(p.id)}" data-from="how" aria-label="Change ${esc(p.name)}">Change</button></div>`).join('');
    return `<div class="bh" id="behave">${top}${why}${section('How much it says', pill('How much it says', 'talk', '', ['brief', 'chatty'], b.talk, off), hint, talk)}`
      + section('While you’re recording', pill('While you’re recording', 'take', '', ['silent', 'answers'], b.take, off), TAKE[b.take])
      + words('', 'Your own instructions', b.words || '', 'Camera A is always the wide one.', 'Or say it to Claude: “From now on, always do two takes.” It writes it here, where you can change it.', ui, off)
      + `<section class="bh-sec"><h2>Projects that are different</h2>${list || '<p class="m">None yet. In Projects, press the three dots on one and choose How Claude behaves.</p>'}</section></div>`;
  }
  const t = own.talk || '', k = own.take || '', say = (mine, all) => (mine ? '' : `Your usual is ${NAMES[all]}. `);
  return `<div class="bh" id="behave">${top}${why}${section('How much it says', pill('How much it says', 'talk', of, ['', 'brief', 'chatty'], t, off), say(t, b.talk) + SAY[t || b.talk][0])}`
    + section('While you’re recording', pill('While you’re recording', 'take', of, ['', 'silent', 'answers'], k, off), say(k, b.take) + TAKE[k || b.take])
    + words(of, 'Only for this project', own.words || '', 'The guest is called Sam. Keep the tally of questions left.', 'Added to your own instructions, which still count here.', ui, off)
    + (c.can_change && differs(own) ? `<div><button class="b" data-do="bhusual" data-id="${esc(of)}">Go back to usual</button></div>` : '') + '</div>';
}

export function behaveActions({ ui, call, refresh, show, say, data, projects }) {
  const typed = new Map(), known = new Map(); // what isn't saved yet, and what the hub had when the box was last filled, by project
  let clock = 0, tick = 0, settled = 0;
  const top = () => { show(); refresh(); scrollTo(0, 0); };

  // The page has it at once, and the hub's answer after that
  function now(of, change) {
    const b = data()?.behave;
    if (!b) return;
    if (!of) { Object.assign(b, change); return; }
    let p = b.projects.find((x) => x.id === of);
    if (!p) b.projects.push(p = { id: of, name: projects()?.projects?.find((x) => x.id === of)?.name || '' });
    Object.assign(p, change);
    if (!p.talk && !p.take && !p.words) b.projects = b.projects.filter((x) => x !== p);
  }
  async function send(of, change) {
    now(of, change);
    show();
    settled = Date.now() + 2500; // an answer that was on its way already is older than this
    try { await call('/api/connector/behave', { project: of, ...change }); return true; } catch (e) { say(e.message); settled = 0; await refresh(); return false; }
  }
  async function keep() {
    clearTimeout(clock);
    for (const [of, text] of [...typed]) {
      if (!await send(of, { words: text.trim() })) continue; // what was typed stays in the box
      if (typed.get(of) === text) typed.delete(of);
      known.set(of, text);
      ui.behaveSaved = of;
      show();
      clearTimeout(tick);
      tick = setTimeout(() => { ui.behaveSaved = null; show(); }, 2000);
    }
  }

  return {
    does: {
      bhhow: () => { ui.behave = { at: 'how' }; top(); },
      bhproject: (d) => { ui.behave = { at: d.id, from: d.from || 'projects' }; top(); },
      bhback: () => { const { at, from } = ui.behave; ui.behave = at !== 'how' && from === 'how' ? { at: 'how' } : null; top(); },
      bhpick: (d) => send(d.of, { [d.what]: d.to }),
      bhusual: (d) => { typed.delete(d.id); return send(d.id, { talk: '', take: '', words: '' }); },
    },
    /** What the hub said last, unless it said it before the last change got there. */
    fresh: (was, said) => { if (was?.behave && said?.behave && Date.now() < settled) said.behave = was.behave; return said; },
    typing(box) {
      if (box.id !== 'bh-words') return;
      typed.set(box.dataset.of, box.value);
      clearTimeout(clock);
      clock = setTimeout(keep, 800);
    },
    changed(box) { if (box.id === 'bh-words' && typed.size) keep(); },
    /** Fills the box when its words changed somewhere else, such as by Claude, but never over what is being typed. */
    drawn() { // a space at the end, before the next word, isn't kept by the hub and is no difference
      const box = document.getElementById('bh-words'), b = data()?.behave;
      if (!box || !b) return;
      const { of } = box.dataset, text = (of ? b.projects.find((p) => p.id === of)?.words : b.words) || '';
      if (!typed.has(of) && box.value.trim() !== text && (box !== document.activeElement || box.value === known.get(of))) box.value = text;
      if (!typed.has(of) && box.value.trim() === text) known.set(of, box.value);
    },
  };
}
