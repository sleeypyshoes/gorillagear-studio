package plugins

const clock = `<!doctype html>
<html><head><meta charset="utf-8"><title>Take clock</title>
<script type="application/json" id="suite-app">
{"suite":1,"id":"mine.take-clock","name":"Take clock","what":"How long this take has been running","kind":"plugin","type":"page","version":"1.0.0","for":["multicam"],"uses":{"take.log":1}}
</script></head><body><b id="t">--:--</b></body></html>`

const lights = `{"suite":1,"id":"mine.upright","name":"Upright","kind":"plugin","type":"pack","version":"1.0.0","for":["multicam"],"pack":{"layout":"9:16"}}`
