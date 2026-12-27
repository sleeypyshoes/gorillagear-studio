// The meeting point: how a guest anywhere finds a Studio at home. It runs on Cloudflare, in the account of whoever has the
// Studio, and Studio puts it there itself (cloudflare.go). Studio keeps a line open to it while there is an interview, and it
// passes the guest's questions along that line. It never has the call or the recordings, which go straight between the two ends.
import { DurableObject } from 'cloudflare:workers';

const WAIT = 30000, MOST = 128 * 1024, AT_ONCE = 40;
const said = (status, error) => Response.json({ error }, { status, headers: { 'Cache-Control': 'no-store' } });
const notThere = () => new Response(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="robots" content="noindex"><meta http-equiv="refresh" content="5"><title>One moment</title>
<body style="margin:0;min-height:100vh;display:grid;place-content:center;gap:12px;padding:24px;box-sizing:border-box;background:#120c20;color:#fff;font:17px/1.5 system-ui,sans-serif"><h1 style="margin:0;font-size:28px">Studio isn’t there yet.</h1><p style="margin:0;max-width:34em">The person who sent you this link has to have Studio open. This page keeps looking. If the link is old, ask them for a new one.</p>`,
  { status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store', 'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'", 'Referrer-Policy': 'no-referrer' } });

export default {
  async fetch(request, env) {
    const { pathname } = new URL(request.url);
    if (pathname === '/') return new Response('GORILLAGEAR Studio’s meeting point.\n', { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    const at = /^\/(i|studio-line)\/([A-Z2-7]{20})(?:\/|$)/.exec(pathname);
    if (!at) return new Response('Not found\n', { status: 404 });
    if (at[1] === 'studio-line' && !await same(request.headers.get('Authorization') || '', `Bearer ${env.SECRET}`)) return new Response('No\n', { status: 403 });
    return env.ROOMS.get(env.ROOMS.idFromName(at[2])).fetch(request);
  },
};

async function same(a, b) {
  const sum = (s) => crypto.subtle.digest('SHA-256', new TextEncoder().encode(s));
  return crypto.subtle.timingSafeEqual(await sum(a), await sum(b));
}

export class Room extends DurableObject {
  waiting = new Map();
  n = 0;

  async fetch(request) {
    const url = new URL(request.url);
    if (url.pathname.startsWith('/studio-line/')) {
      if (request.headers.get('Upgrade') !== 'websocket') return new Response('No\n', { status: 426 });
      for (const old of this.ctx.getWebSockets()) old.close(4000, 'another');
      const [theirs, ours] = Object.values(new WebSocketPair());
      this.ctx.acceptWebSocket(ours, ['line']);
      ours.serializeAttachment({ on: true });
      return new Response(null, { status: 101, webSocket: theirs });
    }
    const line = this.line(), page = request.method === 'GET' && /^\/i\/[^/]+\/?$/.test(url.pathname);
    if (!line) return page ? notThere() : said(503, 'Studio isn’t answering.');
    if (request.method !== 'GET' && request.method !== 'POST') return said(405, 'Not that way.');
    if (this.waiting.size >= AT_ONCE) return said(503, 'Too much at once.');
    const body = request.method === 'POST' ? await some(request.body) : '';
    if (body === null) return said(413, 'That’s too much at once.');
    const n = `${Date.now()}-${++this.n}`, headers = {};
    for (const h of ['content-type', 'origin', 'sec-fetch-site', 'x-guest']) if (request.headers.has(h)) headers[h] = request.headers.get(h);
    const answer = new Promise((ok) => {
      const late = setTimeout(() => this.done(n, null), WAIT);
      this.waiting.set(n, { ok, late });
    });
    try { line.send(JSON.stringify({ n, method: request.method, path: url.pathname + url.search, headers, body })); } catch { this.done(n, null); }
    const got = await answer;
    if (!got) return page ? notThere() : said(503, 'Studio isn’t answering.');
    return new Response(Uint8Array.from(atob(got.body || ''), (c) => c.charCodeAt(0)), { status: got.status, headers: got.headers });
  }

  line() { return this.ctx.getWebSockets('line').findLast((w) => w.readyState === WebSocket.OPEN); }

  done(n, got) {
    const w = this.waiting.get(n);
    if (!w) return;
    clearTimeout(w.late);
    this.waiting.delete(n);
    w.ok(got);
  }

  webSocketMessage(ws, message) { try { const got = JSON.parse(message); this.done(got.n, got); } catch { /* not ours */ } }
  webSocketClose() { this.gone(); }
  webSocketError() { this.gone(); }
  gone() { if (!this.line()) for (const n of [...this.waiting.keys()]) this.done(n, null); }
}

// The body as text, or null when it is more than a page ever sends.
async function some(body) {
  if (!body) return '';
  const parts = [];
  let size = 0;
  for await (const part of body) {
    if ((size += part.byteLength) > MOST) return null;
    parts.push(part);
  }
  return new TextDecoder().decode(await new Blob(parts).arrayBuffer());
}
