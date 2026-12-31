// What a person in the room is doing, worked out from what they stand or sit at. The room passes the word on to the
// mannequin (crowd.js, drive(..., { act })). "" means nothing special: they chat, present, film or type as before.
// A person can carry `act` themselves, one of ACTS or "none", and then that is what they do.
export const ACTS = ["weights", "drums", "game", "yoga", "workout", "guitar", "keys", "sing", "crowd", "cook", "bench", "mirror", "hair", "dj", "dance"];
const SEATED = ["weights", "drums", "game"], STAGE = /\b(stage|riser|platform)\b/i;
const rad = (d) => d * Math.PI / 180;
// How far a person is from the edge of a piece on the floor plan. 0 is on it.
function gap(p, q) {
  const t = rad(q.turn || 0), dx = p.x - q.x, dy = p.y - q.y, lx = dx * Math.cos(t) + dy * Math.sin(t), ly = -dx * Math.sin(t) + dy * Math.cos(t);
  return Math.hypot(Math.max(0, Math.abs(lx) - q.w / 2), Math.max(0, Math.abs(ly) - q.d / 2));
}
// Whether a piece is in front of them rather than behind their back.
const before = (p, q) => { const t = rad(p.turn || 0); return -Math.sin(t) * (q.x - p.x) + Math.cos(t) * (q.y - p.y) > 0; };
const staged = (p, all) => all.find((q) => q.kind === "block" && STAGE.test(q.name) && gap(p, q) === 0);
export function actOf(p, all) {
  const sat = p.pose === "sit";
  if (p.down) return "";
  if (p.act === "none") return "";
  if (ACTS.includes(p.act)) return p.act === "mirror" || SEATED.includes(p.act) === sat ? p.act : "";
  const at = (name, far, front = true) => all.some((q) => q !== p && name.test(q.name) && (!front || before(p, q)) && gap(p, q) <= far);
  if (sat) {
    if (at(/\b(snare|bass drum|drum kit)\b/i, 1)) return "drums";
    if (at(/\bweights bench\b/i, 0.3, false)) return "weights";
    if (at(/\bmake-up table\b/i, 0.7)) return "mirror";
    const seat = all.find((q) => q.id === p.sat);
    if (seat && /sofa|armchair/.test(seat.kind) && all.some((q) => q.kind === "tv" && before(p, q) && Math.hypot(q.x - p.x, q.y - p.y) < 5)) return "game";
    return "";
  }
  // Behind a camera or beside a light they are crew, whatever else is about.
  if (all.some((q) => (q.kind === "camera" || q.kind === "light") && q.base !== "none" && q.base !== "ceiling" && q.base !== "boom" && Math.hypot(q.x - p.x, q.y - p.y) < 0.9 && before(p, q))) return "";
  if (all.some((q) => q.kind.endsWith("rug") && /\bmat\b/i.test(q.name) && gap(p, q) === 0)) return "yoga";
  if (at(/\b(keyboard stand|piano|synth)\b/i, 0.5)) return "keys";
  if (at(/\b(deck|decks|mixer|turntable)\b/i, 0.9)) return "dj";
  if (at(/\b(guitar|bass)\b(?!.*\b(amp|drum)\b)/i, 0.4, false)) return "guitar";
  if (at(/\bmicrophone stand\b/i, 0.55)) return "sing";
  if (at(/\b(chopping board|dough|hob|baking mat)\b/i, 0.75)) return "cook";
  if (at(/\bworkbench\b/i, 0.5)) return "bench";
  if (all.some((q) => q !== p && q.kind === "person" && q.pose === "sit" && Math.hypot(q.x - p.x, q.y - p.y) < 0.9 && before(p, q) && all.some((c) => c.id === q.sat && /\b(make-up|hair|salon|barber)/i.test(c.name)))) return "hair";
  if (at(/\b(mirror|make-up table)\b/i, 0.7)) return "mirror";
  const star = p.at && all.find((q) => q.id === p.at);
  if (star && star.kind === "person" && staged(star, all) && !staged(p, all) && !all.some((q) => q.kind === "desk" && gap(p, q) < 0.8)) return "crowd";
  return "";
}
