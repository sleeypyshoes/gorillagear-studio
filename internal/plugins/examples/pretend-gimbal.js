/* suite-app
{
  "suite": 1,
  "id": "gorillagear.pretend-gimbal",
  "name": "Pretend gimbal",
  "what": "A gimbal that isn’t there, to turn a camera like a PTZ, on a tripod or on a slider",
  "kind": "plugin",
  "type": "kit",
  "by": "GORILLAGEAR",
  "version": "1.0.0",
  "for": ["multicam"],
  "kit": { "device": "gimbal", "connect": { "how": "none" } }
}
*/

const at = { pan: 0, tilt: 0, roll: 0 };      // degrees
let going = null;                             // {from, to, began, seconds, along} while it turns

function tick() {
  if (!going) return;
  const time = (Date.now() - going.began) / 1000;
  for (const k of Object.keys(going.to)) at[k] = going.along(k, going.from[k], time);      // softly off and softly to a stop
  if (time >= going.seconds + 0.3) going = null;
  device.at(at);
}

kit({
  async connect() {
    device.axes([
      { key: 'pan', label: 'Pan', min: -180, max: 180, unit: '°', fastest: 60 },
      { key: 'tilt', label: 'Tilt', min: -60, max: 60, unit: '°', fastest: 60 },
      { key: 'roll', label: 'Roll', min: -30, max: 30, unit: '°', fastest: 30 },
    ]);
    device.at(at);
    setInterval(tick, 50);
  },

  async move(to, seconds, along) {             // only the axes in to: the others stay where they are
    going = { from: { ...at }, to, began: Date.now(), seconds, along };
  },

  async stop() {
    going = null;
    device.at(at);
  },
});
