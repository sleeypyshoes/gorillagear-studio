// Your own keys and controller buttons. Every job keeps its usual key inside the page: what you press is turned into
// that key before the page looks at it, so nothing else has to know a key was changed. Kept on this device only.
// Arrows, Esc, the numbers and anything with Ctrl stay as they are.

// [id, what it does, usual key, where it counts]. "drive" is while looking through a camera.
export const KEYS = [
  ["turn", "Turn the chosen piece", "r", "room"], ["sit", "Sit or stand a person", "s", "room"], ["point", "Choose what it points at", "p", "room"],
  ["switch", "Switch a light on or off", "o", "room"], ["group", "Group or ungroup", "g", "room"], ["remove", "Remove the chosen piece", "Delete", "room"],
  ["rename", "Rename it", "F2", "room"], ["through", "Look through the camera", "c", "room"], ["lock", "Lock the furniture", "l", "room"],
  ["music", "Music on or off", "m", "room"], ["find", "Find something in the Kit", "/", "room"], ["kit", "Open or shut the Kit", "k", "room"],
  ["side", "Open or shut the Room menu", "i", "room"], ["hide", "Hide every menu", "h", "room"],
  ["closer", "Camera closer", "w", "drive"], ["back", "Camera back", "s", "drive"], ["left", "Camera left", "a", "drive"], ["right", "Camera right", "d", "drive"],
];
// [id, what it does, usual button]. Sticks, triggers and the cross stay as they are.
export const PADS = [
  ["use", "Use the piece: sit, switch, look through", 0], ["letgo", "Let go, or back out", 1], ["turn", "Turn it a little", 2], ["copy", "Another one the same", 3],
  ["before", "The piece before", 4], ["after", "The piece after", 5], ["undo", "Undo", 8], ["home", "The view back to how it opens", 9],
  ["through", "Look through the camera", 10], ["top", "From above, and back", 11],
];
export const BUTTONS = ["A", "B", "X", "Y", "LB", "RB", "LT", "RT", "View", "Menu", "Left stick click", "Right stick click"];
const FIXED = /^(Arrow|Escape$|Enter$|Tab$| $|Shift$|Control$|Alt$|Meta$|CapsLock$|[0-9]$)/;
const norm = (k) => (k.length === 1 ? k.toLowerCase() : k);
export const shown = (k) => (k.length === 1 ? k.toUpperCase() : k);

let keys = {}, pads = {}, turned = { room: new Map(), drive: new Map() }, usual = { room: new Set(), drive: new Set() };
function build() {
  turned = { room: new Map(), drive: new Map() }; usual = { room: new Set(), drive: new Set() };
  for (const [id, , def, where] of KEYS) { turned[where].set(keys[id] || def, def); usual[where].add(def); }
}
function read() {
  keys = {}; pads = {};
  try {
    const k = JSON.parse(localStorage.getItem("room-builder/keys") || "{}"), p = JSON.parse(localStorage.getItem("room-builder/pad") || "{}");
    for (const [id, , def] of KEYS) if (typeof k[id] === "string" && k[id] !== def && !FIXED.test(k[id]) && k[id].length < 12) keys[id] = k[id];
    for (const [id, , def] of PADS) if (Number.isInteger(p[id]) && p[id] !== def && PADS.some((q) => q[2] === p[id])) pads[id] = p[id];
  } catch (e) { /* a private window: the usual keys */ }
  // Two jobs on one key would leave one of them dead: then it is the usual keys again.
  for (const where of ["room", "drive"]) { const all = KEYS.filter((q) => q[3] === where).map((q) => keys[q[0]] || q[2]); if (new Set(all).size !== all.length) keys = {}; }
  const all = PADS.map((q) => pads[q[0]] ?? q[2]); if (new Set(all).size !== all.length) pads = {};
  build();
}
function keep() { try { localStorage.setItem("room-builder/keys", JSON.stringify(keys)); localStorage.setItem("room-builder/pad", JSON.stringify(pads)); } catch (e) { /* not kept */ } build(); }
read();

/** The key the page should act on for the key that was pressed. "" when that key now does nothing. */
export function plain(pressed, where = "room") {
  const k = norm(pressed), to = turned[where].get(k);
  return to !== undefined ? to : usual[where].has(k) ? "" : k;
}
/** The buttons that are down, as the page expects them. */
export function padded(down) {
  const out = down.slice();
  for (const [id, , def] of PADS) out[def] = !!down[pads[id] ?? def];
  return out;
}
export const keyOf = (id) => { const q = KEYS.find((x) => x[0] === id); return q ? shown(keys[id] || q[2]) : ""; };
export const buttonOf = (id) => { const q = PADS.find((x) => x[0] === id); return q ? BUTTONS[pads[id] ?? q[2]] : ""; };

