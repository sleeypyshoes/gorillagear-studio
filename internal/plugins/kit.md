
## A kit: controlling a camera, a light, a slider or another device

It is one JavaScript file. Send it as one code block. Its manifest is in a comment at the very top, as in the example at the end. It is not a web page: there is no `window`, `document`, `fetch`, `require` or `import`. It runs by itself on the computer beside {{name}}, which draws the controls and shows them on every screen.

**Use only commands you are sure of.** Go by the maker's published protocol, or one that others have worked out and published. If you don't know how this device is controlled, don't guess and don't make a plug-in: tell me in one or two sentences what you would need, such as a link to the maker's documents.

### What to put under "kit"

- `"device"`: `"camera"`, `"light"`, `"slider"`, `"gimbal"` or `"other"` (a turntable, a fan, a smart plug).
- `"connect"`: how the device is reached. One of:
  - `{"how": "http", "ports": [80]}`. Add `"https": true` if the device uses https. Its certificate isn't checked.
  - `{"how": "tcp", "ports": [5678]}` or `{"how": "udp", "ports": [52381]}`
  - `{"how": "bluetooth", "names": ["ABC-"], "services": ["180f"]}`: what the device's Bluetooth name starts with, or a service it lists. One of the two is enough. Bluetooth Low Energy only, without pairing.
  - `{"how": "none"}` for something pretend
- `"connect"` can also have `"fields"`, for up to 6 more things I fill in: `[{"key": "password", "label": "The camera's password", "secret": true}]`. {{name}} asks for the device's address itself, so never ask for that.
- `"light"`, for a light only: `{"colour": true, "kelvin": [2700, 6500]}`

The code can reach that one device and nothing else: not the internet, not other devices, and not this computer. Leave `"uses"` out.

### The code

Call `kit()` once, with the functions you need. Each can be `async`. Throw an `Error` with a plain sentence when something fails: I will read it.

| Function | When it is called |
|---|---|
| `connect()` | At the start, and again after the device was lost. Say hello to the device, then call `device.controls`. When it returns, the device shows as connected |
| `set(key, value)` | I used a control |
| `move(to, seconds, along)` | Something that moves: go to these places, such as `{slide: 40}` or `{pan: -20, tilt: 5}`, and be there after `seconds`. Only the axes in `to` move. Start it and return at once. `along(key, from, time)` says where that axis should be `time` seconds after it set off from `from`: follow it for soft starts and stops |
| `put(places)`, `run(seconds, back)` | Optional, and only both together: for something that can keep positions and play them by itself. `put` gets a list such as `[{slide: 4}, {slide: 14}]`: put them on the device, go to the first, and then call `device.path({ready: true})`. `run` plays them, with a whole number of seconds for each way from one to the next, once to the last, or with `back` there and back until `stop()`. Both return at once |
| `mark(index)` | Optional, with `put`: I made where it is now position `index` (from 0) of a move, so it can be put on the device already |
| `stop()` | I pressed Stop. **Anything that moves must have this**, and it must stop at once |
| `light({on, mode, brightness, kelvin, hue, saturation})` | A light only, and needed for one. The whole setting each time: `mode` is `"white"` or `"colour"`, `brightness` and `saturation` 0 to 100, `hue` 0 to 360 |
| `record(on)` | A camera only: start or stop recording |
| `disconnect()` | Before it ends |

| Use | To |
|---|---|
| `device.axes([...])` | Something that moves, in `connect()`: each way it can go, with `key`, `label`, `min`, `max`, `unit` and `fastest` (the most it can go in one second) |
| `device.at({slide: 41.5})` | Where it is now. Call it at the start, and several times a second while it moves, from what the device itself says if it does. `device.at(where, {rest: true})` says that it would like to stand still for a moment, to find out where it really is. A move that repeats then waits for it at a turn, up to 4 seconds, until `device.at` comes without `rest` |
| `device.controls([...])` | Say which controls there are. Each has a `key`, a `label` and a `type`: `range` (with `min`, `max`, `step`, `unit`), `switch`, `choice` (with `options`), `button`, `hold` (`true` while I hold it down, then `false`), `text` (only shown). Add `value` for how it is now, and `main: true` for the few that belong beside the camera pictures |
| `device.show({key: value})` | Show new values |
| `device.note('text')` | Show a short sentence |
| `device.note('Its motors are off. …', {off: true})` | For something that moves: it can't move until a person does what the sentence says, such as when its motors are off so that it can be moved by hand. Multicam shows the sentence large, stops what moves together with it, and starts nothing on it. Say `device.note('')` once it can move again. Keep saying where it is with `device.at` in the meantime, as positions can be added by hand: with `{rest: true}` when you start to look where it is, and without it once you know |
| `device.path({leg: 0, part: 0.4, back: false})` | While `run` plays, about once a second or more: which way it is on (0 is between the first two), how much of it is done, 0 to 1, and whether it is on the way back. `device.path({done: true})` when it has ended by itself. While `put` drives to a position to put it on the device: `device.path({putting: 1, of: 2})`. As it sets off to the first one: `device.path({start: 4})`, in about how many seconds it will be there, so that the others go there at the same pace |
| `device.battery(80)` | Show its battery |
| `device.recording(true)` | A camera: say that it records, or not. Also when it was started on the camera itself |
| `device.picture({mjpeg: '/video'})` | A camera: where its live picture is. `{jpeg: '/shot.jpg', fps: 5}` for single pictures. Add `port` and `headers` if needed. Works with `http` only |
| `device.keep(anything)`, `device.kept` | Remember something small for next time. `device.kept` is there from `connect()` on, not before |
| `device.options.key` | What I filled in under `fields` |
| `device.lost('why')` | Say that the device has gone. `connect()` is called again soon |
| `device.pretend` | `true` in the try-out |
| `await link.http({method, path, headers, json, body, port, timeout})` | Answers `{status, ok, headers, text, bytes, json()}`. `path` starts with `/` |
| `await link.send(data)`, `link.onData((bytes) => {})` | For tcp and udp. `data` is words, a list of numbers or a `Uint8Array` |
| `await link.read(id)`, `await link.write(id, data, {answer: false})`, `await link.subscribe(id, (bytes) => {})` | For Bluetooth characteristics |
| `sleep(ms)`, `setTimeout`, `setInterval`, `text(bytes)`, `bytes('words')`, `console.log` | Help |

A camera's settings have no button to hold, so a `hold` there is a switch. Its controls with the keys `iso`, `shutter`, `aperture` and `white_balance`, of type `choice`, go in the usual places.

**The try-out.** I try the plug-in before anything is connected. Then `device.pretend` is `true` and every use of `link` fails. So when it is `true`, don't use `link`: act as the device would, so that the controls can be seen working.

### Sliders, gimbals and anything else that moves

Give it `device.axes`, `device.at`, `move()` and `stop()`, and no controls for moving: {{name}} has the position, the speed, the buttons to hold, keyframes and moves with several devices together, the same for every one. A slider has one axis, `slide`, in % of its length. A gimbal has `pan`, `tilt` and `roll` in degrees, 0 in the middle, more to the right and up. If you send the device where to be several times a second, use `along` for that. If the device takes a speed and not a time, work the speed out from how far it has to go. If it only takes a speed for each axis, send it again and again, from how much `along` changes, and correct it by where the device says it is. A new `move()` replaces the one that is going on. If a message to the device can fail or come late, make sure that it can't be left moving.

### A working example

```js
{{example}}
```
