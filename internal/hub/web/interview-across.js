// A guest's recordings, straight from their browser to the host's call screen, when the two aren't on the same network. It is a
// connection of its own beside the call's, so that a call that is made again doesn't cut it off, and it goes on after the call.
// The call screen hands each piece on to Studio, and says what Studio said.
const PART = 16384, FULL = 1 << 20; // what every browser takes at once, and how much may wait to go
const SLOW = 2e6, LEAST = 3e5, MOST = 5e7; // bits a second while there is a call to leave room for
const WAIT = 60000;
const later = (ms) => new Promise((ok) => setTimeout(ok, ms));
const gone = () => new Error('The other end isn’t there.');

export class Across {
  /** host: this end takes the pieces, and gives them to take(path, bytes). busy() says that a call is on. */
  constructor({ host, take, busy = () => false, told = () => {} }) {
    Object.assign(this, { host, take, busy, told, to: '', id: '', pc: null, line: null, early: [], turn: Promise.resolve(), n: 0, asked: new Map(), rate: SLOW, quick: Infinity });
  }

  get open() { return this.line?.readyState === 'open'; }

  /** By what letters get to the other end: post(to, letter). */
  by(post, servers) { Object.assign(this, { post, servers }); }

  /** The other end's page, as Studio has it now. */
  async news(peer) {
    if (!this.host) return;
    if (!peer) { if (!this.open) this.close(); return; } // a page that is quiet for a moment may still be sending
    if (peer === this.to && this.pc && !['failed', 'closed'].includes(this.pc.connectionState) && (this.open || Date.now() - this.since < 20000)) return; // or what was sent was lost, and it's done again
    this.to = peer;
    this.since = Date.now();
    const id = [...crypto.getRandomValues(new Uint8Array(8))].map((x) => x.toString(16).padStart(2, '0')).join('');
    const pc = await this.#begin(id);
    this.#use(pc.createDataChannel('pieces'));
    await pc.setLocalDescription();
    await this.#say({ sdp: pc.localDescription });
  }

  async #begin(id) {
    this.close();
    const iceServers = await this.servers(), pc = this.pc = new RTCPeerConnection({ iceServers });
    Object.assign(this, { id, early: [], quick: Infinity });
    pc.onicecandidate = ({ candidate }) => candidate && pc === this.pc && this.#say({ ice: candidate }).catch(() => {});
    pc.ondatachannel = ({ channel }) => this.#use(channel);
    pc.onconnectionstatechange = () => { if (pc === this.pc && pc.connectionState === 'failed') { this.close(); this.told(); } }; // the next news makes it again
    return pc;
  }

  #say(more) { return this.post(this.to, { across: this.id, ...more }); }

  async read(from, { across, sdp, ice }) {
    if (sdp?.type === 'offer' && !this.host) {
      this.to = from;
      const pc = await this.#begin(across);
      await pc.setRemoteDescription(sdp);
      await pc.setLocalDescription();
      await this.#say({ sdp: pc.localDescription });
    } else if (across !== this.id || !this.pc) return;
    else if (sdp) await this.pc.setRemoteDescription(sdp);
    else if (ice) { if (this.pc.remoteDescription) await this.pc.addIceCandidate(ice); else this.early.push(ice); return; }
    for (const x of this.early.splice(0)) await this.pc.addIceCandidate(x);
  }

  #use(line) {
    this.line = line;
    line.binaryType = 'arraybuffer';
    line.bufferedAmountLowThreshold = FULL / 4;
    line.onopen = () => this.told();
    line.onclose = () => { if (line === this.line) this.close(); this.told(); };
    let coming = null;
    line.onmessage = async ({ data }) => {
      if (!this.host) { const { n, ...got } = JSON.parse(data); this.asked.get(n)?.(got); return; }
      if (typeof data === 'string') { coming = { ...JSON.parse(data), parts: [], have: 0 }; return; }
      if (!coming) return;
      coming.parts.push(data);
      coming.have += data.byteLength;
      if (coming.have < coming.size) return;
      const { n, path, parts } = coming;
      coming = null;
      let said;
      try { said = { data: await this.take(path, await new Blob(parts).arrayBuffer()) }; } catch (e) { said = { error: e.message, said: !!e.said }; }
      if (line.readyState === 'open') line.send(JSON.stringify({ n, ...said }));
    };
  }

  /** Sends one piece across, and gives what Studio said to it. */
  send(path, bytes) { return (this.turn = this.turn.catch(() => {}).then(() => this.#send(path, bytes))); }

  async #send(path, bytes) {
    for (const end = Date.now() + 15000; !this.open;) { if (Date.now() > end) throw gone(); await later(200); }
    const line = this.line, n = ++this.n;
    line.send(JSON.stringify({ n, path, size: bytes.byteLength }));
    let next = performance.now();
    for (let at = 0; at < bytes.byteLength; at += PART) {
      const busy = this.busy();
      if (busy) {
        await this.#pace();
        next = Math.max(next, performance.now() - 200) + PART * 8000 / this.rate;
        if (next > performance.now() + 20) await later(next - performance.now());
      }
      while (line.bufferedAmount > (busy ? PART * 4 : FULL)) { if (line.readyState !== 'open') throw gone(); await later(10); }
      if (line.readyState !== 'open') throw gone();
      line.send(bytes.slice(at, at + PART));
    }
    const got = await new Promise((ok, no) => {
      const late = setTimeout(() => no(gone()), WAIT), look = setInterval(() => line.readyState !== 'open' && no(gone()), 500);
      this.asked.set(n, (x) => { clearTimeout(late); clearInterval(look); ok(x); });
    }).finally(() => this.asked.delete(n));
    if (got.error) throw Object.assign(new Error(got.error), { said: got.said });
    return got.data;
  }

  // The call comes first. When answers start to take longer the way is full, so less is sent; when they don't, a little more.
  #paced = 0;
  async #pace() {
    if (Date.now() - this.#paced < 2500) return;
    this.#paced = Date.now();
    let trip;
    for (const s of (await this.pc?.getStats().catch(() => null))?.values() || []) if (s.type === 'candidate-pair' && s.nominated && s.currentRoundTripTime) trip = s.currentRoundTripTime * 1000;
    if (!trip) return;
    this.quick = Math.min(this.quick, trip);
    this.rate = Math.min(MOST, Math.max(LEAST, this.rate * (trip > this.quick + 80 ? 0.6 : 1.15)));
  }

  close() {
    const { pc, line } = this;
    Object.assign(this, { pc: null, line: null });
    line?.close();
    pc?.close();
  }
}
