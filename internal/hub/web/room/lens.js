// Depth of field for a camera's own picture. The shot is drawn once, off the screen, with how far away everything is,
// and one more pass blurs each pixel by as much as a real lens would. Only the camera's picture is done, never the room.
import * as THREE from "./vendor/three.module.min.js";

const NEAR_WIDE = 0.03;   // the widest a blur gets, as a part of the picture's width
let kit = null;

function make() {
  const target = new THREE.WebGLRenderTarget(4, 4, { type: THREE.HalfFloatType, minFilter: THREE.LinearFilter, magFilter: THREE.LinearFilter, generateMipmaps: false });
  target.depthTexture = new THREE.DepthTexture(4, 4, THREE.UnsignedIntType);
  const material = new THREE.ShaderMaterial({
    depthTest: false, depthWrite: false, toneMapped: false, defines: { TAPS: 32 },
    uniforms: { shot: { value: target.texture }, deep: { value: target.depthTexture }, size: { value: new THREE.Vector2() }, near: { value: 0.1 }, far: { value: 80 }, focus: { value: 2 }, strength: { value: 0 }, most: { value: 8 } },
    vertexShader: "varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
    fragmentShader: `
      varying vec2 at;
      uniform sampler2D shot, deep; uniform vec2 size; uniform float near, far, focus, strength, most;
      float away(vec2 p) { float z = texture2D(deep, p).x * 2.0 - 1.0; return 2.0 * near * far / (far + near - z * (far - near)); }
      // The radius of the blur, in pixels, of something this far away.
      float blur(float d) { return min(most, strength * abs(d - focus) / d); }
      void main() {
        float here = away(at), mine = blur(here), sum = 1.0;
        vec3 colour = texture2D(shot, at).rgb;
        for (int i = 1; i < TAPS; i++) {
          float r = sqrt(float(i) / float(TAPS)) * most, a = float(i) * 2.39996323;
          vec2 p = at + vec2(cos(a), sin(a)) * r / size;
          float d = away(p), b = blur(d);
          // What is behind can't spill over something sharp in front of it.
          if (d > here) b = min(b, mine * 2.0);
          float k = smoothstep(r - 0.5, r + 0.5, b);
          colour += mix(colour / sum, texture2D(shot, p).rgb, k);
          sum += 1.0;
        }
        gl_FragColor = vec4(colour / sum, 1.0);
        #include <colorspace_fragment>
      }`,
  });
  const scene = new THREE.Scene(), quad = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), material);
  quad.frustumCulled = false; scene.add(quad);
  return { target, material, scene, camera: new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1) };
}

// The size of the blur far beyond what is in focus, as a part of the picture's width, for a full-frame sensor.
export const spreads = (mm, stop, metres) => { const f = mm / 1000, s = Math.max(metres, f * 4); return f * f / (stop * (s - f)) / 0.036; };
// From where to where looks sharp, in metres. 0.03 mm is the usual circle of confusion for full frame.
export function sharp(mm, stop, metres) {
  const f = mm, s = metres * 1000, H = f * f / (stop * 0.03) + f, near = s * (H - f) / (H + s - 2 * f), far = s >= H ? Infinity : s * (H - f) / (H - s);
  return [near / 1000, far / 1000];
}

// A slow machine gets fewer looks for each pixel, and then none: the blur is never worth a room that stutters.
const pace = { last: 0, sum: 0, n: 0, with: 0, level: 0, done: false }, LEVELS = [32, 16, 8, 0];
export const blurLevel = () => LEVELS[pace.level];
export const blurAgain = () => { Object.assign(pace, { last: 0, sum: 0, n: 0, with: 0, level: 0, done: false }); };
// Holds it at one amount, for measuring.
export const blurHold = (level) => { pace.level = level; pace.done = true; };
function keepUp(now) {
  const gap = now - pace.last; pace.last = now;
  if (gap <= 0 || gap > 600 || pace.done) return;   // over half a second: the page was in the background
  pace.sum += gap; pace.n++;
  if (pace.n < 40) return;
  const mean = pace.sum / pace.n;
  pace.sum = pace.n = 0;
  // Under 25 pictures a second, it does less. If doing none at all is hardly quicker, the blur isn't what is slow.
  if (blurLevel() === 0) { if (mean > pace.with * 0.85) pace.level = 2; pace.done = true; }
  else if (mean > 40) { if (!pace.level) pace.with = mean; pace.level++; }
}

// Draws `scene` through `eye` into the rectangle `r` with depth of field. Says false if there is no blur to draw.
export function shootWith(renderer, scene, eye, r, { mm, stop, metres }, now) {
  if (now !== undefined) keepUp(now);
  const strength = spreads(mm, stop, metres) * r.w / 2;
  if (!blurLevel() || strength < 0.35) return false;
  kit ||= make();
  const { target, material } = kit, u = material.uniforms;
  if (target.width !== r.w || target.height !== r.h) target.setSize(r.w, r.h);
  if (material.defines.TAPS !== blurLevel()) { material.defines.TAPS = blurLevel(); material.needsUpdate = true; }
  renderer.setRenderTarget(target);
  renderer.render(scene, eye);
  renderer.setRenderTarget(null);
  u.size.value.set(r.w, r.h); u.near.value = eye.near; u.far.value = eye.far; u.focus.value = metres; u.strength.value = strength;
  // Nothing in the room is blurred by more than this, so no look is wasted further out.
  u.most.value = Math.max(1, Math.min(NEAR_WIDE * r.w, strength * Math.max(1, metres / 0.4 - 1)));
  renderer.render(kit.scene, kit.camera);
  return true;
}
