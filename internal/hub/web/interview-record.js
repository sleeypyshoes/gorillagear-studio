// Recording in the browser, for either end of an interview. Every piece is saved here first, in the browser's own store on this
// device, and sent as it is made. What hasn't been sent is still here if the connection goes, the page closes or the browser
// stops, and goes the next time the page is opened. A device keeps it all until the other end has the whole recording.
const PIECE = 2000; // milliseconds of recording in each
const OLD = 14 * 864e5; // how long what was never sent is kept
const ROOM = 600e6; // with less than this left, what has been sent already is let go of

const opened = new Promise((ok, no) => {
  const r = indexedDB.open('interviews', 1);
  r.onupgradeneeded = () => { r.result.createObjectStore('pieces'); r.result.createObjectStore('recordings', { keyPath: 'id' }); };
  r.onsuccess = () => ok(r.result);
  r.onerror = () => no(r.error);
});
async function store(name, mode, use) {
  const db = await opened;
  return new Promise((ok, no) => {
    const t = db.transaction(name, mode, { durability: 'strict' }), q = use(t.objectStore(name));
    t.oncomplete = () => ok(q?.result);
    t.onerror = t.onabort = () => no(t.error || new Error('This browser couldn’t save it.'));
  });
}
const at = (id, n) => `${id}/${String(n).padStart(7, '0')}`;
const range = (id, from = 0) => IDBKeyRange.bound(at(id, from), at(id, 9999999));
const put = (rec) => store('recordings', 'readwrite', (s) => s.put(rec));
const all = () => store('recordings', 'readonly', (s) => s.getAll());
const later = (ms) => new Promise((ok) => setTimeout(ok, ms));

// The first are what every editor opens.
const VIDEO = ['video/mp4;codecs=avc1.640028,mp4a.40.2', 'video/mp4;codecs=avc1.42E01F,mp4a.40.2', 'video/mp4;codecs=avc1.640028,opus', 'video/mp4;codecs=avc1.42E01F,opus', 'video/mp4;codecs=vp9,opus', 'video/mp4'];
const AUDIO = ['audio/mp4;codecs=mp4a.40.2', 'audio/mp4;codecs=opus', 'audio/mp4'];
const kindOf = (list) => list.find((k) => window.MediaRecorder?.isTypeSupported(k));
export const canRecord = () => !!(kindOf(VIDEO) && kindOf(AUDIO) && window.indexedDB && navigator.mediaDevices);

export class Recordings {
  /** ask(path, options) asks the other end. told() is called whenever something moved. away: it all goes over the internet. */
  constructor(ask, told, away = false) {
    Object.assign(this, { ask, told, far: away, talk: '', live: new Map(), sent: new Map(), list: [], problem: '', away: false });
    this.#clear();
    this.#send();
  }

