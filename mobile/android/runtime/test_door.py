"""python3 -m unittest test_door   (needs aiohttp, and Node for AnySync's)"""

import asyncio
import json
import os
import shutil
import subprocess
import unittest
from pathlib import Path

os.environ["GORILLAGEAR_DOOR_KEY"] = "right"
import door

door.install()

from aiohttp import ClientSession, CookieJar, web  # noqa: E402

NODE = """
const http = require('http');
const s = http.createServer((q, r) => r.end('in')).listen(0, '127.0.0.1', async () => {
  const at = `http://127.0.0.1:${s.address().port}`;
  const raw = (path, headers) => new Promise((done) => http.get(at + path, { headers }, (r) => { r.resume(); done(r.statusCode); }));
  console.log(JSON.stringify([await raw('/'), await raw('/', { cookie: 'gg_door=wrong' }), await raw('/api/ping'), await raw('/', { cookie: 'a=b; gg_door=right' }), (await fetch(at + '/')).status]));
  process.exit();
});
"""


class Door(unittest.TestCase):
    def test_other_apps_stay_out_of_piprompter_and_multicam(self):
        async def go():
            async def page(request):
                return web.Response(text="in")

            app = web.Application()
            app.router.add_get("/", page)
            app.router.add_get("/api/ping", page)
            runner = web.AppRunner(app)
            await runner.setup()
            site = web.TCPSite(runner, "127.0.0.1", 0)
            await site.start()
            port = runner.addresses[0][1]

            async def raw(path, more=""):
                r, w = await asyncio.open_connection("127.0.0.1", port)
                w.write(f"GET {path} HTTP/1.1\r\nHost: x\r\nConnection: close\r\n{more}\r\n".encode())
                status = int((await r.read()).split()[1])
                w.close()
                return status

            got = [await raw("/"), await raw("/nothing"), await raw("/", "Cookie: gg_door=wrong\r\n"), await raw("/api/ping"),
                   await raw("/", "Cookie: gg_door=right\r\n")]
            async with ClientSession(cookie_jar=CookieJar(), headers={"A": "b"}) as s, s.get(f"http://127.0.0.1:{port}/", headers={"C": "d"}) as r:
                got.append(r.status)
            await runner.cleanup()
            return got

        self.assertEqual(asyncio.run(go()), [403, 403, 403, 200, 200, 200])

    def test_the_key_goes_to_this_phone_only(self):
        self.assertTrue(all(map(door.here, ("127.0.0.1", "::1", "::ffff:127.0.0.1", "localhost", None))))
        self.assertFalse(any(map(door.here, ("192.168.0.7", "example.com", "127.0.0.1.example.com"))))

    @unittest.skipUnless(shutil.which("node"), "no Node here")
    def test_other_apps_stay_out_of_anysync(self):
        said = subprocess.run(["node", "--require", str(Path(__file__).with_name("door.js")), "-e", NODE], capture_output=True, text=True, timeout=30)
        self.assertEqual(json.loads(said.stdout or "[]"), [403, 403, 200, 200, 200], said.stderr)


if __name__ == "__main__":
    unittest.main()
