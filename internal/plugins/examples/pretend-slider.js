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

// ---- The slider itself. For a real one, this part is all that changes: the same names, with link inside them.
let speed = 20;       // how far it goes in a second, in %
let goal = null;      // where it is going, or null while it stands still
const motor = {
  at: 0,              // where the carriage is, 0 to 100
  async connect() {   // a real one: say hello, ask where it is, and set motor.at whenever it says so
    setInterval(() => {
      if (goal === null) return;
      const step = speed / 10;
      motor.at = Math.abs(goal - motor.at) <= step ? goal : motor.at + Math.sign(goal - motor.at) * step;
      if (motor.at === goal) { goal = null; arrived(); } else show();
    }, 100);
  },
  async go(to) { goal = to; },
  async stop() { goal = null; },
  async speed(value) { speed = value; },
};

// ---- The controls, the same for any slider
let points = { a: 10, b: 90 };
let to = null;        // where it was told to go, or null
let back = null;      // the other end, while it goes to and fro

const show = () => device.show({ position: Math.round(motor.at), moving: to === null ? 'Standing still' : `Going to ${Math.round(to)}%` });
async function go(where, other = null) {
  to = where;
  back = other;
  await motor.go(where);
  show();
}
async function halt() {
  to = back = null;
  await motor.stop();
  show();
}
function arrived() {   // motor calls it when it gets there
  const next = back, from = to;
  to = back = null;
  if (next !== null) go(next, from); else show();
}

kit({
  async connect() {
    points = { ...points, ...device.kept };
    await motor.connect();
    device.controls([
      { key: 'position', type: 'range', label: 'Position', min: 0, max: 100, unit: '%', value: motor.at, main: true },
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
  },

  async set(key, value) {
    if (key === 'position') await go(value);
    if (key === 'speed') { await motor.speed(value); device.show({ speed: value }); }
    if (key === 'to_a') await go(points.a);
    if (key === 'to_b') await go(points.b);
    if (key === 'to_and_fro') await go(points.b, points.a);
    if (key === 'left' || key === 'right') await (value ? go(key === 'left' ? 0 : 100) : halt());
    if (key === 'set_a' || key === 'set_b') {
      points[key === 'set_a' ? 'a' : 'b'] = motor.at;
      device.keep(points);
      device.note(`A is at ${Math.round(points.a)}%, B is at ${Math.round(points.b)}%`);
    }
  },

  stop: halt,
});
