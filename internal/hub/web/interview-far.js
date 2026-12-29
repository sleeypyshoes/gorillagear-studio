// A guest with an ordinary link. VDO.Ninja, a free service, introduces the guest's page to the host's call screen, by its own
// toolkit (vdoninja-sdk.min.js). It is given nothing but what the two browsers need to find each other, locked with a word made from
// the link's key, which it never sees. After that the two talk straight to each other, or through its relay where their networks
// don't allow that. The guest's page asks Studio its questions along this line, and the call screen hands them on.
const later = (ms) => new Promise((ok) => setTimeout(ok, ms));
const QUIET = 9000; // with nothing heard for this long the other end has gone
const EARLY = 45000; // how long to wait to be introduced before asking again
const MOST = 16; // questions of one page at a time
const LONGEST = 20000; // to get to VDO.Ninja itself
const gone = () => new Error('The other end isn’t there.');

let toolkit;
const ninja = () => (toolkit ||= new Promise((ok, no) => {
  if (window.VDONinjaSDK) { ok(window.VDONinjaSDK); return; }
  const s = Object.assign(document.createElement('script'), { src: new URL('vdoninja-sdk.min.js', import.meta.url).href });
  s.onload = () => ok(window.VDONinjaSDK);
  s.onerror = () => { toolkit = null; s.remove(); no(gone()); };
  document.head.append(s);
}));

const hash = async (text) => [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)))].map((x) => x.toString(16).padStart(2, '0')).join('');

// What both ends share: getting to VDO.Ninja, and what it says the browsers can find each other by.
class Line {
  constructor(key) { Object.assign(this, { key, on: true, up: false, sdk: null, pc: null, begun: 0 }); }

  /** Gets to VDO.Ninja, or gives up in time to try again. */
  begin() { return Promise.race([this.#begin(), later(LONGEST).then(() => { throw gone(); })]); }

  async #begin() {
    this.begun = Date.now();
    this.end();
    const SDK = await ninja();
    const sdk = this.sdk = new SDK({ salt: 'gorillagear-studio', password: await hash(`word ${this.key}`) }), mine = () => sdk === this.sdk;
    sdk.addEventListener('peerConnected', ({ detail }) => { if (mine() && detail.connection?.pc) this.pc = detail.connection.pc; });
    this.hears(sdk, mine);
    await sdk.connect();
    return { sdk, mine, id: `studio${(await hash(`place ${this.key}`)).slice(0, 40)}` };
  }

  /** What the call's own connections look for a way by: the same as this one. */
  get servers() { return this.pc?.getConfiguration().iceServers || []; }

  end() { const { sdk } = this; Object.assign(this, { sdk: null, up: false }); Promise.resolve(sdk?.disconnect()).catch(() => {}); }
  stop() { this.on = false; this.end(); }
}

/** The guest's end. told() is called when the way to the host comes or goes. */
export class FarGuest extends Line {
  constructor(key, told = () => {}) {
    super(key);
    Object.assign(this, { told, line: null, n: 0, asked: new Map(), heard: 0, reached: 0, failed: false });
    this.#keep();
  }

  hears(sdk, mine) {
    let opening = false;
    sdk.addEventListener('dataChannelOpen', async ({ detail }) => {
      if (!mine() || this.line || opening) return;
      opening = true;
      const line = await sdk.openChannel(detail.uuid, 'studio').catch(() => null);
      opening = false;
      if (!line || !mine()) return;
      this.line = line;
      line.onmessage = ({ data }) => {
        this.heard = Date.now();
        const got = JSON.parse(data);
        if (got.n) this.asked.get(got.n)?.(got);
      };
      line.onclose = () => this.#drop(line);
      this.heard = Date.now();
      this.up = true;
      this.told();
    });
  }

  #drop(line) {
    if (line !== this.line) return;
    this.line = null;
    this.up = false;
    this.begun = 0; // look for them again now
    for (const no of [...this.asked.values()]) no(null);
    this.told();
  }

  async #keep() {
    for (; this.on; await later(1500)) {
      try {
        if (this.line) {
          if (Date.now() - this.heard > QUIET) this.#drop(this.line); else if (this.up) this.line.send('{"ping":1}');
        } else if (Date.now() - this.begun > EARLY) {
          const { sdk, id } = await this.begin();
          Object.assign(this, { reached: this.reached || Date.now(), failed: false });
          sdk.view(id, { dataOnly: true }).catch(() => {}); // it waits for a call screen that isn't open yet
        }
      } catch { Object.assign(this, { reached: 0, failed: true }); this.begun = Date.now() - EARLY + 4000; this.told(); }
    }
  }

