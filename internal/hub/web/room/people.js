// The little crash-test dummy: a ready-made, jointed character with its own animations
// (KayKit Character Animations by Kay Lousberg, CC0; see people/LICENSE.txt).
// It faces +z and stands on y = 0, like everything in shapes.js.

import * as THREE from "./vendor/three.module.min.js";
import { GLTFLoader } from "./vendor/loaders/GLTFLoader.js";
import { clone as copyOf } from "./vendor/utils/SkeletonUtils.js";
import { ramp, INK } from "./shapes.js";

// The model comes with a huge head on tiny legs, too short to sit on a real chair. Here its head is
// made smaller and its legs longer, so it stands and sits about as a person does.
// `wide` slims the whole body, `arms` lengthens the arms to match the legs.
export const LOOKS = {
  chunky: { head: 0.62, legs: 1.7, wide: 1, arms: 1 },
  slim: { head: 0.5, legs: 1.85, wide: 0.8, arms: 1.2 },
};
// Measured on the model as it comes, in its own metres: the neck and the hip joint when it stands, and its head.
const NECK = 0.869, HIP = 0.363;
// The same, for a dummy 1 tall.
export function measure(L) {
  const SKULL = 0.674 * L.head, RISE = HIP * (L.legs - 1), TALL = NECK + RISE + SKULL;
  return {
    tall: TALL,
    seat: 0.166 / TALL,               // sitting on a chair, how high the seat is under it
    back: 0.278 / TALL,               // ... and how far behind its feet it sits down
    sitTop: (0.92 - 0.166 + SKULL) / TALL,   // top of the head above the seat
    floorTop: (0.63 + 0.1 + SKULL) / TALL,  // top of the head, sitting on the floor
    face: SKULL * 0.52 / TALL,        // the face, below the top of the head
    deep: (0.14 + 0.33 * L.head) / TALL,   // room the head needs between the hips and a chair's back
    legs: RISE / TALL,                // how much taller it stands for its longer legs
    floor: 0.1 / TALL,                // sitting on the floor, how far its bigger legs would sink into it
    wide: 0.72 * L.wide,              // how much room one takes on a sofa, for a dummy 1.7 tall
  };
}
export const LOOK = LOOKS.slim;
export const DUMMY = measure(LOOK);
const KNEE = 0.5;   // how far the knees bend over the edge of a seat, in radians

let base = null;       // the model, once loaded
const clips = {};      // name -> AnimationClip
const skins = new Map();   // colour -> texture

export const dummyReady = () => !!base;

export async function loadDummy() {
  const loader = new GLTFLoader();
  const [man, ...sets] = await Promise.all(["mannequin", "clips-general", "clips-sit", "clips-move"].map((f) => loader.loadAsync(`people/${f}.glb`)));
  // The animations must leave the new head and legs their size.
  for (const s of sets) for (const c of s.animations) { c.tracks = c.tracks.filter((t) => !t.name.endsWith(".scale")); clips[c.name] = c; }
  man.scene.traverse((o) => { if (o.isSkinnedMesh) { o.frustumCulled = false; man.scene.userData.skin = o.material.map; } });
  base = man.scene;
}

const hsl = (r, g, b) => { const c = new THREE.Color(r / 255, g / 255, b / 255), o = {}; c.getHSL(o, THREE.SRGBColorSpace); return o; };
// The model comes half blue, half red. Each person wears one colour of their own instead.
function skin(colour) {
  if (skins.has(colour)) return skins.get(colour);
  const from = base.userData.skin, img = from.image, c = document.createElement("canvas");
  c.width = img.width; c.height = img.height;
  const x = c.getContext("2d", { willReadFrequently: true });
  x.drawImage(img, 0, 0);
  const d = x.getImageData(0, 0, c.width, c.height), a = d.data, want = {}, out = new THREE.Color();
  new THREE.Color(colour).getHSL(want, THREE.SRGBColorSpace);
  for (let i = 0; i < a.length; i += 4) {
    const p = hsl(a[i], a[i + 1], a[i + 2]);
    if (p.s < 0.35 || p.l < 0.12 || p.l > 0.9) continue;   // the white head, the grey joints and the face stay as drawn
    out.setHSL(want.h, Math.min(1, want.s * 1.05), Math.min(0.85, Math.max(0.15, want.l + (p.l - 0.52) * 0.9)), THREE.SRGBColorSpace);
    a[i] = Math.round(out.r * 255); a[i + 1] = Math.round(out.g * 255); a[i + 2] = Math.round(out.b * 255);
  }
  x.putImageData(d, 0, 0);
  const t = new THREE.CanvasTexture(c);
  t.flipY = from.flipY; t.colorSpace = from.colorSpace; t.wrapS = from.wrapS; t.wrapT = from.wrapT;
  t.magFilter = from.magFilter; t.minFilter = from.minFilter; t.generateMipmaps = from.generateMipmaps;
  if (skins.size > 24) { const [old, tex] = skins.entries().next().value; tex.dispose(); skins.delete(old); }
  skins.set(colour, t);
  return t;
}

