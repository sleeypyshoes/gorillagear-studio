// The call between the two browsers. Picture and sound go straight from one to the other; Studio only passes on what they
// need to find each other. The host's end always makes the call, and makes it again when it breaks.
const later = (ms) => new Promise((ok) => setTimeout(ok, ms));
export const newID = () => [...crypto.getRandomValues(new Uint8Array(12))].map((x) => x.toString(16).padStart(2, '0')).join('');

/** Asks the hub, from the address given. A refusal in words has .said. */
export const asker = (base, headers = {}) => async (path, { json, bytes, signal } = {}) => {
  const send = json !== undefined || bytes !== undefined;
  const res = await fetch(base + path, { cache: 'no-store', signal, headers: { ...headers, ...(send && { 'Content-Type': bytes ? 'application/octet-stream' : 'application/json' }) },
    ...(send && { method: 'POST', body: bytes || JSON.stringify(json) }) });
  const data = await res.json().catch(() => undefined);
  if (!res.ok) throw Object.assign(new Error(data?.error || 'Something went wrong.'), { said: !!data?.error && res.status < 500, status: res.status, pin: data?.needs_pin });
  if (data === undefined) throw new Error('The answer was cut off.');
  return data;
};

export class Call {
  /** host: this end makes the call. news(n) hears everything Studio says; theirs(stream) gets the other end's picture. across: how recordings go straight over. */
  constructor({ ask, host, news, theirs, state = () => {}, across = null }) {
    Object.assign(this, { ask, host, news, theirs, state, across, page: newID(), stream: null, to: '', id: '', pc: null, early: [], stopped: false });
    across?.by((to, data) => this.ask('/post', { json: { page: this.page, to, data } }), () => this.servers()); // before the first letter is read
  }