  end() { const { line } = this; this.line = null; line?.close(); super.end(); }

  /** Asks Studio along the line, as asker() in interview-call.js does over the network. */
  asker(token = '') {
    return async (path, { json, signal } = {}) => {
      if (path === '/find') return { servers: this.servers };
      if (!this.up) throw Object.assign(gone(), { unsent: true });
      const n = ++this.n;
      const got = await new Promise((ok) => {
        this.asked.set(n, ok);
        const late = signal || AbortSignal.timeout(20000);
        late.addEventListener('abort', () => ok(null), { once: true });
        try { this.line.send(JSON.stringify({ n, method: json === undefined ? 'GET' : 'POST', path, token, body: json === undefined ? '' : JSON.stringify(json) })); } catch { ok(null); }
      }).finally(() => this.asked.delete(n));
      if (!got) throw gone();
      if (got.status !== 200) throw Object.assign(new Error(got.data?.error || 'Something went wrong.'), { said: !!got.data?.error && got.status < 500, status: got.status });
      return got.data;
    };
  }
}

/** The host's end, in the call screen. ask() asks Studio. */
export class FarHost extends Line {
  constructor(key, ask) {
    super(key);
    Object.assign(this, { ask, lines: new Set() });
    this.#keep();
  }

  hears(sdk, mine) {
    sdk.addEventListener('channelOpen', ({ detail }) => { if (mine() && /studio$/.test(detail.label)) this.#serve(detail.channel); });
    sdk.addEventListener('disconnected', () => { if (mine()) { this.up = false; this.begun = Date.now() - EARLY + 15000; } }); // the toolkit tries again by itself first
    sdk.addEventListener('reconnected', () => { if (mine()) this.up = true; });
    // The place is taken: a call screen that has just closed hasn't quite gone yet.
    sdk.addEventListener('alert', ({ detail }) => { if (mine() && /in use/i.test(detail?.message)) { this.up = false; this.begun = Date.now() - EARLY + 4000; } });
  }

  async #keep() {
    for (; this.on; await later(1000)) {
      if (this.up || this.lines.size || Date.now() - this.begun < EARLY) continue; // whoever is here already needs VDO.Ninja no more
      try {
        const { sdk, mine, id } = await this.begin();
        this.up = true;
        await sdk.announce({ streamID: id });
        if (!mine()) continue;
      } catch { this.up = false; this.begun = Date.now() - EARLY + 4000; }
    }
  }

  #serve(line) {
    const over = new AbortController();
    let busy = 0;
    this.lines.add(line);
    const say = (what) => { if (line.readyState === 'open') line.send(JSON.stringify(what)); };
    line.onclose = () => { this.lines.delete(line); over.abort(); };
    line.onmessage = async ({ data }) => {
      let q;
      try { q = JSON.parse(data); } catch { return; }
      if (q.ping) { say({ pong: 1 }); return; }
      if (!q.n || busy >= MOST) return;
      busy++;
      try { say({ n: q.n, ...await this.ask('/far', { json: { method: q.method, path: q.path, token: q.token || '', body: q.body || '' }, signal: over.signal }) }); }
      catch (e) { say({ n: q.n, status: e.status === 409 ? 410 : 503, data: {} }); } finally { busy--; }
    };
  }

  end() { for (const l of this.lines || []) l.close(); super.end(); }
}