// The dark line round it: the same body again, a touch fatter, drawn inside out.
const hull = new THREE.MeshBasicMaterial({ color: INK.color, side: THREE.BackSide });
hull.onBeforeCompile = (s) => { s.vertexShader = s.vertexShader.replace("#include <begin_vertex>", "#include <begin_vertex>\n\ttransformed += normalize( normal ) * 0.02;"); };

// One dummy, 1 unit tall, in this colour. root.userData.actor plays its animations.
export function dummy(colour, L = LOOK) {
  const model = copyOf(base), root = new THREE.Group(), own = [], M = measure(L);
  model.scale.multiplyScalar(1 / M.tall);
  model.scale.x *= L.wide; model.scale.z *= L.wide;
  model.position.y = M.legs;
  root.add(model);
  // The head keeps its round shape when the body is slimmed.
  model.getObjectByName("head")?.scale.set(L.head / Math.sqrt(L.wide), L.head, L.head / Math.sqrt(L.wide));
  for (const side of ["l", "r"]) {
    model.getObjectByName(`upperleg${side}`)?.scale.setScalar(L.legs);
    model.getObjectByName(`upperarm${side}`)?.scale.setScalar(L.arms);
  }
  const skinned = [];
  model.traverse((o) => { if (o.isSkinnedMesh) skinned.push(o); });
  for (const o of [...skinned]) {
    o.material = new THREE.MeshToonMaterial({ map: skin(colour), gradientMap: ramp });
    o.userData.plain = true;   // it bends, so the straight ink lines of shapes.js don't fit it
    o.frustumCulled = false;
    own.push(o.material);
    const line = new THREE.SkinnedMesh(o.geometry, hull);
    line.bind(o.skeleton, o.bindMatrix);
    line.userData.plain = line.userData.line = true;
    line.frustumCulled = false;
    line.raycast = () => {};
    o.parent.add(line);
    skinned.push(line);
  }
  const mixer = new THREE.AnimationMixer(model), acts = {};
  for (const [name, clip] of Object.entries(clips)) acts[name] = mixer.clipAction(clip);
  const actor = { mixer, acts, cur: null, next: "", name: "", busy: false };
  mixer.addEventListener("finished", (e) => { if (e.action === actor.cur && actor.next) play(actor, actor.next, 0.18); });
  root.userData.actor = actor;
  root.userData.own = own;
  root.userData.skinned = skinned;
  root.userData.model = model;
  const both = (name) => ["l", "r"].map((side) => model.getObjectByName(name + side)).filter(Boolean);
  root.userData.joints = { knees: both("lowerleg"), feet: both("foot"), arms: both("upperarm"), fores: both("lowerarm") };
  return root;
}

// Go over to an animation. With `next`, it plays once and then goes over to that one.
export function play(actor, name, fade = 0.2, next = "", speed = 1) {
  const a = actor.acts[name];
  if (!a) return;
  const was = actor.cur;
  a.reset();
  a.setLoop(next ? THREE.LoopOnce : THREE.LoopRepeat, next ? 1 : Infinity);
  a.clampWhenFinished = !!next;
  a.timeScale = speed;
  a.enabled = true;
  a.setEffectiveWeight(1);
  if (was && was !== a) a.crossFadeFrom(was, fade, false);
  a.play();
  actor.cur = a; actor.next = next; actor.name = name; actor.busy = !!next;
}

// Turns on top of the animation. On a chair the model holds its legs straight out, which was fine while they
// were tiny: `k` from 0 (as animated) to 1 bends the knees over the edge of the seat. Picked up, `held` from 0 to 1
// lets it hang: knees a little bent, toes down, arms a little out. Call this after each step of the animation.
const HANG = { knee: 0.3, foot: 0.5, arm: 0.28, fore: -0.2 };
export function bend(root, k, held = 0) {
  const turn = (b, x, z = 0) => {
    const u = b.userData;
    // The animation only writes a bone when its value changes, so take off what was added last time.
    if (u.bent && b.quaternion.equals(u.bent)) b.quaternion.copy(u.anim);
    (u.anim ||= new THREE.Quaternion()).copy(b.quaternion);
    if (Math.abs(x) > 0.001) b.rotateX(x);
    if (Math.abs(z) > 0.001) b.rotateZ(z);
    (u.bent ||= new THREE.Quaternion()).copy(b.quaternion);
  };
  const j = root.userData.joints;
  for (const b of j.knees) turn(b, KNEE * k + HANG.knee * held);
  for (const b of j.feet) turn(b, HANG.foot * held);
  j.arms.forEach((b, i) => turn(b, 0, (i ? -1 : 1) * HANG.arm * held));
  j.fores.forEach((b) => turn(b, HANG.fore * held));
}
