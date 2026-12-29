// Every drawing in the hub: small controls are lines, and the things themselves are pixel art, all on one sheet (pixels.png).
// The sheet is squares of 16, 26 to a row. Row 0 is PICTURES, row 1 is the same in pale for a purple ground (hub.css picks),
// and each row after that is one that moves.
const PICTURES = ['home', 'projects', 'interview', 'prompter', 'cameras', 'lights', 'sync', 'plugins', 'settings', 'laptop', 'box', 'card', 'edit', 'bag', 'parcel',
  'tick', 'warn', 'cloud', 'phone', 'tablet', 'handheld', 'folder', 'script', 'sound', 'recording', 'lock'];
const MOVING = { sync: [2, 6, 1.1], reel: [3, 4, 0.6], cameras: [4, 2, 1.2], connect: [5, 6, 1.5], prompter: [6, 9, 2.7] }; // row, frames, seconds

/** A picture, drawn size times over, so its pixels stay square. */
export function px(name, size = 2, moves = false) {
  const [row, frames, seconds] = moves ? MOVING[name] : [];
  const place = moves ? `--x:0;--y:${row};--n:${frames};--s:${seconds}s` : `--x:${PICTURES.indexOf(name)};--y:0`;
  return `<span class="px${moves ? ' moves' : ''}" style="${place}${size === 2 ? '' : `;--k:${size}`}" aria-hidden="true"></span>`;
}

const line = (size, inner, width = 2) => `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" style="flex:none">${inner}</svg>`;

export const logo = `<svg class="wordmark" viewBox="0 31.48 835.98 99.98" fill="currentColor" role="img" aria-label="GORILLAGEAR"><path d="M68.42,75.87h48.05c-.2,10.5-1.83,19.73-4.91,27.69-3.91,10.25-10.65,18.02-20.21,23.29-7.86,4.39-16.65,6.59-26.37,6.59-13.92,0-25.42-4.1-34.5-12.3-10.21-9.18-15.31-21.51-15.31-36.99,0-9.33,2.05-18.04,6.15-26.15,5.03-9.96,12.4-17.46,22.12-22.49,7.76-4.05,16.55-6.08,26.37-6.08,12.79,0,23.49,3.61,32.08,10.84,2.93,2.49,5.31,5.07,7.14,7.73,1.83,2.66,3.7,6.24,5.6,10.73l-21.97,8.57c-4.83-10.89-12.62-16.33-23.36-16.33-8.35,0-14.99,3.05-19.92,9.16-2.54,3.08-4.54,6.74-6.01,10.99s-2.2,8.45-2.2,12.6c0,7.28,1.95,13.4,5.86,18.38,2.34,2.93,5.32,5.24,8.94,6.92,3.61,1.68,7.45,2.53,11.5,2.53,5.47,0,10.18-1.43,14.14-4.29s6.47-6.65,7.54-11.39h-23.22l2.49-20ZM166.51,29.43c13.77,0,25.2,3.54,34.28,10.62,7.03,5.42,12.08,12.45,15.16,21.09,1.95,5.42,2.93,11.38,2.93,17.87,0,5.96-.96,11.99-2.89,18.09-1.93,6.1-4.55,11.47-7.87,16.11-9.81,13.48-24.32,20.21-43.51,20.21-15.33,0-27.81-4.03-37.43-12.08-6.54-5.47-11.3-12.35-14.28-20.65-2-5.57-3-11.52-3-17.87,0-10.5,2.64-20.04,7.91-28.64,5.42-8.89,13.26-15.55,23.51-20,7.27-3.08,15.67-4.66,25.2-4.76ZM165.41,53.46c-8.3,0-15.26,2.61-20.87,7.84-5.76,5.32-8.64,12.18-8.64,20.58,0,8.84,2.93,15.82,8.79,20.95,4.98,4.39,11.4,6.59,19.26,6.59,9.33,0,16.72-3.12,22.19-9.38,4.49-5.17,6.74-11.35,6.74-18.53,0-4-.7-7.85-2.09-11.54-1.39-3.69-3.31-6.77-5.75-9.26-4.69-4.74-11.23-7.15-19.63-7.25ZM269.72,92.64l24.68,38.82h-29.44l-23.95-39.7-4.91,39.7h-25.27l12.3-99.98h32.59c10.45,0,18.36,1.76,23.73,5.27,3.96,2.59,6.91,6.27,8.86,11.06,1.85,4.44,2.78,9.35,2.78,14.72,0,8.98-2.71,16.38-8.13,22.19-1.76,1.86-3.56,3.34-5.42,4.47-1.86,1.12-4.47,2.27-7.84,3.44ZM245.98,51.48l-3.15,25.71h4.47c11.87,0,17.8-4.69,17.8-14.06,0-4.35-1.06-7.37-3.19-9.08-2.12-1.71-5.87-2.56-11.24-2.56h-4.69ZM324.44,31.48l-12.3,99.98h-25.34l12.3-99.98h25.34ZM352.5,31.48l-9.59,78h31.93l-2.78,21.97h-57.2l12.3-99.98h25.34ZM404.95,31.48l-9.59,78h31.93l-2.78,21.97h-57.2l12.3-99.98h25.34ZM447.74,113.15l-8.42,18.31h-28.05l49.51-99.98h28.56l24.17,99.98h-26.51l-4.54-18.31h-34.72ZM457.04,93.15h20.43l-3.74-17.36c-1.37-6.15-2.3-11.21-2.78-15.16-1.46,4.49-2.98,8.45-4.54,11.87l-9.38,20.65ZM560.25,75.87h48.05c-.2,10.5-1.83,19.73-4.91,27.69-3.91,10.25-10.65,18.02-20.21,23.29-7.86,4.39-16.65,6.59-26.37,6.59-13.92,0-25.42-4.1-34.5-12.3-10.21-9.18-15.31-21.51-15.31-36.99,0-9.33,2.05-18.04,6.15-26.15,5.03-9.96,12.4-17.46,22.12-22.49,7.76-4.05,16.55-6.08,26.37-6.08,12.79,0,23.49,3.61,32.08,10.84,2.93,2.49,5.31,5.07,7.14,7.73,1.83,2.66,3.7,6.24,5.6,10.73l-21.97,8.57c-4.83-10.89-12.62-16.33-23.36-16.33-8.35,0-14.99,3.05-19.92,9.16-2.54,3.08-4.54,6.74-6.01,10.99s-2.2,8.45-2.2,12.6c0,7.28,1.95,13.4,5.86,18.38,2.34,2.93,5.32,5.24,8.94,6.92,3.61,1.68,7.45,2.53,11.5,2.53,5.47,0,10.18-1.43,14.14-4.29s6.47-6.65,7.54-11.39h-23.22l2.49-20ZM667.34,31.48l-2.71,21.97h-29.44l-2.12,17.21h28.49l-2.71,21.97h-28.49l-2.05,16.85h30.62l-2.78,21.97h-55.88l12.3-99.98h54.79ZM682.36,113.15l-8.42,18.31h-28.05l49.51-99.98h28.56l24.17,99.98h-26.51l-4.54-18.31h-34.72ZM691.66,93.15h20.43l-3.74-17.36c-1.37-6.15-2.3-11.21-2.78-15.16-1.46,4.49-2.98,8.45-4.54,11.87l-9.38,20.65ZM799.27,92.64l24.68,38.82h-29.44l-23.95-39.7-4.91,39.7h-25.27l12.3-99.98h32.59c10.45,0,18.36,1.76,23.73,5.27,3.96,2.59,6.91,6.27,8.86,11.06,1.86,4.44,2.78,9.35,2.78,14.72,0,8.98-2.71,16.38-8.13,22.19-1.76,1.86-3.56,3.34-5.42,4.47-1.86,1.12-4.47,2.27-7.84,3.44ZM775.54,51.48l-3.15,25.71h4.47c11.87,0,17.8-4.69,17.8-14.06,0-4.35-1.06-7.37-3.19-9.08-2.12-1.71-5.87-2.56-11.24-2.56h-4.69Z"></path></svg>`;

