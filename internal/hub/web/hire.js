// Quiet ways to GORILLAGEAR's own hire: a line in the menu and in Settings, This machine, and one on Home where another camera would have
// helped. They are links and nothing else: nothing is fetched, counted or sent. One switch in Settings, This machine turns them all off.
import { icon } from './art.js';

// QR is ADDRESS, drawn. Change both together: python3 -c "import segno; print(segno.make('<address>', error='m', micro=False).svg_inline())"
const ADDRESS = 'https://gorillagear.uk/studio/#kit', SHOWN = 'gorillagear.uk/studio';
const QR = 'M0 0h7M9 0h3M13 0h3M18 0h1M20 0h1M22 0h7M0 1h1M6 1h1M8 1h2M11 1h2M15 1h1M17 1h1M20 1h1M22 1h1M28 1h1M0 2h1M2 2h3M6 2h1M8 2h2M11 2h2M14 2h1M16 2h1M19 2h1M22 2h1M24 2h3M28 2h1M0 3h1M2 3h3M6 3h1M8 3h1M12 3h1M14 3h4M19 3h2M22 3h1M24 3h3M28 3h1M0 4h1M2 4h3M6 4h1M9 4h3M13 4h3M19 4h2M22 4h1M24 4h3M28 4h1M0 5h1M6 5h1M12 5h3M17 5h2M20 5h1M22 5h1M28 5h1M0 6h7M8 6h1M10 6h1M12 6h1M14 6h1M16 6h1M18 6h1M20 6h1M22 6h7M8 7h2M11 7h3M20 7h1M0 8h1M6 8h1M8 8h2M11 8h2M14 8h2M17 8h1M20 8h3M25 8h3M1 9h1M3 9h1M5 9h1M8 9h1M10 9h3M14 9h1M16 9h1M19 9h1M23 9h2M26 9h2M1 10h1M3 10h6M12 10h1M15 10h1M22 10h3M0 11h1M7 11h3M12 11h1M14 11h1M16 11h1M18 11h3M25 11h1M0 12h1M2 12h2M5 12h2M8 12h2M13 12h3M20 12h1M22 12h2M28 12h1M0 13h1M2 13h2M5 13h1M7 13h2M10 13h7M19 13h1M22 13h3M27 13h2M0 14h1M4 14h1M6 14h1M8 14h2M11 14h1M13 14h4M22 14h1M25 14h2M0 15h1M4 15h2M7 15h4M13 15h2M16 15h1M19 15h2M22 15h1M24 15h1M26 15h1M28 15h1M0 16h1M2 16h1M5 16h2M8 16h2M14 16h1M17 16h1M20 16h1M23 16h1M25 16h2M0 17h1M2 17h2M5 17h1M7 17h1M12 17h1M15 17h2M18 17h3M22 17h3M26 17h3M0 18h2M3 18h2M6 18h1M8 18h2M11 18h1M13 18h3M17 18h1M19 18h1M21 18h2M25 18h1M28 18h1M0 19h1M4 19h1M7 19h2M10 19h3M14 19h2M18 19h1M21 19h1M23 19h1M0 20h1M4 20h3M9 20h1M12 20h1M17 20h1M20 20h5M26 20h3M8 21h4M13 21h1M15 21h1M17 21h2M20 21h1M24 21h2M0 22h7M10 22h7M18 22h3M22 22h1M24 22h3M0 23h1M6 23h1M9 23h2M13 23h1M15 23h1M19 23h2M24 23h1M28 23h1M0 24h1M2 24h3M6 24h1M11 24h1M13 24h1M15 24h2M19 24h7M27 24h2M0 25h1M2 25h3M6 25h1M11 25h2M15 25h1M17 25h3M21 25h1M25 25h2M28 25h1M0 26h1M2 26h3M6 26h1M9 26h1M12 26h1M14 26h4M19 26h1M21 26h7M0 27h1M6 27h1M9 27h4M14 27h2M21 27h3M25 27h2M28 27h1M0 28h7M8 28h1M10 28h2M13 28h2M17 28h3M22 28h3M26 28h1';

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

export const hirePage = () => `<section class="sec-say"><svg class="qr" viewBox="-4 -4 37 37" role="img" aria-label="A QR code for ${SHOWN}"><path fill="#fff" d="M-4-4h37v37h-37z"/><path stroke="#000" d="${QR}" transform="translate(0 .5)"/></svg><h1 class="j">Hire kit from GORILLAGEAR</h1><p class="m">Cameras, lenses, audio and drones, in London. Scan this with your phone, or go to <strong>${SHOWN}</strong>.</p></section>`;
