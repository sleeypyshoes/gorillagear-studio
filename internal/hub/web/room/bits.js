// The 16-bit look, on everything the room draws: the picture is drawn small and scaled up without smoothing (the page
// does that), and here its colours are pushed a little and snapped to a few steps, with a checked pattern between steps.
// It runs on the finished picture, so it costs one copy and one pass however much is in the room. There is no off switch.
import * as THREE from "./vendor/three.module.min.js";

// 18 steps, not 7: with 7 a light's fall-off turned into hard rings and its shadows jumped a whole tone, so lighting was hard to judge.
export const BITS = { steps: 18, pattern: 0, contrast: 1.04, colour: 1.2, on: true };
const kits = new WeakMap(), V2 = new THREE.Vector2(), V4a = new THREE.Vector4(), V4b = new THREE.Vector4();

function make(w, h) {
  const shot = new THREE.FramebufferTexture(w, h);
  shot.minFilter = shot.magFilter = THREE.NearestFilter;
  const material = new THREE.ShaderMaterial({
    depthTest: false, depthWrite: false, toneMapped: false, blending: THREE.NoBlending,
    uniforms: { shot: { value: shot }, steps: { value: BITS.steps - 1 }, pattern: { value: BITS.pattern }, contrast: { value: BITS.contrast }, colour: { value: BITS.colour }, check: { value: 0 } },
    vertexShader: "varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
    fragmentShader: `
      varying vec2 at;
      uniform sampler2D shot; uniform float steps, pattern, contrast, colour, check;
      const float M[16] = float[16](0.0, 8.0, 2.0, 10.0, 12.0, 4.0, 14.0, 6.0, 3.0, 11.0, 1.0, 9.0, 15.0, 7.0, 13.0, 5.0);
      void main() {
        vec4 c = texture2D(shot, at);
        if (c.a < 0.5) { gl_FragColor = vec4(0.0); return; }
        if (check > 0.5) {
          // Light check: only how much light lands, never the colour of things. 1 is black and white with strong
          // contrast; 2 is false colour, in bands from dark to too bright, as on a camera monitor.
          float l = dot(c.rgb, vec3(0.299, 0.587, 0.114));
          if (check < 1.5) { l = pow(clamp((l - 0.05) / 0.7, 0.0, 1.0), 0.8); gl_FragColor = vec4(vec3(floor(l * 11.0 + 0.5) / 11.0), 1.0); return; }
          vec3 band = l < 0.13 ? vec3(0.03, 0.03, 0.06) : l < 0.3 ? vec3(0.23, 0.2, 0.62) : l < 0.5 ? vec3(0.16, 0.5, 0.66) : l < 0.72 ? vec3(0.3, 0.74, 0.36) : l < 0.9 ? vec3(1.0, 0.85, 0.24) : vec3(1.0, 0.3, 0.24);
          gl_FragColor = vec4(band, 1.0); return;
        }
        vec3 v = (c.rgb - 0.5) * contrast + 0.5;
        v = mix(vec3(dot(v, vec3(0.299, 0.587, 0.114))), v, colour);
        int i = int(mod(gl_FragCoord.x, 4.0)) + int(mod(gl_FragCoord.y, 4.0)) * 4;
        float d = ((M[i] + 0.5) / 16.0 - 0.5) * pattern;
        // The steps are closer together in the dark, where the eye tells them apart, so a dark room isn't all dots.
        v = floor(sqrt(clamp(v, 0.0, 1.0)) * steps + 0.5 + d) / steps;
        gl_FragColor = vec4(v * v, 1.0);
      }`,
  });
  const scene = new THREE.Scene(), quad = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), material);
  quad.frustumCulled = false; scene.add(quad);
  return { shot, material, scene, camera: new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1), w, h };
}

// Call it after a renderer has drawn its whole picture.
export function sixteen(renderer, check = 0) {
  if (!BITS.on && !check) return;
  const { x: w, y: h } = renderer.getDrawingBufferSize(V2);
  if (w < 2 || h < 2) return;
  let k = kits.get(renderer);
  if (!k || k.w !== w || k.h !== h) { if (k) { k.shot.dispose(); k.material.dispose(); } k = make(w, h); kits.set(renderer, k); }
  const view = renderer.getViewport(V4a), cut = renderer.getScissor(V4b), cutting = renderer.getScissorTest(), ratio = renderer.getPixelRatio(), clears = renderer.autoClear;
  k.material.uniforms.check.value = check;
  renderer.copyFramebufferToTexture(k.shot);
  renderer.setViewport(0, 0, w / ratio, h / ratio); renderer.setScissorTest(false); renderer.autoClear = false;
  renderer.render(k.scene, k.camera);
  renderer.autoClear = clears; renderer.setViewport(view); renderer.setScissor(cut); renderer.setScissorTest(cutting);
}