  /** Begins to listen, and carries on through lost connections. */
  async listen() {
    let turn = -1, read = 0, sat = false;
    while (!this.stopped) {
      try {
        if (!sat) { await this.ask('/sit', { json: { page: this.page } }); sat = true; }
        const n = await this.ask(`/news?${new URLSearchParams({ page: this.page, since: turn, read })}`, { signal: AbortSignal.timeout(25000) });
        if (n.moved) { if (this.known) { this.stop(); this.news({ moved: true }); return; } sat = false; await later(500); continue; } // or Studio was started again
        this.known = true;
        this.lost = false;
        turn = n.turn;
        this.skew = n.now - Date.now();
        for (const l of n.letters) { read = Math.max(read, l.n); await this.#read(l).catch((e) => console.warn('call', e)); }
        this.news(n);
        this.across?.news(n.across || '').catch((e) => console.warn('across', e));
        if (this.host) await this.#ring(n.peer);
        else if (!n.peer) this.#hangUp();
      } catch (e) {
        if (e.status === 403 || e.status === 410) { this.stop(); this.news({ out: true }); return; }
        if (e.said) sat = false;
        if (!this.lost) { this.lost = true; this.news({ lost: true }); }
        await later(1000);
      }
    }
  }

  #found = null;
  /** What the browser finds the other end by. At home it's nothing. */
  async servers() {
    if (!this.#found?.list?.length || Date.now() - this.#found.at > 36e5) this.#found = { at: Date.now(), list: (await this.ask('/find')).servers };
    return this.#found.list;
  }

  /** Whether there's a relay for when no direct way works. */
  get relayed() { return !!this.#found?.list?.some((s) => [s.urls].flat().some((u) => u.startsWith('turn'))); }

  /** The picture and sound to send. They can change during a call. */
  async use(stream) {
    this.stream = stream;
    if (!this.pc) return;
    for (const t of stream.getTracks()) {
      const s = this.pc.getSenders().find((x) => x.track?.kind === t.kind);
      if (s) await s.replaceTrack(t); else if (this.host) { this.to = ''; return; } // with one more, it has to ring again
    }
  }

  async #ring(peer) {
    if (peer === this.to && !this.broken) return;
    if (!peer) { this.#hangUp(); return; }
    if (!this.stream) return;
    this.broken = false;
    this.to = peer;
    await this.#open(newID());
    await this.pc.setLocalDescription();
    await this.#post({ call: this.id, sdp: this.pc.localDescription });
  }

  async #open(id) {
    const iceServers = await this.servers();
    this.pc?.close();
    const pc = this.pc = new RTCPeerConnection({ iceServers });
    Object.assign(this, { id, early: [] });
    for (const t of this.stream.getTracks()) pc.addTrack(t, this.stream);
    const got = new MediaStream();
    pc.ontrack = ({ track, receiver }) => { got.addTrack(track); if ('jitterBufferTarget' in receiver) receiver.jitterBufferTarget = 0; this.theirs(got); };
    pc.onicecandidate = ({ candidate }) => candidate && this.#post({ call: id, ice: candidate }).catch(() => {});
    pc.onconnectionstatechange = () => {
      if (pc !== this.pc) return;
      if (pc.connectionState === 'connected') this.blocked = false; else if (pc.connectionState === 'failed') this.blocked = true; // no way between the two networks
      this.state(pc.connectionState);
      if (pc.connectionState !== 'failed' && pc.connectionState !== 'disconnected') return;
      const wait = pc.connectionState === 'failed' ? 500 : 5000;
      setTimeout(() => { if (pc === this.pc && this.host && ['failed', 'disconnected'].includes(pc.connectionState)) { this.broken = true; this.#ring(this.to).catch(() => { this.broken = true; }); } }, wait);
    };
  }

  async #read({ from, data }) {
    if (data.across) return this.across?.read(from, data);
    if (data.sdp?.type === 'offer' && !this.host) {
      if (!this.stream) return;
      this.to = from;
      await this.#open(data.call);
      await this.pc.setRemoteDescription(data.sdp);
      await this.pc.setLocalDescription();
      await this.#post({ call: data.call, sdp: this.pc.localDescription });
    } else if (data.call !== this.id || !this.pc) return; // of a call that is over
    else if (data.sdp) await this.pc.setRemoteDescription(data.sdp);
    else if (data.ice) { if (this.pc.remoteDescription) await this.pc.addIceCandidate(data.ice); else this.early.push(data.ice); return; }
    for (const ice of this.early.splice(0)) await this.pc.addIceCandidate(ice);
  }

  #post(data) { return this.ask('/post', { json: { page: this.page, to: this.to, data } }); }
  #hangUp() { if (!this.pc) return; this.pc.close(); Object.assign(this, { pc: null, to: '', id: '' }); this.state('gone'); }
  stop() { this.stopped = true; this.#hangUp(); }
}

/** Minutes and seconds since then, by the hub's clock. */
export function clock(since, skew = 0) {
  const s = Math.max(0, Math.floor((Date.now() + skew - since) / 1000)), two = (n) => String(n).padStart(2, '0');
  return `${s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}` : Math.floor(s / 60)}:${two(s % 60)}`;
}

/** Keeps the screen on, where a browser can. */
export function stayAwake() {
  let lock = null;
  const hold = async () => { if (!document.hidden && !lock) { lock = await navigator.wakeLock?.request('screen').catch(() => null); lock?.addEventListener('release', () => { lock = null; }); } };
  document.addEventListener('visibilitychange', hold);
  hold();
}

const TALK = -50, LOUD = -18, HUSH = -35; // dB: somebody speaking, as loud as it should get at times, and the other end quiet
/** How loud a stream is, and over the last half minute whether whoever speaks into it is too quiet to use. */
export class Ear {
  constructor(sound, stream) {
    this.look = sound.createAnalyser();
    this.look.fftSize = 8192; // more than is heard between two looks
    this.data = new Float32Array(this.look.fftSize);
    this.from = sound.createMediaStreamSource(stream);
    this.from.connect(this.look);
    this.past = [];
    this.sounded = Date.now();
  }
  /** Looks again, about ten times a second. other: how loud the other end is, whose voice may come out of a loudspeaker here. */
  hear(other = -100) {
    this.look.getFloatTimeDomainData(this.data);
    let top = 0;
    for (const x of this.data) top = Math.max(top, Math.abs(x));
    this.now = 20 * Math.log10(top + 1e-5);
    if (this.now > -65) this.sounded = Date.now();
    this.past.push(other > HUSH ? -100 : this.now);
    if (this.past.length > 300) this.past.shift();
    return this.now;
  }
  get peak() { return this.past.length ? Math.max(...this.past.slice(-50)) : -100; }
  get quiet() { return this.past.filter((x) => x > TALK).length > 40 && Math.max(...this.past) < LOUD; }
  /** Nothing at all for ten seconds, which even a silent room isn't. */
  get silent() { return Date.now() - this.sounded > 10000; }
  /** For a bar, 0 to 100. */
  get part() { return Math.max(0, Math.min(100, (this.now + 60) / 60 * 100)) || 0; }
  close() { this.from.disconnect(); }
}

/** Frames a second that a video really shows, counted for that long. 0 when this browser can't say. */
export function frames(video, ms = 2000) {
  if (!video.requestVideoFrameCallback) return Promise.resolve(0);
  return new Promise((ok) => {
    let first = null, last = null, over = false;
    const end = () => { over = true; ok(first && last.at - first.at > 400 ? 1000 * (last.n - first.n) / (last.at - first.at) : 0); };
    const next = (at, f) => { last = { at, n: f.presentedFrames }; first ||= last; if (!over) video.requestVideoFrameCallback(next); };
    video.requestVideoFrameCallback(next);
    setTimeout(end, ms);
  });
}
