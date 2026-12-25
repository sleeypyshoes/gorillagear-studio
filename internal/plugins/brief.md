Please make a plug-in for {{name}}, part of GORILLAGEAR Studio, a free and open source suite for filming.

What it should do:

{{want}}

## What to send back

{{how}}

Make a **page** if it shows something. That is one complete HTML file, starting with `<!doctype html>` and ending with `</html>`, with all its CSS and JavaScript inside. It can't use cookies or browser storage. Attributes like `onclick` don't work, so use `addEventListener`.

Make a **pack** only if it is settings and nothing else. That is one JSON block: the manifest below with `"type": "pack"`, and the settings under `"pack"`.

## What a plug-in like this can't do

- It has no internet at all. It can't load, send or look up anything.
- It can't control anything. It only shows what {{name}} tells it, so it can't start a recording, change camera or move a light.

If what I asked for needs either of those, don't make a plug-in. Tell me in one or two sentences what isn't possible.

## The manifest

Put this inside the page, in the `<head>`. Change the id, name and what:

```html
<script type="application/json" id="suite-app">
{
  "suite": 1,
  "id": "mine.short-name",
  "name": "Short name",
  "what": "What it does, in a few words",
  "kind": "plugin",
  "type": "page",
  "version": "1.0.0",
  "for": ["{{app}}"],
  "uses": {"{{use}}": 1}
}
</script>
```

`uses` lists what the plug-in needs. Ask only for what it really uses, and leave it as `{}` if it needs nothing. This is everything {{name}} can give:

{{can}}
## How messages arrive

{{name}} sends each one to the page. Nothing else is sent, and the page can't send anything back:

```js
addEventListener('message', (e) => {
  if (e.data?.suite !== 1) return;
  const { event, data } = e.data;
  // use event and data here
});
```

The first is always `hello`, even with an empty `uses`:

`{"suite":1,"event":"hello","data":{"app":"{{app}}","recording":false,"colours":{"panel":"#161424","text":"#F3F1FF","muted":"#A9A6C4","accent":"#5442D6","warn":"#FF9F43"}}}`

`elapsed_ms` counts from the start of the take. Keep your own clock running between messages.

## How it should look

- It is shown in a panel of any size, from 300 by 200 pixels up. Fill it, and never scroll sideways.
- Use the colours from `hello`: `panel` behind everything, then `text`, `muted` for quiet text, `accent` to highlight and `warn` for warnings. Start with the ones above. Use the system font.
- Large, plain and readable from across a room. No instructions on screen.
- Before the first message arrives, show a calm waiting state.
