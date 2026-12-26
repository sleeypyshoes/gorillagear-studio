"""Keeps the phone's other apps out of PiPrompter and Multicam.

Both trust whatever runs on their own computer. On a phone that is every app, so the app makes a key (Runtime.kt), and gives
it to its own programs and its own pages. internal/suite/door.go is the same for Studio, and door.js for AnySync.
"""

from __future__ import annotations

import hmac
import ipaddress
import os

HEADER, COOKIE = "X-Gorillagear-Door", "gg_door"


def here(address: str | None) -> bool:
    if address == "localhost":
        return True
    try:
        ip = ipaddress.ip_address((address or "").split("%")[0])
    except ValueError:
        return not address      # nobody knows who is asking
    return (getattr(ip, "ipv4_mapped", None) or ip).is_loopback


def install() -> None:
    key = os.environ.get("GORILLAGEAR_DOOR_KEY", "")
    if not key:
        return
    from aiohttp import ClientSession, web
    from multidict import CIMultiDict
    from yarl import URL

    @web.middleware
    async def door(request, handler):
        given = request.headers.get(HEADER) or request.cookies.get(COOKIE, "")
        if here(request.remote) and request.path != "/api/ping" and not hmac.compare_digest(given.encode(), key.encode()):
            return web.json_response({"error": "On a phone, this opens in the Studio app only."}, status=403)
        return await handler(request)

    begin, ask = web.Application.__init__, ClientSession._request

    def with_door(self, *args, middlewares=(), **more):
        begin(self, *args, middlewares=(door, *middlewares), **more)

    async def with_key(self, method, url, **more):
        if here((self._base_url.join(URL(url)) if self._base_url else URL(url)).host):
            more["headers"] = CIMultiDict(more.get("headers") or {})
            more["headers"][HEADER] = key
        return await ask(self, method, url, **more)

    web.Application.__init__, ClientSession._request = with_door, with_key
