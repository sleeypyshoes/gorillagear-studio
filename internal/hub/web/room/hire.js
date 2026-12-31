// The hire panel: the kit in the room, the dates and an estimate, beside the room. "Check and book" hands it all to
// gorillagear.uk in a link, and that site says what is free, has the kit helper, and fills the basket. Nothing is asked
// of the site from here. GORILLAGEAR has ONE of each thing, so a second camera of the same kind has to be a different one.
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
const day = (iso) => new Date(`${iso}T12:00:00Z`);
const iso = (d) => d.toISOString().slice(0, 10);
const shift = (s, n) => { const d = day(s); d.setUTCDate(d.getUTCDate() + n); return iso(d); };
const WD = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"], MO = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const nice = (s) => { const d = day(s); return `${WD[d.getUTCDay()]} ${d.getUTCDate()} ${MO[d.getUTCMonth()].slice(0, 3)}`; };
const gbp = (n) => `£${Number.isInteger(n) ? n : n.toFixed(2)}`;
const daysIn = (a, b) => Math.round((day(b) - day(a)) / 864e5) + 1;

export function hirePanel({ room, shop, items, open: opener }) {
  const box = document.getElementById("hirebox");
  let dates = null, picking = "", month = "";
  const own = new Set();
  const pct = (n) => shop.tiers.reduce((best, [min, p]) => (n >= min ? p : best), 0);
  const price = (k) => { const n = dates ? daysIn(dates.start, dates.end) : 1; return items[k][1] * n * (100 - pct(n)) / 100; };

  // Who gets which: the first piece keeps its choice, a stand or softbox is quietly another of ours, a second
  // camera or light is said, because it looks different on film.
  function share() {
    const used = new Set(), rows = [], parts = (k) => shop.parts[k] || [k], gone = (k) => parts(k).some((x) => used.has(x));
    const short = new Set();   // pieces we can't supply: no use offering the stand on its own
    for (const need of room.needs()) {
      if (short.has(need.piece)) continue;
      const row = { ...need, k: need.key, state: "ok" };
      if (own.has(need.id)) row.state = "own";
      else if (gone(need.key)) {
        const other = (shop.like[need.key] || []).find((k) => !gone(k));
        if (shop.same.has(need.key) && other) row.k = other; else { row.state = "one"; row.swap = other; short.add(need.piece); }
      }
      if (row.state === "ok") for (const x of parts(row.k)) used.add(x);
      rows.push(row);
    }
    return rows;
  }

  function calendar() {
    const c = el("div", "cal"), top = el("div", "calhead"), m = day(`${month}-01`), first = (m.getUTCDay() + 6) % 7, len = new Date(Date.UTC(m.getUTCFullYear(), m.getUTCMonth() + 1, 0)).getUTCDate();
    const turn = (n) => { const d = day(`${month}-01`); d.setUTCMonth(d.getUTCMonth() + n); month = iso(d).slice(0, 7); show(); };
    const back = el("button", "", "‹"), on = el("button", "", "›");
    back.setAttribute("aria-label", "The month before"); on.setAttribute("aria-label", "The month after");
    back.disabled = month <= shop.min().slice(0, 7); back.onclick = () => turn(-1); on.onclick = () => turn(1);
    top.append(back, el("b", "", `${MO[m.getUTCMonth()]} ${m.getUTCFullYear()}`), on);
    const g = el("div", "calgrid");
    for (const d of ["M", "T", "W", "T", "F", "S", "S"]) g.append(el("i", "", d));
    for (let i = 0; i < first; i++) g.append(el("span"));
    for (let n = 1; n <= len; n++) {
      const s = `${month}-${String(n).padStart(2, "0")}`, b = el("button", "", String(n));
      b.disabled = s < shop.min();
      if (picking && s === picking) b.classList.add("end");
      else if (!picking && dates && s >= dates.start && s <= dates.end) b.classList.add(s === dates.start || s === dates.end ? "end" : "in");
      b.setAttribute("aria-label", nice(s));
      b.onclick = () => {
        if (!picking) picking = s;
        else { dates = s < picking ? { start: s, end: picking } : { start: picking, end: s }; picking = ""; month = ""; }
        show();
      };
      g.append(b);
    }
    c.append(top, g);
    return c;
  }

  function when() {
    const w = el("section", "when"), b = el("button", "dates");
    b.type = "button";
    b.setAttribute("aria-expanded", String(!!month));
    if (dates && !picking) {
      const n = daysIn(dates.start, dates.end);
      b.append(el("b", "", dates.start === dates.end ? nice(dates.start) : `${nice(dates.start)} to ${nice(dates.end)}`), el("span", "", `${n} day${n > 1 ? "s" : ""}`));
    } else b.append(el("b", "", picking ? `From ${nice(picking)}. Now the last day` : "When do you need it?"));
    b.onclick = () => { month = month ? "" : (dates ? dates.start : shop.min()).slice(0, 7); picking = ""; show(); };
    w.append(b);
    if (month) w.append(calendar());
    else if (dates) w.append(el("p", "hint", `Collect ${nice(shift(dates.start, -1))}, bring it back ${nice(shift(dates.end, 1))}. No extra charge for those two days.`));
    return w;
  }

  function line(r) {
    const li = el("li", r.state), t = document.createElement("input"), mid = el("div", "mid"), name = el("a", "", items[r.k][0]);
    t.type = "checkbox"; t.checked = r.state !== "own"; t.className = "have"; t.setAttribute("aria-label", `Hire ${items[r.k][0]}`); t.title = "Untick it if you have your own";
    t.onchange = () => { if (t.checked) own.delete(r.id); else own.add(r.id); show(); };
    name.href = `${shop.site}product/${items[r.k][2]}/`; name.target = "_blank"; name.rel = "noopener";
    mid.append(name, el("small", "", r.who));
    if (r.state === "own") mid.lastChild.textContent = `${r.who} · you have your own`;
    if (r.state === "one") {
      const says = el("p", "says", "We only have one of these.");
      mid.append(says);
      if (r.swap) { const b = el("button", "swap", `Use the ${items[r.swap][0]}`); b.type = "button"; b.onclick = () => { room.swap(r, r.swap); show(); }; mid.append(b); }
    }
    li.append(t, mid, el("span", "cost", r.state === "ok" ? gbp(price(r.k)) + (dates ? "" : " a day") : ""));
    return li;
  }

  // GORILLAGEAR Studio 001, first in the list while it is the room on screen. It can't be booked yet.
  function studio() {
    const s = el("section", "placerow"), pic = el("img"), mid = el("div", "mid");
    pic.src = room.picture; pic.alt = "";
    mid.append(el("b", "", "GORILLAGEAR Studio 001"), el("small", "", "Coming soon. You can't book it yet."));
    s.append(pic, mid);
    return s;
  }
  function kit(rows) {
    const f = document.createDocumentFragment(), plain = room.plain();
    f.append(when());
    if (room.studio()) f.append(studio(), el("h3", "lothead", "Kit you can hire now"));
    const ul = el("ul", "hirelist");
    ul.append(...rows.map(line));
    if (rows.length) f.append(ul);
    if (plain && room.left()) {
      const p = el("div", "plain");
      p.append(el("p", "", rows.length ? `${plain} part${plain > 1 ? "s are" : " is"} still any make.` : "Your kit is all any make. Swap it for ours?"));
      const b = el("button", "", "Swap them"); b.type = "button"; b.onclick = () => { room.real(); show(); }; p.append(b); f.append(p);
    } else if (!rows.length) f.append(el("p", "hint", "Add a camera or a light to the room, or ask what you need below."));
    return f;
  }

  const link = (rows, ask) => {
    const q = [`room=${rows.map((r) => items[r.k][3]).join(",")}`];
    if (!rows.length) q.length = 0;
    if (dates) q.push(`from=${dates.start}`, `to=${dates.end}`);
    if (ask) q.push(`ask=${encodeURIComponent(ask.slice(0, 300))}`);
    return `${shop.site}${q.length ? `?${q.join("&")}` : ""}#book`;
  };
  const away = (cls, says, href) => { const a = el("a", `button ${cls}`, says); a.href = href; a.target = "_blank"; a.rel = "noopener"; return a; };
  function foot(rows) {
    const f = el("footer"), good = rows.filter((r) => r.state === "ok"), bad = rows.filter((r) => r.state === "one").length;
    const n = dates ? daysIn(dates.start, dates.end) : 1, sum = good.reduce((t, r) => t + price(r.k), 0), off = pct(n);
    if (good.length) {
      const total = el("p", "sum"); total.append(el("span", "", `About, for ${n} day${n > 1 ? "s" : ""}${off ? `, ${off}% off` : ""}`), el("b", "", gbp(Math.round(sum * 100) / 100)));
      const pass = el("button", "", "Copy link"); pass.type = "button"; pass.title = "For whoever is paying";
      pass.onclick = async () => { try { await navigator.clipboard.writeText(link(good)); pass.textContent = "Copied"; } catch (e) { pass.textContent = "Couldn't copy"; } setTimeout(() => { pass.textContent = "Copy link"; }, 2000); };
      const b = el("div", "buttons"); b.append(away("main", bad ? `Book without ${bad === 1 ? "that one" : `those ${bad}`}` : "Check dates and book", link(good)), pass);
      f.append(total, b, el("p", "hint", "Opens gorillagear.uk with this kit. You see what's free there, and nothing is paid until you check out."));
    }
    const ask = el("div", "ask"), t = el("div"); t.append(el("b", "", "Not sure what you need?"), el("small", "", "The kit helper on gorillagear.uk sees this list."));
    ask.append(t, away("", "Ask the helper", link(good, good.length ? "This is the kit from my room plan. Can you check it and tell me if anything is missing?" : "I'm planning a shoot in the room builder. Can you help me work out what to hire?")));
    f.append(ask);
    return f;
  }

  function show() {
    if (box.hidden) return;
    const scroll = box.querySelector(".body")?.scrollTop || 0;
    const head = el("header"), h = el("h2", "", "Hire this set-up"), x = el("button", "x", "×"); x.type = "button"; x.setAttribute("aria-label", "Close"); x.onclick = close;
    head.append(h, x);
    const rows = share();
    const body = el("div", "body");
    body.append(kit(rows));
    box.replaceChildren(head, body, foot(rows));
    body.scrollTop = scroll;
  }
  function close() { box.hidden = true; document.body.classList.remove("hiring"); opener.setAttribute("aria-pressed", "false"); window.dispatchEvent(new Event("resize")); }
  function open() { box.hidden = false; document.body.classList.add("hiring"); opener.setAttribute("aria-pressed", "true"); window.dispatchEvent(new Event("resize")); show(); }
  opener.addEventListener("click", () => (box.hidden ? open() : close()));
  return { show, open, close, set: (d) => { dates = d; show(); } };
}

