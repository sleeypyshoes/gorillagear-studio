// The new mannequins for the 3D room. The room keeps moving its people itself (where they are, in the hand, on a seat,
// knocked down); this draws them and makes them act. Each frame: begin(), then drive(body, what, dt) for every person.
// Lengths in metres, x and z on the floor, yaw as rotation.y (0 faces +z).
import * as THREE from "./vendor/three.module.min.js";
import { person } from "./mover.js";
import { toy } from "./toy.js";
import { OUTFITS, SEXES, HAIR, TOPS, LEGS, SHOES, HATS, SPECS, EXTRAS, HOLDS, surf } from "./crew.js";
// The ready-made outfits, by id: yoga, gym, model, mua, stylist, baker, maker, gamer, singer, rocker, dancer, podcast, fan, and the older
// director, camera, gaffer, sound, runner, host, site, chef, space, pool, hero. make(colour, "yoga") or make(colour, { top: "tee", ... }).
export const OUTFIT_IDS = Object.keys(OUTFITS);
// A person's saved look is an outfit id, or an object from the maker holding only these keys (and only where it isn't plain).
const PICK = { sex: SEXES, hair: HAIR, top: TOPS, legs: LEGS, shoes: SHOES, hat: HATS, specs: SPECS, extra: EXTRAS, hold: HOLDS }, SIZES = ["weight", "shoulders", "hips"], TINTS = ["hairColour", "topColour", "legColour", "shoeColour", "hatColour"];
export const LOOK_KEYS = ["sex", ...SIZES, "hair", "hairColour", "top", "topColour", "legs", "legColour", "shoes", "shoeColour", "hat", "hatColour", "specs", "extra", "hold"];
// What load() keeps of a saved look: the id, a cleaned object, or nothing. Anything unknown (a bit that was later removed) is dropped, not drawn.
export function cleanLook(x) {
  if (typeof x === "string") return OUTFITS[x] ? x : undefined;
  if (!x || typeof x !== "object" || Array.isArray(x)) return undefined;
  const o = {};
  for (const k in PICK) if (typeof x[k] === "string" && x[k] !== "none" && Object.hasOwn(PICK[k], x[k])) o[k] = x[k];
  for (const k of SIZES) if (Number.isFinite(x[k]) && x[k]) o[k] = Math.round(Math.max(-1, Math.min(1, x[k])) * 100) / 100;
  for (const k of TINTS) if (typeof x[k] === "string" && /^#[0-9a-f]{6}$/i.test(x[k])) o[k] = x[k].toLowerCase();
  return Object.keys(o).length ? o : undefined;
}
// What is around them. The room fills seats, cams and lights whenever something moves; people fill themselves in.
//   A person does a job when what.act names one: weights, drums, game (sitting) or hair, yoga, workout, guitar, keys, sing, crowd, cook, bench, mirror, dj, dance (standing).
//   seats are not needed here: the room says who sits (what.seat). cams: [{ x, z, yaw }]. lights: [{ x, z }].
export const around = { seats: [], cams: [], lights: [], people: [] };
let next = [];
export function begin() { around.people = next; next = []; }
// A body for one person, 1.7 m tall before the room scales it. looks: { sex, weight, tee, trousers, boots, hat ... } later, from the maker.
// cell: how fine the body is, in metres. Bigger is lighter: 0.045 will do for a face in a crowd.
export function make(colour, looks = {}, cell = 0.026) {
  const wear = typeof looks === "string" ? { ...(OUTFITS[looks]?.[1] || {}) } : { ...looks }; delete wear.colour; delete wear.name; delete wear.height; const P = person({ colour, cell, ...wear }), t = toy(P, { x: 0, z: 0, yaw: 0 }), body = new THREE.Group(); t.driven = true; t.scene = around; body.add(P.root); body.userData.toy = t;
  // Somewhere to clip a mic pack: a node on the chest, on the cloth, a little to their left. It moves with them in any pose, sitting too.
  // Add your model to it (z points out of the chest, y up), or read clip.getWorldPosition(). Its place is in the body's own metres, before the room's scale.
  const clip = new THREE.Group(); clip.name = "clip"; clip.position.set(0.05, 1.25, surf(0.05, 1.25, 0.024, true)); P.rigid("chest").add(clip); body.userData.clip = clip; body.traverse((o) => { o.userData.plain = true; o.frustumCulled = false; }); return body;
}
// what: { x, z, yaw, held, seat (seat height over the person's scale, or null), desk (a computer in front of the seat), down, k (its scale, height / 1.7) }
export function drive(body, what, dt) { const t = body.userData.toy; next.push(t); t.feed(what, dt); return t.job; }
// A click on somebody: one jumps, three quick ones dance.
export const poke = (body, seconds) => body.userData.toy.poke(seconds);
// Head height when sitting, for the room's labels and for what a camera aims at.
export const topOf = (h, seat) => (seat == null ? h : seat + 0.79 * h / 1.7);
