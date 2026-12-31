// Studio's own part of the room builder: rooms and set-ups are kept by Studio (internal/hub/rooms.go), so every device that opens this
// Studio has the same ones. The badges are a game, and stay in this browser. sandbox.js calls ROOM_STORE as it starts.
(() => {
  // The Room page shows this page in a frame, as only the room (shoot.js)
  if (new URLSearchParams(location.search).get("for") === "shoot" && window.parent !== window) document.documentElement.dataset.use = "shoot";
  const AT = "/api/rooms", MOVED = "room-builder/in-studio";
  const page = Math.random().toString(36).slice(2) + Date.now().toString(36);

  async function ask(path, send) {
    const json = send && JSON.stringify(send);
    // keepalive: a change made just before the page is left still arrives. Browsers take it for small ones only.
    const r = await fetch(AT + path, json ? { method: "POST", headers: { "Content-Type": "application/json" }, body: json, keepalive: json.length < 30000 } : { cache: "no-store" });
    const got = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(got.error || "Studio didn't answer."), { status: r.status });
    return got;
  }
  const when = (at) => new Date(at).toLocaleString("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  const same = (a, b) => JSON.stringify([a.room, a.pieces]) === JSON.stringify([b.room, b.pieces]);
  const keepSetup = (id, name, o) => ask(`/setups/${id}`, { name, room: { ...o, id, name } });

  /** Rooms from before Studio kept them are in this browser. They go to Studio once, beside what is there, and stay here too. */
  async function bringOver(browser, there) {
    if (!browser) return there;
    let moved = null;
    try { moved = localStorage.getItem(MOVED); } catch (e) { return there; }
    if (moved) return there;
    const parsed = (d) => { try { const o = JSON.parse(d.json); return Array.isArray(o.pieces) ? o : null; } catch (e) { return null; } };
    const names = new Set(there.setups.map((s) => s.name.toLowerCase())), ids = new Set(there.setups.map((s) => s.id));
    const free = (name) => { let n = name; for (let i = 2; names.has(n.toLowerCase()); i++) n = `${name.slice(0, 35).trim()} ${i}`; names.add(n.toLowerCase()); return n; };
    for (const d of (await browser.collection("setups").get()).docs) {
      const o = parsed(d.data()), id = String(o?.id ?? "");
      if (!o || !/^[a-z0-9]{1,40}$/.test(id) || ids.has(id)) continue;
      await keepSetup(id, free(String(o.name || "").replace(/\s+/g, " ").trim().slice(0, 40) || "Set-up"), o);
    }
    const had = await browser.doc("sandbox/room").get(), mine = had.exists ? parsed(had.data()) : null;
    if (mine?.pieces.length) {
      const at = Number(had.data().at) || 0, id = `browser${at.toString(36)}`;
      if (!there.now) await ask("/now", { room: mine, was: 0, page });
      else if (!same(there.now.room, mine) && !ids.has(id)) await keepSetup(id, free(`Room from ${when(at || Date.now())}`), mine);
    }
    try { localStorage.setItem(MOVED, "1"); } catch (e) { /* next time it finds them there already */ }
    return ask("");
  }

  window.ROOM_STORE = (browser) => {
    let was = 0, aside = null, first = null;
    const start = () => (first ||= ask("").then((there) => bringOver(browser, there)).then((there) => { was = there.now?.at || 0; return there; }));
    const doc = (o) => ({ exists: !!o, data: () => ({ json: JSON.stringify(o) }) });
    async function keepNow(o) {
      if (!aside) {
        try { was = (await ask("/now", { room: o, was, page })).at; return; }
        catch (e) { if (e.status !== 409) throw e; }
        aside = { id: `kept${page}`.slice(0, 40), name: `Room from ${when(Date.now())}` };
        document.getElementById("keep-says").textContent = `This room was changed on another device too. Yours is being kept as the set-up “${aside.name}”.`;
      }
      await keepSetup(aside.id, aside.name, o);
    }
    return {
      says: "Your room and your set-ups are kept in Studio, for any device that opens it.",
      doc: (path) => {
        if (path === "sandbox/room") return { get: async () => doc((await start()).now?.room), set: (d) => keepNow(JSON.parse(d.json)) };
        const id = path.startsWith("setups/") && path.slice(7);
        if (id) return { set: (d) => { const o = JSON.parse(d.json); return keepSetup(id, o.name, o); }, delete: () => ask(`/setups/${id}/remove`, {}) };
        return browser ? browser.doc(path) : { get: async () => doc(null), set: async () => {} };
      },
      collection: () => ({ get: async () => ({ docs: (await start()).setups.map((s) => ({ data: () => ({ json: JSON.stringify({ ...s.room, id: s.id, name: s.name }) }) })) }) }),
    };
  };
})();
