/* suite-app
{
  "suite": 1,
  "id": "gorillagear.pretend-slider",
  "name": "Pretend slider",
  "what": "A camera slider that isn’t there, to see how plug-ins control kit",
  "kind": "plugin",
  "type": "kit",
  "by": "GORILLAGEAR",
  "version": "1.0.0",
  "for": ["multicam"],
  "kit": { "device": "slider", "connect": { "how": "none" } }
}
*/

// It moves a number instead of a camera. A real one would send its commands with link, where this one changes `at`.
let at = 0;           // where the carriage is, 0 to 100
let speed = 20;       // how far it goes in a second
let goal = null;      // where it is going, or null while it stands still
let back = null;      // the other end, while it goes to and fro
let points = { a: 10, b: 90 };

const show = () => device.show({ position: Math.round(at), moving: goal === null ? 'Standing still' : `Going to ${Math.round(goal)}` });
const go = (to) => { goal = to; show(); };

function halt() {
  goal = back = null;
  show();
}

kit({
  connect() {
    points = { ...points, ...device.kept };
    device.controls([
      { key: 'position', type: 'range', label: 'Position', min: 0, max: 100, unit: '%', value: at, main: true },
      { key: 'speed', type: 'range', label: 'Speed', min: 1, max: 50, unit: '%', value: speed },
      { key: 'to_a', type: 'button', label: 'Go to A', main: true },
      { key: 'to_b', type: 'button', label: 'Go to B', main: true },
      { key: 'to_and_fro', type: 'button', label: 'A to B and back', main: true },
      { key: 'left', type: 'hold', label: 'Move left' },
      { key: 'right', type: 'hold', label: 'Move right' },
      { key: 'set_a', type: 'button', label: 'Set A here' },
      { key: 'set_b', type: 'button', label: 'Set B here' },
      { key: 'moving', type: 'text', label: 'Now' },
    ]);
    show();
    setInterval(() => {
      if (goal === null) return;
      const step = speed / 10;
      at = Math.abs(goal - at) <= step ? goal : at + Math.sign(goal - at) * step;
      if (at === goal) [goal, back] = [back, back === null ? null : goal];
      show();
    }, 100);
  },

  set(key, value) {
    if (key === 'position') { back = null; go(value); }
    if (key === 'speed') { speed = value; device.show({ speed }); }
    if (key === 'to_a') { back = null; go(points.a); }
    if (key === 'to_b') { back = null; go(points.b); }
    if (key === 'to_and_fro') { back = points.a; go(points.b); }
    if (key === 'left' || key === 'right') { back = null; if (value) go(key === 'left' ? 0 : 100); else halt(); }
    if (key === 'set_a' || key === 'set_b') {
      points[key === 'set_a' ? 'a' : 'b'] = at;
      device.keep(points);
      device.note(`A is at ${Math.round(points.a)}%, B is at ${Math.round(points.b)}%`);
    }
  },

  stop: halt,
});
