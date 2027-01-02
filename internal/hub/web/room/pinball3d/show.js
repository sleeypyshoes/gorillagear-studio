// The pinball machine as something to look at in the room: the glowing 3D cabinet, running its attract show, silent.
// Playing happens in the top-down game (../pinball/), which the room opens over itself.
import { makeMachine } from './machine.js';
import art from './art/sheet.js';
const picture = src => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok(i); i.onerror = no; i.src = src; });
export async function loadMachine({ calm = false } = {}) {
  const base = new URL('.', import.meta.url).href;
  const [sheet, jungle] = await Promise.all([picture(base + 'art/sheet.webp'), picture(base + 'art/jungle.png').catch(() => null)]);
  const pics = {}; await Promise.all(['board', 'glass', 'side'].map(n => picture(base + `art/${n}.png`).then(i => { pics[n] = i; }).catch(() => {})));
  const m = makeMachine({ sheet, art, sound: null, store: null, calm, backdrop: jungle, pics, onPrize: null });
  return { root: m.root, update: m.update };
}