// What the panel has to know about the shop. `like`: what else would do. `same`: things nobody minds swapping.
export const SHOP = {
  site: "https://gorillagear.uk/", min: () => shift(iso(new Date()), 1),
  tiers: [[3, 10], [7, 20], [14, 30], [21, 40], [28, 50]],
  like: { a7iv: ["a7iii", "fx30"], a7iii: ["fx30", "a7iv"], fx30: ["a7iii", "a7iv"], lens35: ["lens2450"], lens2450: ["lens35", "lens1625"], lens1625: ["lens2450"], rc100cKit: ["rc100bKit", "mtpro"], rc100bKit: ["rc100cKit", "mtpro"], rc100c: ["rc100b", "mtpro"], rc100b: ["rc100c", "mtpro"], tribex: ["treeroot"], treeroot: ["tribex"], ...Object.fromEntries(["stand", "standA", "standB", "standC", "stand220", "stand300"].map((k, i, all) => [k, all.filter((o) => o !== k)])), softbox: ["ps30", "fs40"], ps30: ["softbox", "fs40"], fs40: ["softbox", "ps30"], boom: ["ls285"], ls285: ["boom"], lens1770: ["lens2450"], lens11: ["lens1625"] },
  same: new Set(["tribex", "treeroot", "stand", "standA", "standB", "standC", "stand220", "stand300", "softbox", "ps30", "fs40", "boom", "ls285"]),
  // A bundle and a thing inside it are the same thing on the shelf.
  parts: { rc100cKit: ["rc100c", "ls285"], rc100bKit: ["rc100b"] },
};
