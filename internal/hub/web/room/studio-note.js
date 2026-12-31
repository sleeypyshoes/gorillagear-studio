// GORILLAGEAR Studio 001 is being built for real, and will be for hire. Once somebody has been playing in it for a while, a small
// note in the corner of the room says so, one time only. It waits for a quiet moment, and goes by itself.
// `room`: { box, here(), busy(), seen(): has it been shown before, shown(): remember that it has }
const WAIT = 90, CHANGES = 5, STAYS = 20;   // seconds in the studio, things done in it, seconds on screen
export function studioNote(room) {
  const el = (tag, text) => { const e = document.createElement(tag); if (text) e.textContent = text; return e; };
  const box = el("aside"), x = el("button", "×");
  box.id = "studio-note"; box.hidden = true; box.setAttribute("role", "status");
  x.type = "button"; x.setAttribute("aria-label", "Close");
  box.append(x, el("b", "Like it in here?"), el("p", "We're building this studio for real. You'll be able to hire it, kit and all."), el("small", "Coming soon"));
  room.box.append(box);
  let secs = 0, did = 0, left = 0, tick = 0;
  const close = () => { box.hidden = true; clearInterval(tick); };
  x.addEventListener("click", close);
  tick = setInterval(() => {
    if (document.hidden) return;
    if (left) { if (!room.here() || (!box.matches(":hover, :focus-within") && --left === 0)) close(); return; }
    if (!room.here()) { secs = did = 0; return; }
    if (++secs < WAIT || did < CHANGES || room.busy()) return;
    if (room.seen()) { close(); return; }
    box.hidden = false; left = STAYS; room.shown();
  }, 1000);
  return { did: () => { did++; } };
}