export const icon = {
  home: px('home'),
  apps: line(20, '<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>'),
  projects: px('projects'),
  script: px('script'),
  interview: px('interview'),
  editor: px('edit'),
  up: line(20, '<path d="M6 14l6-6 6 6"/>'),
  down: line(20, '<path d="M6 10l6 6 6-6"/>'),
  back: line(20, '<path d="M15 5l-7 7 7 7"/>'),
  plugins: px('plugins'),
  settings: px('settings'),
  add: line(20, '<rect x="3" y="2.5" width="10" height="19" rx="2.5"/><path d="M7 18h2M19 8.5v7M15.5 12h7"/>'),
  full: line(18, '<path d="M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5"/>'),
  tick: line(18, '<path d="M5 12.5l4.5 4.5L19 7.5"/>', 2.6),
  warn: line(20, '<path d="M12 4L2.8 20h18.4z M12 10v4.5M12 17.4v.1"/>'),
  pi: px('box'),
  computer: px('laptop'),
  piprompter: px('prompter'),
  multicam: px('cameras'),
  anysync: px('sync'),
  light: px('lights'),
  hire: px('bag'),
  room: line(26, '<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9z"/><path d="M4 7.5l8 4.5 8-4.5M12 12v9"/>', 1.8),
  more: line(20, '<path d="M5 12h.01M12 12h.01M19 12h.01"/>', 3.500),
  bolt: '<svg width="9" height="14" viewBox="0 0 9 14" fill="currentColor" role="img" aria-label="Power coming in"><path d="M5.6 0L0 8h3.6L2.8 14 9 5.4H5z"/></svg>',
  drive: line(18, '<rect x="3" y="12" width="18" height="7" rx="2"/><path d="M4 12l3-7h10l3 7M16.5 15.5h.1"/>'),
  small: line(16, '<path d="M5 12.5l4.5 4.5L19 7.5"/>', 3),
  open: line(14, '<path d="M9 5l7 7-7 7"/>', 2.4),
  plus: line(20, '<path d="M12 5v14M5 12h14"/>', 2.4),
  grip: line(20, '<path d="M9 6h.01M9 12h.01M9 18h.01M15 6h.01M15 12h.01M15 18h.01"/>', 3),
  play: '<svg width="12" height="12" viewBox="0 0 12 12" fill="currentColor" aria-hidden="true"><path d="M3 1l8 5-8 5z"/></svg>',
  pause: '<svg width="12" height="12" viewBox="0 0 12 12" fill="currentColor" aria-hidden="true"><path d="M2 1h3v10H2zM7 1h3v10H7z"/></svg>',
  shut: line(18, '<path d="M6 6l12 12M18 6L6 18"/>', 2.4),
  other: line(22, '<rect x="4" y="4" width="16" height="16" rx="4"/>'),
};

// A machine, with what it is doing beside it.
const DOING = { busy: ['sync', true], rec: ['cameras', true], done: ['tick'], stop: ['warn'], cards: ['card'] };
export function machine(drawn, doing) {
  const [name, moves] = DOING[doing] || [];
  return `<span class="mach">${px(drawn, 4)}${name ? px(name, 2, moves) : ''}</span>`;
}

// A camera card going into the box.
export const cards = `<span class="going-in">${px('card', 5)}${px('box', 6)}</span>`;
