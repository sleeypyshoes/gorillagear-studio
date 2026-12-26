'use strict';
// Keeps the phone's other apps out of AnySync's page: see door.py. Node reads this first (NODE_OPTIONS in Runtime.kt).
const { timingSafeEqual, createHash } = require('crypto');
const http = require('http');

const key = process.env.GORILLAGEAR_DOOR_KEY;
const HEADER = 'x-gorillagear-door';
const hash = (s) => createHash('sha256').update(s).digest();
const here = (host) => /^(localhost|127\.[\d.]+|\[?::1\]?|::ffff:127\.[\d.]+)$/.test(host || '');

if (key) {
  const emit = http.Server.prototype.emit;
  http.Server.prototype.emit = function (event, req, res) {
    if ((event !== 'request' && event !== 'upgrade') || !here(req.socket.remoteAddress) || req.url.split('?')[0] === '/api/ping') return emit.apply(this, arguments);
    const given = req.headers[HEADER] || (/(?:^|;\s*)gg_door=([^;]*)/.exec(req.headers.cookie || '') || [])[1] || '';
    if (timingSafeEqual(hash(given), hash(key))) return emit.apply(this, arguments);
    if (event === 'upgrade') res.destroy();
    else res.writeHead(403, { 'Content-Type': 'application/json' }).end('{"error":"On a phone, this opens in the Studio app only."}');
    return true;
  };
  const ask = globalThis.fetch;
  if (ask) {
    globalThis.fetch = (url, how = {}) => {
      if (!here(new URL(url.url || url).hostname)) return ask(url, how);
      const headers = new Headers(how.headers || url.headers);
      headers.set(HEADER, key);
      return ask(url, { ...how, headers });
    };
  }
}