/** The part of the Keys menu where they are set. `says` tells the person something; `pad` is false where no controller can be seen. */
export function binder(box, { says = () => {}, pad = true } = {}) {
  let waiting = null, loop = 0, was = [];
  const make = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; };
  function paint() {
    box.replaceChildren();
    const open = box.dataset.open === "1";
    const top = make("button", "bind-open", open ? "Done" : "Set your own keys and buttons"); top.type = "button";
    top.addEventListener("click", () => { stop(); box.dataset.open = open ? "" : "1"; paint(); });
    box.append(top);
    if (open) {
      box.append(make("p", "hint", "Press a key's button, then the key you want. Esc leaves it as it was. Arrows, Esc and the numbers can't be changed."));
      const list = (title, rows, kind) => {
        box.append(make("h4", "bind-h", title));
        for (const q of rows) {
          const row = make("div", "bind"), b = make("button", "bind-key", waiting?.id === q[0] && waiting.kind === kind ? "Press one…" : kind === "key" ? keyOf(q[0]) : buttonOf(q[0]));
          b.type = "button"; b.setAttribute("aria-label", `${q[1]}: change`); if (waiting?.id === q[0] && waiting.kind === kind) b.setAttribute("aria-pressed", "true");
          b.addEventListener("click", () => { const same = waiting?.id === q[0] && waiting.kind === kind; stop(); if (!same) start(kind, q[0]); paint(); });
          row.append(make("span", "", q[1]), b); box.append(row);
        }
      };
      list("In the room", KEYS.filter((q) => q[3] === "room"), "key");
      list("Looking through a camera", KEYS.filter((q) => q[3] === "drive"), "key");
      if (pad) { list("Controller", PADS, "pad"); box.append(make("p", "hint", "The sticks, the triggers and the cross stay as they are.")); }
      const back = make("button", "", "Back to the usual ones"); back.type = "button";
      back.addEventListener("click", () => { stop(); keys = {}; pads = {}; keep(); says("Keys and buttons are back to the usual ones."); paint(); tellAll(); });
      box.append(back);
    }
  }
  function tellAll() {
    for (const e of document.querySelectorAll("kbd[data-key]")) e.textContent = keyOf(e.dataset.key);
    for (const e of document.querySelectorAll("kbd[data-pad]")) e.textContent = buttonOf(e.dataset.pad);
    document.dispatchEvent(new Event("room-keys"));
  }
  function start(kind, id) {
    waiting = { kind, id };
    if (kind === "pad") { was = null; const look = () => { loop = requestAnimationFrame(look); let gp = null; try { gp = [...(navigator.getGamepads?.() || [])].find((g) => g && g.connected && g.buttons.length >= 12); } catch (e) { /* none */ } if (!gp) return; const down = gp.buttons.map((b) => b.pressed); if (was) { const i = down.findIndex((d, n) => d && !was[n]); if (i >= 0) setPad(id, i); } was = down; }; look(); }
  }
  function stop() { waiting = null; cancelAnimationFrame(loop); loop = 0; }
  function setKey(id, k) {
    const me = KEYS.find((q) => q[0] === id), old = keys[id] || me[2];
    if (FIXED.test(k)) { says(`${shown(k)} can't be changed. Try another key.`); return; }
    const other = KEYS.find((q) => q[3] === me[3] && q[0] !== id && (keys[q[0]] || q[2]) === k);
    if (other) { if (old === other[2]) delete keys[other[0]]; else keys[other[0]] = old; }   // they swap, so nothing is left without a key
    if (k === me[2]) delete keys[id]; else keys[id] = k;
    stop(); keep(); paint(); tellAll();
    says(other ? `${me[1]} is ${shown(k)} now, and ${other[1].toLowerCase()} is ${shown(old)}.` : `${me[1]} is ${shown(k)} now.`);
  }
  function setPad(id, i) {
    const me = PADS.find((q) => q[0] === id), old = pads[id] ?? me[2];
    if (!PADS.some((q) => q[2] === i)) { says("That one can't be changed. Try a button."); return; }
    const other = PADS.find((q) => q[0] !== id && (pads[q[0]] ?? q[2]) === i);
    if (other) { if (old === other[2]) delete pads[other[0]]; else pads[other[0]] = old; }
    if (i === me[2]) delete pads[id]; else pads[id] = i;
    stop(); keep(); paint(); tellAll();
    says(other ? `${me[1]} is ${BUTTONS[i]} now, and ${other[1].toLowerCase()} is ${BUTTONS[old]}.` : `${me[1]} is ${BUTTONS[i]} now.`);
  }
  // The next key pressed is the one being set: the page itself must not act on it.
  addEventListener("keydown", (e) => {
    if (!waiting || waiting.kind !== "key") return;
    if (/^(Shift|Control|Alt|Meta)$/.test(e.key)) return;
    e.preventDefault(); e.stopImmediatePropagation();
    if (e.key === "Escape") { stop(); paint(); return; }
    setKey(waiting.id, norm(e.key));
  }, true);
  paint(); tellAll();
  return { setting: () => !!waiting, set: (id, k) => setKey(id, norm(k)), setPad, reset: () => { keys = {}; pads = {}; keep(); paint(); tellAll(); } };
}