  async #clear() {
    for (const r of await all().catch(() => [])) if (Date.now() - r.began > OLD) await this.#forget(r.id);
  }
  async #forget(id) {
    await store('pieces', 'readwrite', (s) => s.delete(range(id)));
    await store('recordings', 'readwrite', (s) => s.delete(id));
  }

  /** Starts a recording, and gives what stops it. */
  async start(who, take, stream) {
    const kind = kindOf(stream.getVideoTracks().length ? VIDEO : AUDIO);
    const id = `${who}-${take}-${[...crypto.getRandomValues(new Uint8Array(8))].map((x) => (x % 36).toString(36)).join('')}`;
    const rec = { id, talk: this.talk, who, take, kind, made: 0, size: 0, ended: false, done: false, began: Date.now() };
    const r = new MediaRecorder(stream, { mimeType: kind, videoBitsPerSecond: this.far ? 6e6 : 10e6, audioBitsPerSecond: 192e3, videoKeyFrameIntervalDuration: PIECE });
    let turn = put(rec);
    const next = (f) => { turn = turn.then(f).catch((e) => { this.problem = e?.name === 'QuotaExceededError' ? 'This device is full, so the recording can’t go on.' : 'This browser couldn’t save the recording.'; this.told(); if (r.state !== 'inactive') r.stop(); }); };
    this.live.set(id, rec);
    const over = new Promise((ok) => {
      r.ondataavailable = ({ data }) => data.size && next(async () => {
        await store('pieces', 'readwrite', (s) => s.put(data, at(id, rec.made))).catch(async () => {
          const bytes = await data.arrayBuffer(); // some browsers can't keep the one but can keep the other
          await store('pieces', 'readwrite', (s) => s.put(bytes, at(id, rec.made)));
        });
        rec.made++;
        rec.seconds = (Date.now() - rec.began) / 1000;
        rec.size += data.size;
        await put({ ...rec });
        this.told();
      });
      r.onstop = () => { next(async () => { rec.ended = true; await put({ ...rec }); this.live.delete(id); this.told(); }); turn.then(ok); };
      r.onerror = () => { rec.cut = true; if (r.state !== 'inactive') r.stop(); };
    });
    navigator.locks?.request(id, () => over).catch(() => {}); // how another tab knows that this one is making it
    r.start(PIECE);
    this.told();
    return { id, stop: () => { if (r.state !== 'inactive') r.stop(); return over; }, get on() { return r.state !== 'inactive'; } };
  }

  // One piece after another, for as long as the page is open.
  async #send() {
    for (;;) {
      try {
        const list = (await all()).filter((r) => r.talk === this.talk);
        this.list = list;
        for (const r of list) if (!r.done) await this.#sendOne(r);
        this.away = false;
      } catch (e) { this.away = !e.said; if (e.said) this.refused = e.message; }
      this.told();
      await later(this.away || this.far ? 2000 : 400);
    }
  }

  async #sendOne(was) {
    let { have, done } = await this.ask(`/pieces/${was.id}`);
    this.#mark(was.id, have);
    const now = () => this.live.get(was.id) || was;
    while (!done && have < now().made) {
      const piece = await store('pieces', 'readonly', (s) => s.get(at(was.id, have)));
      if (!piece) break; // gone from this browser: what the other end has is all there will be
      const bytes = piece instanceof Blob ? await piece.arrayBuffer() : piece;
      const sum = [...new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))].map((x) => x.toString(16).padStart(2, '0')).join('');
      const sent = have;
      ({ have, done } = await this.ask(`/pieces/${was.id}/${have}?${new URLSearchParams({ made: now().made, type: was.kind, sum })}`, { bytes }));
      this.refused = '';
      this.#mark(was.id, have);
      if (have > sent) this.#makeRoom(was.id, have);
    }
    if (done) { await put({ ...was, done: true }); this.#mark(was.id, was.made, true); return; }
    // One that no page is making any more, and has no end, was cut off.
    if (this.live.has(was.id) || (await navigator.locks?.query())?.held.some((l) => l.name === was.id)) return;
    const fresh = await store('recordings', 'readonly', (s) => s.get(was.id));
    const missing = have < fresh.made;
    ({ done } = await this.ask(`/pieces/${was.id}/end`, { json: { of: have, cut: !!(fresh.cut || !fresh.ended || missing) } }));
    if (done || !fresh.made) { await put({ ...fresh, done: true }); this.#mark(was.id, fresh.made, true); }
  }

  #mark(id, sent, done = false) {
    this.sent.set(id, sent);
    const r = this.list.find((x) => x.id === id);
    if (r && done) r.done = true;
    this.told();
  }

  #checked = 0;
  async #makeRoom(id, have) {
    if (Date.now() - this.#checked < 20000) return;
    this.#checked = Date.now();
    const { quota = Infinity, usage = 0 } = await navigator.storage?.estimate?.().catch(() => ({})) || {};
    if (quota - usage > ROOM) return;
    await store('pieces', 'readwrite', (s) => s.delete(IDBKeyRange.bound(at(id, 0), at(id, have - 1))));
  }

  /** How it stands: pieces made and sent, for this interview. */
  count() {
    const list = this.list.map((r) => ({ ...r, made: Math.max(r.made, this.live.get(r.id)?.made || 0), seconds: this.live.get(r.id)?.seconds || r.seconds || 0 }));
    const sum = (of) => list.reduce((n, r) => n + of(r), 0), sent = (r) => (r.done ? r.made : Math.min(this.sent.get(r.id) || 0, r.made));
    return { made: sum((r) => r.made), sent: sum(sent), all: list.every((r) => r.done), some: list.length > 0, seconds: sum((r) => r.seconds), sentSeconds: sum((r) => (r.made ? r.seconds * sent(r) / r.made : 0)) };
  }

  /** What is still whole on this device, as files the person can keep. */
  async files() {
    const out = [];
    for (const r of await all()) {
      if (r.talk !== this.talk || !r.made) continue;
      const pieces = await store('pieces', 'readonly', (s) => s.getAll(range(r.id)));
      if (pieces.length === r.made) out.push({ name: `My recording ${r.take}.mp4`, blob: new Blob(pieces, { type: r.kind.split(';')[0] }) });
    }
    return out;
  }
}
