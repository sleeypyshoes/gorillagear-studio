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

// Where it is, in %. A real slider would be asked for this, and would be sent its commands with link.
let at = 0;
let going = null;     // {from, began, seconds, along} while it moves

function tick() {
  if (!going) return;
  const time = (Date.now() - going.began) / 1000;
  at = going.along('slide', going.from, time);      // softly off and softly to a stop
  if (time >= going.seconds + 0.3) going = null;
  device.at({ slide: at });
}

kit({
  async connect() {
    device.axes([{ key: 'slide', label: 'Position', min: 0, max: 100, unit: '%', fastest: 25 }]);
    device.at({ slide: at });
    setInterval(tick, 50);
  },

  // Set off for a place, to be there in this many seconds. It returns at once: device.at says how far it is.
  async move(to, seconds, along) {
    going = { from: at, began: Date.now(), seconds, along };
  },

  async stop() {
    going = null;
    device.at({ slide: at });
  },
});
