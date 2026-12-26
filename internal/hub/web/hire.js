// Quiet ways to GORILLAGEAR's own hire: a line in the menu and in Settings, About, and one on Home where another camera would have
// helped. They are links and nothing else: nothing is fetched, counted or sent. One switch in Settings, About turns them all off.
import { icon } from './art.js';

// QR is ADDRESS, drawn. Change both together: python3 -c "import segno; print(segno.make('<address>', error='m', micro=False).svg_inline())"
const ADDRESS = 'https://gorillagear.uk/#book', SHOWN = 'gorillagear.uk';
const QR = 'M0 0h7M8 0h1M12 0h1M14 0h2M18 0h3M22 0h7M0 1h1M6 1h1M9 1h1M13 1h1M16 1h3M20 1h1M22 1h1M28 1h1M0 2h1M2 2h3M6 2h1M9 2h2M12 2h1M14 2h2M18 2h3M22 2h1M24 2h3M28 2h1M0 3h1M2 3h3M6 3h1M9 3h1M11 3h2M17 3h1M19 3h2M22 3h1M24 3h3M28 3h1M0 4h1M2 4h3M6 4h1M8 4h2M13 4h1M15 4h1M17 4h4M22 4h1M24 4h3M28 4h1M0 5h1M6 5h1M8 5h1M10 5h1M15 5h1M17 5h2M20 5h1M22 5h1M28 5h1M0 6h7M8 6h1M10 6h1M12 6h1M14 6h1M16 6h1M18 6h1M20 6h1M22 6h7M10 7h2M13 7h2M16 7h1M19 7h2M1 8h7M9 8h5M15 8h2M18 8h2M23 8h2M28 8h1M0 9h6M7 9h2M11 9h1M13 9h3M17 9h6M24 9h1M28 9h1M0 10h2M6 10h1M9 10h1M12 10h1M16 10h1M18 10h1M20 10h4M25 10h1M3 11h1M5 11h1M11 11h1M15 11h2M19 11h4M25 11h1M27 11h1M0 12h3M5 12h2M10 12h1M14 12h2M17 12h1M19 12h1M21 12h1M23 12h1M25 12h4M3 13h2M7 13h1M9 13h1M11 13h1M13 13h2M16 13h1M18 13h5M24 13h2M27 13h2M0 14h2M4 14h3M9 14h3M13 14h1M18 14h1M20 14h1M22 14h2M0 15h1M2 15h2M5 15h1M8 15h3M12 15h2M16 15h1M18 15h3M22 15h1M24 15h2M0 16h3M5 16h2M9 16h1M12 16h1M14 16h2M18 16h1M21 16h1M25 16h2M0 17h2M3 17h3M7 17h1M9 17h1M11 17h2M15 17h10M27 17h2M0 18h1M3 18h2M6 18h1M9 18h3M22 18h3M26 18h1M0 19h1M4 19h1M7 19h3M11 19h1M13 19h1M16 19h1M18 19h2M22 19h3M27 19h1M0 20h1M4 20h3M10 20h3M14 20h1M17 20h1M20 20h5M26 20h1M28 20h1M8 21h2M12 21h1M16 21h3M20 21h1M24 21h2M27 21h2M0 22h7M8 22h1M10 22h3M15 22h3M19 22h2M22 22h1M24 22h1M0 23h1M6 23h1M8 23h4M13 23h1M15 23h1M17 23h4M24 23h2M28 23h1M0 24h1M2 24h3M6 24h1M8 24h1M10 24h3M14 24h3M20 24h7M0 25h1M2 25h3M6 25h1M8 25h1M10 25h2M15 25h1M17 25h5M23 25h1M25 25h2M0 26h1M2 26h3M6 26h1M8 26h1M10 26h2M13 26h1M15 26h2M19 26h6M26 26h2M0 27h1M6 27h1M8 27h1M11 27h1M14 27h2M18 27h1M20 27h2M24 27h2M27 27h1M0 28h7M9 28h2M15 28h1M17 28h1M19 28h1M22 28h1M24 28h3';

// A Pi's own screen is often only this page, with no way back from another, so there the address is shown instead of opened.
const kept = (here) => here.here && here.machine.kind === 'pi';
const way = (here, look, words, label = '') => (kept(here) ? `<button class="${look}" data-do="page" data-to="hire"${label}>${words}</button>`
  : `<a class="${look}" href="${ADDRESS}" target="_blank" rel="noopener"${label}>${words}</a>`);

/** Off while anything is recorded or a script runs, on either machine. */
export const mayHire = (here, list) => !!here.hire && !list.some((m) => m.apps.some((a) => a.busy.length));

export const hireItem = (here, page) => way(here, 'ri hire', `${icon.hire}<span>Hire kit</span>`, ` aria-label="Hire kit from GORILLAGEAR"${page === 'hire' ? ' aria-current="page"' : ''}`);

export const hireRows = (here, row) => (here.hire ? row('Hire kit from GORILLAGEAR', 'Cameras, lenses, audio and drones, in London.', way(here, 'b', kept(here) ? 'Show the address' : 'See the kit')) : '')
  + row('Hire links', 'In the menu, here, and on Home after a shoot with one camera. Never while you film.', `<button class="sw" data-do="hire" aria-pressed="${here.hire}" aria-label="Hire links"><span class="track"></span><span class="swt">${here.hire ? 'On' : 'Off'}</span></button>`);

/** Under a finished shoot that had one camera. */
export function hireHint(here, shoot, status) {
  const over = ['ready', 'check', 'upload', 'filmed'].includes(status);
  if (!over || shoot.devices.filter((d) => d.kind === 'camera').length !== 1) return '';
  return `<p class="m hint">Need another camera? ${way(here, 'to', 'Hire one in London')}<button class="to m" data-do="hire">Hide</button></p>`;
}

export const hirePage = () => `<section class="sec-say"><svg class="qr" viewBox="-3 -3 35 35" role="img" aria-label="A QR code for ${SHOWN}"><path fill="#fff" d="M-3-3h35v35h-35z"/><path stroke="#000" d="${QR}" transform="translate(0 .5)"/></svg><h1 class="j">Hire kit from GORILLAGEAR</h1><p class="m">Cameras, lenses, audio and drones, in London. Scan this with your phone, or go to <strong>${SHOWN}</strong>.</p></section>`;
