// What a camera or light stands on, as parts that clip together, and the builder that puts a rig together with arrows.
//
// A rig is a base (tripod, light stand, boom stand, the ceiling, or nothing), then a slider, then a gimbal, then the
// camera with its lens. A light goes straight on a base. Parts with nothing on them yet are a piece of kind "support".
// Each part is "any make", or names the one thing of GORILLAGEAR's that it is:
//   p.base, p.baseKit ("" = any make, "kit" = the stand in a light's bundle), p.slider, p.gimbal ("" none, "any", or a key),
//   p.glass (the lens: "" = your own), p.soft (the softbox: "" = your own).
// p.mount and p.stand say the same in the older words, for the drawing and for older copies of this page.

// `real` holds the height of each gimbal that has a model of the real thing, which is as tall as it is.
export const LIFT = { slider: 0.13, gimbal: 0.33, real: {} }, PLATE = 0.1;
// What each of GORILLAGEAR's supports is.
export const SUPPORTS = {
  tribex: ["base", "tripod"], treeroot: ["base", "tripod"],
  stand: ["base", "stand"], standA: ["base", "stand"], standB: ["base", "stand"], standC: ["base", "stand"], stand220: ["base", "stand"], stand300: ["base", "stand"],
  boom: ["base", "boom"], ls285: ["base", "boom"],
  shark: ["slider"], rs4: ["gimbal"],
};
export const BASES = { tripod: "Tripod", stand: "Light stand", boom: "Stand with a boom arm", ceiling: "Hung from the ceiling", none: "Nothing: the floor or a table" };
// The lenses: shortest, longest, widest aperture, and whether it only covers the FX30's smaller sensor.
export const GLASS = { lens35: [35, 35, 1.4], lens1625: [16, 25, 2.8], lens2450: [24, 50, 2.8], lens70200: [70, 200, 4], lens11: [11, 11, 1.8, true], lens1770: [17, 70, 2.8, true] };
// A lens of any make is one of three zooms, or a prime that doesn't zoom. p.range holds its two ends.
export const ANY_ZOOMS = [[16, 35], [24, 70], [70, 200]];
// The cameras with a lens built in, and what it does.
export const BUILT_IN = { action5: [12, 24], osmo360: [11, 16], x5: [11, 16] };
// A smaller sensor sees a tighter picture through the same lens: an FX30's 35 mm looks like 53 mm on an A7.
export const CROP = { fx30: 1.5 };
export const looksLike = (p) => p.lens * (CROP[p.hire] || 1);
// The shortest and longest focal length the lens on this camera does. Both the same: it doesn't zoom.
export const reach = (p) => (GLASS[p.glass] ? GLASS[p.glass].slice(0, 2) : Array.isArray(p.range) ? p.range : [11, 200]);
export const SOFTS = ["softbox", "ps30", "fs40"];
export const STOPS = [1.4, 1.8, 2.8, 4, 5.6, 8, 11, 16];

const cob = (type) => type === "softbox" || type === "cob" || type === "lantern";
export const lifts = (p) => (p.slider ? LIFT.slider : 0) + (p.gimbal ? LIFT.real[p.gimbal] ?? LIFT.gimbal : 0);
const head = (p) => (p.kind === "support" ? 0 : PLATE);
// How high the top of the base is.
export const baseTop = (p) => p.h - head(p) - lifts(p);
export const low = (p) => (p.kind === "light" ? 0.17 : p.kind === "camera" ? 0.15 : 0.02) + lifts(p);

export const covers = (key, mm, hire) => !!GLASS[key] && mm >= GLASS[key][0] && mm <= GLASS[key][1] && (!GLASS[key][3] || hire === "fx30");
export const lensFor = (mm) => (mm === 35 ? "lens35" : mm < 24 ? "lens1625" : mm <= 60 ? "lens2450" : "lens70200");

// Fills in what `more` says about a rig, reading the older words where it has none of the new ones, and puts right
// what can't be: a light on a slider, a slider on a boom.
export function rigged(p, more) {
  const cam = p.kind === "camera", light = p.kind === "light", old = more.base === undefined, part = (v, kind) => (v === "any" || SUPPORTS[v]?.[0] === kind ? v : "");
  if (cam) {
    p.slider = more.slider === undefined ? (more.mount === "slider" ? (p.hire ? "shark" : "any") : "") : part(more.slider, "slider");
    p.gimbal = more.gimbal === undefined ? (more.mount === "gimbal" ? (p.hire ? "rs4" : "any") : "") : part(more.gimbal, "gimbal");
    p.base = BASES[more.base] ? more.base : more.mount === "boom" || more.mount === "ceiling" ? more.mount : "tripod";
    p.baseKit = more.baseKit ?? (old && p.hire && more.mount !== "gimbal" ? { tripod: "tribex", boom: "boom" }[p.base] || "" : "");
    p.glass = GLASS[more.glass] ? more.glass : more.glass === undefined && p.hire && !p.ownLens ? lensFor(p.lens) : "";
    if (BUILT_IN[p.hire] || (GLASS[p.glass]?.[3] && !CROP[p.hire])) p.glass = "";
    // The lens sets how far the focal length goes. One that is asked for more gives the nearest it can.
    const r = more.range, ok = Array.isArray(r) && r.length === 2 && r.every(Number.isFinite) && r[0] >= 11 && r[1] <= 200 && r[0] <= r[1];
    if (p.glass) delete p.range; else p.range = BUILT_IN[p.hire] || (ok ? [Math.round(r[0]), Math.round(r[1])] : ANY_ZOOMS.find((z) => p.lens >= z[0] && p.lens <= z[1]) || [p.lens, p.lens]);
    p.lens = Math.min(reach(p)[1], Math.max(reach(p)[0], p.lens));
  } else if (light) {
    p.slider = p.gimbal = "";
    p.base = BASES[more.base] ? more.base : more.stand === "boom" ? "boom" : more.stand === "ceiling" || more.hang === true ? "ceiling" : p.type === "tube" && p.h <= 0.5 ? "none" : "stand";
    p.baseKit = more.baseKit ?? (old && p.hire && p.hire !== "mtpro" ? { stand: p.type === "softbox" ? "kit" : "stand", boom: "boom" }[p.base] || "" : "");
    p.soft = p.type !== "softbox" ? "" : SOFTS.includes(more.soft) ? more.soft : more.soft === undefined && p.hire ? "softbox" : "";
    if (p.base === "none" && p.type !== "tube") p.base = "stand";
  } else {
    p.slider = part(more.slider, "slider"); p.gimbal = part(more.gimbal, "gimbal");
    p.base = BASES[more.base] && more.base !== "ceiling" ? more.base : "tripod";
    p.baseKit = more.baseKit ?? "";
    if (p.base === "none" && !p.slider && !p.gimbal) p.base = "tripod";
  }
  if (p.base === "boom" || p.base === "ceiling") p.slider = p.gimbal = "";
  if (p.baseKit === "kit") { if (!light || p.base !== "stand" || !/^rc/.test(p.hire) || p.type !== "softbox") p.baseKit = p.base === "stand" && p.hire ? "stand" : ""; }
  else if (SUPPORTS[p.baseKit]?.[1] !== p.base) p.baseKit = "";
  if (p.base === "none") p.h = Math.round(low(p) * 100) / 100;
  if (light) { p.stand = p.base === "boom" || p.base === "ceiling" ? p.base : "floor"; p.hang = p.base === "ceiling"; }
  else p.mount = p.base === "boom" || p.base === "ceiling" ? p.base : p.slider ? "slider" : p.gimbal ? "gimbal" : "tripod";
  return p;
}
// The things of GORILLAGEAR's in what a piece stands on.
export const supportsOf = (p) => [p.slider, p.gimbal, p.baseKit].filter((k) => SUPPORTS[k]);

// Whether two pieces clip together, and why not. One of them has to be loose supports.
export function clips(a, b) {
  const s = a.kind === "support" ? a : b, o = s === a ? b : a;
  if (s.kind !== "support" || !["camera", "light", "support"].includes(o.kind)) return false;
  if ((s.slider && o.slider) || (s.gimbal && o.gimbal)) return false;
  const base = s.base !== "none" ? s.base : o.base, parts = s.slider || s.gimbal || o.slider || o.gimbal;
  if (parts && (o.kind === "light" || base === "boom" || base === "ceiling")) return false;
  return s.base !== "none" || !!s.slider || !!s.gimbal;
}
// Clips loose supports `s` to `o`: what they are goes into `o`, and `s` can go.
// With `whole`, `o` was put on `s`, so it leaves its own stand and stands as high as `s` does.
export function clip(o, s, whole = false) {
  const swap = whole || s.base !== "none", from = swap ? s : o, tall = from.base === "none" ? 0 : baseTop(from), was = o.base;
  if (swap) { o.base = s.base; o.baseKit = s.baseKit; o.swing = s.swing; o.reach = s.reach; }
  if (s.slider) { o.slider = s.slider; o.along = Math.round(whole ? s.turn : o.turn) % 360; o.rail = s.rail; o.slide = 50; }
  if (s.gimbal) o.gimbal = s.gimbal;
  // The camera stays as high as it was on its own stand. On a stand it had not, it goes to the top of that one.
  if (o.base !== "none" && (whole || !swap || was === "none" || o.kind === "support")) o.h = Math.round((tall + lifts(o) + head(o)) * 100) / 100;
  return rigged(o, o);
}
// The loose supports a camera or light leaves behind when it is taken off them.
export const under = (p) => ({ base: p.base, baseKit: p.baseKit === "kit" ? "" : p.baseKit, slider: p.slider || "", gimbal: p.gimbal || "", h: Math.max(0.05, p.h - PLATE), rail: p.rail, reach: p.reach, swing: p.swing });

// ---------- the builder ----------

// What the gorilla says about a part as it goes on.
const QUIPS = {
  a7iv: "The A7 IV. Full frame and lovely colour. A safe pair of hands.", a7iii: "The A7 III. Older, wiser, still sharp.",
  fx30: "The FX30: a cinema camera in a small box. Its sensor is smaller, so every lens looks tighter on it.",
  action5: "Tiny, tough and wide. Stick it anywhere.", osmo360: "It films everything at once. Even you, hiding behind it.", x5: "It films everything at once. Even you, hiding behind it.",
  lens35: "35 mm at f/1.4. The blurry background machine. It doesn't zoom, so you zoom with your feet.", lens1625: "16 to 25 mm. Gets the whole room in.",
  lens2450: "24 to 50 mm. The one that does most jobs.", lens70200: "70 to 200 mm. Stand well back!", lens11: "11 mm. Very wide. Mind your feet don't get in.",
  lens1770: "17 to 70 mm. One lens, nearly every shot.", zoom: "A zoom of your own. It stops at both ends, like a real one.", prime: "A prime doesn't zoom. You zoom with your feet.", own: "Its lens is built in. One less thing to carry.",
  rs4: "A gimbal. Walk about and the shot stays level.", shark: "A slider. Slow sideways moves, like on the telly.", anyslider: "A slider. Slow sideways moves, like on the telly.", anygimbal: "A gimbal. Walk about and the shot stays level.",
  tribex: "A proper fluid head. Smooth pans all day.", treeroot: "A travel tripod. Light enough to carry up a hill.", tripod: "A tripod. Three legs, no wobble.",
  stand: "A light stand. Tall and skinny.", stand300: "Three metres tall, on wheels. Roll it about.", boom: "A boom arm. It hangs over the set, out of shot.", ceiling: "Up on the ceiling, out of everyone's way.", none: "No stand at all. It sits on the floor or a table.",
  rc100c: "Every colour there is. Go on, try purple.", rc100b: "Warm white to cool white. Kind to faces.", mtpro: "A little tube of light. Hide it on a shelf.",
  cob: "Bare. A hard light with sharp shadows.", panel: "A flat panel. Even light, no fuss.", tube: "A little tube of light. Hide it on a shelf.",
  softbox: "Big and soft. Very flattering.", ps30: "A small softbox. Soft, but it doesn't spill everywhere.", fs40: "Square, with a grid, so the light only goes where you point it.", kit: "The bundle: lamp, softbox and stand in one bag.", own2: "A softbox of your own. Soft light is soft light.", lantern: "A lantern glows all round, like a paper moon.",
  nothing: "Off it comes.",
};
function quip(row, v) {
  const k = String(v).includes("/") ? v.split("/")[1] || v.split("/")[0] : String(v);
  if (row === "Movement") {
    // A gimbal, a slider, both or neither: the line is about the gimbal if there is one.
    const [g, sl] = k.split("|"), one = g || sl;
    if (!one) return QUIPS.nothing;
    if (g && sl) return "A gimbal riding a slider. Now you're showing off.";
    return one === "any" ? QUIPS[g ? "anygimbal" : "anyslider"] : QUIPS[one] || "";
  }
  if (row === "In front of it" && k === "own") return QUIPS.own2;
  if (k[0] === "z" && k[1] <= "9") return QUIPS.zoom;
  if (k.startsWith("mm")) return QUIPS.prime;
  return QUIPS[k] || (SUPPORTS[k] ? QUIPS[SUPPORTS[k][1] || SUPPORTS[k][0]] : row === "Camera" ? "Any camera you like. I won't judge." : "");
}
// Every rig gets a name, which you can change.
function nickname(p) {
  if (p.kind === "light") return p.type === "tube" ? "The Little Glow" : p.base === "boom" || p.base === "ceiling" ? "The Top Light" : { softbox: "The Flatterer", lantern: "The Paper Moon", cob: "The Hard Hitter", panel: "The Even Keel" }[p.type] || "The Light";
  if (p.slider && p.gimbal) return "The Full Works";
  if (p.slider) return "The Smooth Slide";
  if (p.gimbal) return "The Steady Hand";
  if (p.base === "boom" || p.base === "ceiling") return "The Bird's Eye";
  if (BUILT_IN[p.hire]) return "The Pocket Rocket";
  if (p.base === "none") return "The Table Top";
  if (looksLike(p) >= 85) return "The Long Shot";
  if (looksLike(p) <= 20) return "The Whole Room";
  if (GLASS[p.glass]?.[2] <= 1.8) return "The Dreamy One";
  return "The Trusty Tripod";
}

const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };

// `shop`: { items, stock, off, name(key), used(key, id), cams, lights, ownLens, spread(type), bundle(key) }. `room`: { draw(canvas, rig), place(rig), change(id, rig), mine, save }.
export function rigBuilder({ shop, room }) {
  const box = document.getElementById("rigbox"), can = (k) => !shop.off && shop.stock.has(k) && !shop.used(k, id);
  let rig = null, id = 0, back = null, named = null, line = "", glad = false;
  // How it scores, out of five, like the cars in a racing game.
  function scores() {
    const five = (v) => Math.max(0, Math.min(5, Math.round(v * 5)));
    if (rig.kind === "light") { const l = shop.light(rig.type); return [["Soft", five(l[2])], ["Punch", five(l[3] / 1.35)], ["Colours", rig.hire === "rc100c" || rig.hire === "mtpro" ? 5 : rig.hire === "rc100b" ? 3 : 2]]; }
    const stop = GLASS[rig.glass]?.[2] || (BUILT_IN[rig.hire] ? 8 : 2.8);
    return [["Close-ups", five(reach(rig)[1] * (CROP[rig.hire] || 1) / 200 + 0.1)], ["Blur", five(1.25 - stop / 4.5)], ["Moves", (rig.slider ? 2 : 0) + (rig.gimbal ? 3 : 0)]];
  }
  // No prices here: they come later, on the hire list, with the dates.
  const cost = () => "";
  const real = (keys) => keys.filter(can).map((k) => [k, shop.items[k][0], cost(k)]);

  // Each row: its name, what is chosen, what fits, and what choosing does.
  function rows() {
    const out = [], bases = (keys) => keys.flatMap((b) => [...(b === "none" || b === "ceiling" ? [] : real(Object.keys(SUPPORTS).filter((k) => SUPPORTS[k][1] === b)).map(([k, n, c]) => [`${b}/${k}`, n, c])), [`${b}/`, b === "none" || b === "ceiling" ? BASES[b] : `${BASES[b]}, any make`, ""]]);
    const set = (o) => { Object.assign(rig, o); rigged(rig, rig); };
    const based = (v) => { const [base, baseKit] = v.split("/"), was = rig.base; set({ base, baseKit }); if (base !== "none" && (was === "none" || rig.h < 0.6)) rig.h = rig.kind === "camera" ? 1.4 : 1.8; if (base === "boom" && rig.h < 1.8) rig.h = 2.1; if (base === "ceiling") rig.h = room.ceiling() - 0.5; };
    if (rig.kind === "camera") {
      const lenses = real(Object.keys(GLASS).filter((k) => !shop.ownLens.includes(rig.hire) && (!GLASS[k][3] || rig.hire === "fx30")));
      const own = BUILT_IN[rig.hire], [lo, hi] = reach(rig), now = rig.glass || (own ? "own" : lo === hi ? `mm${lo}` : `z${lo}-${hi}`);
      const any = own ? [["own", `Built in, ${own[0]} to ${own[1]} mm`, ""]] : [...ANY_ZOOMS.map(([a, b]) => [`z${a}-${b}`, `${a}-${b} mm zoom, any make`, ""]), ...[...new Set([24, 35, 50, 85, ...(lo === hi ? [lo] : [])])].sort((a, b) => a - b).map((mm) => [`mm${mm}`, `${mm} mm prime, any make`, ""])];
      out.push(["Lens", now, [...lenses, ...any], (v) => {
        const fit = (a, b) => Math.round(Math.min(b, Math.max(a, rig.lens)));
        if (GLASS[v]) set({ glass: v, lens: fit(GLASS[v][0], GLASS[v][1]) });
        else if (v[0] === "z") { const [a, b] = v.slice(1).split("-").map(Number); set({ glass: "", range: [a, b], lens: fit(a, b) }); }
        else if (v !== "own") set({ glass: "", range: [Number(v.slice(2)), Number(v.slice(2))], lens: Number(v.slice(2)) });
        if (rig.glass) rig.stop = Math.max(rig.stop, GLASS[rig.glass][2]);
      }]);
      out.push(["Camera", rig.hire, [...real(shop.cams), ["", "Any camera", ""]], (v) => { set({ hire: v, ownLens: undefined, range: BUILT_IN[rig.hire] ? undefined : rig.range, glass: shop.ownLens.includes(v) || (GLASS[rig.glass]?.[3] && v !== "fx30") ? "" : rig.glass, lens: shop.ownLens.includes(v) ? 16 : rig.lens }); }]);
      const flat = rig.base === "boom" || rig.base === "ceiling";
      if (!flat) {
        // The gimbal and the slider are one row: what the camera moves on. Each is still an item of its own on the hire list.
        const g = real(["rs4"])[0], sl = real(["shark"])[0];
        const moves = [["|", "None, it stays still", ""]];
        if (g) moves.push(["rs4|", g[1], g[2]]);
        if (sl) moves.push(["|shark", sl[1], sl[2]]);
        if (g && sl) moves.push(["rs4|shark", "RS 4 gimbal on the Shark slider", ""]);
        moves.push(["any|", "Gimbal, any make", ""], ["|any", "Slider, any make", ""], ["any|any", "Gimbal on a slider, any make", ""]);
        const mine = `${rig.gimbal || ""}|${rig.slider || ""}`;
        if (!moves.some((m) => m[0] === mine)) moves.push([mine, "Gimbal on a slider", ""]);
        out.push(["Movement", mine, moves, (v) => { const t = baseTop(rig), [gim, sli] = v.split("|"); set({ gimbal: gim, slider: sli }); if (rig.base !== "none") rig.h = Math.round((t + lifts(rig) + PLATE) * 100) / 100; }]);
      }
      out.push(["Stands on", `${rig.base}/${rig.baseKit}`, bases(["tripod", "stand", "boom", "ceiling", "none"]), based]);
      // A shotgun mic on top of the camera: its set comes into the room with the rig.
      const mics = real(["s4671"]);
      if (mics.length || rig.topMic) out.push(["Mic on top", rig.topMic || "", [["", "No mic on the camera", ""], ...mics], (v) => set({ topMic: v || undefined })]);
    } else {
      const lamp = rig.hire || (rig.type === "panel" || rig.type === "tube" ? rig.type : "cob");
      out.push(["Light", lamp, [...real(shop.lights), ["cob", "COB light, any make", ""], ["panel", "LED panel, any make", ""], ["tube", "Tube light, any make", ""]], (v) => {
        const tube = v === "mtpro" || v === "tube", type = tube ? "tube" : v === "panel" ? "panel" : cob(rig.type) ? rig.type : "softbox";
        set({ hire: shop.lights.includes(v) ? v : "", type, spread: shop.spread(type) });
        if (tube) set({ base: "none", baseKit: "" });
        else if (/^rc/.test(v) && type === "softbox" && rig.base === "stand" && !rig.baseKit) set({ baseKit: "kit", soft: "softbox" });
      }]);
      if (cob(rig.type)) out.push(["In front of it", rig.baseKit === "kit" ? "kit" : rig.type === "softbox" ? rig.soft || "own" : rig.type, [...(rig.baseKit === "kit" ? [["kit", "Softbox, in the bundle", ""]] : []), ...real(SOFTS), ["own", "Softbox, any make", ""], ["lantern", "Lantern, any make", ""], ["cob", "Bare reflector", ""]], (v) => {
        const type = v === "cob" || v === "lantern" ? v : "softbox";
        if (v === "kit") return;
        set({ type, spread: shop.spread(type), soft: SOFTS.includes(v) ? v : "", baseKit: rig.baseKit === "kit" ? (can("stand") ? "stand" : "") : rig.baseKit });
      }]);
      const kit = !shop.off && /^rc/.test(rig.hire) && rig.type === "softbox" ? [["stand/kit", "Stand and softbox bundle", ""]] : [];
      out.push(["Stands on", `${rig.base}/${rig.baseKit}`, [...kit, ...bases(rig.type === "tube" ? ["none", "stand", "tripod", "boom", "ceiling"] : ["stand", "tripod", "boom", "ceiling"])], based]);
    }
    return out;
  }

  function show(focus, pop = false) {
    const top = el("header"), h = el("h2", "", id ? "Change this rig" : "Build a rig"), x = el("button", "x", "×");
    x.type = "button"; x.setAttribute("aria-label", "Close"); x.onclick = close;
    top.append(h, x);
    const starts = el("div", "starts"), mine = room.mine();
    if (!id) {
      for (const [kind, says] of [["camera", "Camera"], ["light", "Light"]]) { const b = el("button", "kind", says); b.type = "button"; b.setAttribute("aria-pressed", String(rig.kind === kind)); b.onclick = () => open(kind); starts.append(b); }
      starts.append(el("small", "", "Start from"));
      for (const [name, more] of READY[rig.kind]) { const b = el("button", "", name); b.type = "button"; b.onclick = () => { open(rig.kind, more, 0, "A good place to start. Change anything you like."); }; starts.append(b); }
      for (const m of mine.filter((m) => m.rig.kind === rig.kind)) {
        const w = el("span", "mine"), b = el("button", "", m.name), d = el("button", "gone", "×");
        b.type = d.type = "button"; d.setAttribute("aria-label", `Forget ${m.name}`);
        b.onclick = () => open(rig.kind, m.rig, 0, `${m.name}. One of yours!`, m.name); d.onclick = () => { room.forget(m); show(); };
        w.append(b, d); starts.append(w);
      }
    }
    const main = el("div", "rigmain"), pic = el("div", "rigpic"), canvas = document.createElement("canvas"), parts = el("div", "parts");
    const name = el("input", "rigname"), stats = el("div", "rigstats"), talk = el("div", "rigsays"), who = document.createElement("img");
    name.value = named ?? nickname(rig); name.maxLength = 28; name.spellcheck = false; name.setAttribute("aria-label", "The name of this rig"); name.title = "Its name. Change it if you like.";
    name.oninput = () => { named = name.value.trim() || null; };
    for (const [what, n] of scores()) { const row = el("p"), bar = el("span", "bar"); bar.setAttribute("role", "img"); bar.setAttribute("aria-label", `${n} out of 5`); for (let i = 0; i < 5; i++) bar.append(el("i", i < n ? "on" : "")); row.append(el("span", "", what), bar); stats.append(row); }
    who.src = room.asset(`gorilla/${glad ? "thumb" : "think"}.png`); who.alt = ""; who.width = who.height = 76;
    talk.append(who, el("p", "", line || (rig.kind === "camera" ? "Let's build a camera rig. Flick through the parts with the arrows." : "Let's build a light. Flick through the parts with the arrows.")));
    pic.append(name, canvas, stats, talk);
    for (const [name, now, fits, does] of rows()) {
      const row = el("div", "part"), a = el("button", "arrow", "‹"), b = el("button", "arrow", "›"), s = document.createElement("select"), at = Math.max(0, fits.findIndex((f) => f[0] === now)), label = el("label", "", name);
      s.id = `rig-${name.replace(/ /g, "-").toLowerCase()}`; label.htmlFor = s.id;
      s.append(...fits.map(([k, says, price]) => new Option(price ? `${says} · ${price}` : says, k)));
      s.selectedIndex = at;
      const go = (n, from) => { const v = fits[(n + fits.length) % fits.length][0]; does(v); line = quip(name, v); glad = true; room.tick(); show(`${s.id}/${from}`, true); };
      a.type = b.type = "button"; a.dataset.key = `${s.id}/a`; b.dataset.key = `${s.id}/b`; s.dataset.key = `${s.id}/s`;
      a.setAttribute("aria-label", `${name}: the one before`); b.setAttribute("aria-label", `${name}: the next one`);
      a.disabled = b.disabled = fits.length < 2;
      a.onclick = () => go(at - 1, "a"); b.onclick = () => go(at + 1, "b"); s.onchange = () => go(s.selectedIndex, "s");
      // A picture of the thing itself, where it is one of GORILLAGEAR's.
      const key = now === "kit" ? "softbox" : String(now).includes("|") ? now.split("|").find((k) => shop.items[k]) : String(now).includes("/") ? now.split("/")[1] : now, pid = shop.items[key]?.[3];
      const mid = el("div", "mid"); mid.append(label, s);
      if (pid && shop.pictures.has(pid)) { const im = document.createElement("img"); im.className = "kitpic"; im.alt = ""; im.loading = "lazy"; im.src = room.asset(`kit-pictures/${pid}.webp`); row.classList.add("pictured"); row.append(a, im, mid, el("span", "gap"), b); } else row.append(a, el("span", "gap"), mid, el("span", "gap"), b);
      parts.append(row);
    }
    main.append(pic, parts);
    const foot = el("footer"), keys = room.keys(rig), sum = keys.reduce((t, k) => t + shop.items[k][1], 0), says = el("p", "sum");
    says.append(el("b", "", keys.length ? `${keys.length} thing${keys.length > 1 ? "s" : ""} from GORILLAGEAR` : "All any make"), el("span", "", keys.length ? "Prices are on the hire list" : "Nothing to hire"));
    const keep = el("button", "", "Save this rig"), done = el("button", "main", id ? "Change it" : "Place it in the room");
    keep.type = done.type = "button";
    keep.onclick = () => { room.save(rig, name.value.trim() || nickname(rig)); keep.textContent = "Saved"; keep.disabled = true; };
    done.onclick = () => { const r = rig, was = id, nick = named; close(); if (was) room.change(was, r, nick); else room.place(r, nick); };
    const b = el("div", "buttons"); b.append(keep, done); foot.append(...(shop.off ? [] : [says]), b);
    const inner = el("div", "righold"); inner.append(top, ...(starts.childElementCount ? [starts] : []), main, foot);
    box.replaceChildren(inner);
    room.draw(canvas, rig, pop);
    (focus ? box.querySelector(`[data-key="${focus}"]`) : done).focus({ preventScroll: true });
  }
  // What a plain "camera" or "light" starts as, before anything is chosen.
  function open(kind, more = READY[kind][0][1], piece = 0, said = "", called = null) {
    if (box.hidden) back = document.activeElement;
    id = piece; line = said; glad = !!said; named = called;
    rig = room.start(kind, more);
    // Something of GORILLAGEAR's that is in the room already can't go in a second rig.
    if (!piece) {
      for (const k of ["hire", "glass", "soft"]) if (rig[k] && !can(rig[k])) rig[k] = "";
      for (const k of ["slider", "gimbal"]) if (rig[k] && rig[k] !== "any" && !can(rig[k])) rig[k] = "any";
      if (rig.baseKit && rig.baseKit !== "kit" && !can(rig.baseKit)) rig.baseKit = Object.keys(SUPPORTS).find((k) => SUPPORTS[k][1] === rig.base && can(k)) || "";
      rigged(rig, rig);
    }
    if (!box.open) box.showModal();
    show(undefined, true);
  }
  function close() { if (box.open) box.close(); room.drop(); back?.focus?.({ preventScroll: true }); back = null; }
  box.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
  box.addEventListener("click", (e) => { if (e.target === box) close(); });
  return { open, close };
}
// Ready-made rigs to start from.
const READY = {
  camera: [
    ["On a tripod", { hire: "a7iv", glass: "lens2450", lens: 35, base: "tripod", baseKit: "tribex" }],
    ["Slider shot", { hire: "a7iv", glass: "lens35", lens: 35, slider: "shark", base: "tripod", baseKit: "tribex" }],
    ["Gimbal on a slider", { hire: "a7iv", glass: "lens1625", lens: 24, slider: "shark", gimbal: "rs4", base: "tripod", baseKit: "tribex" }],
    ["From overhead", { hire: "a7iii", glass: "lens2450", lens: 35, base: "boom", baseKit: "ls285", h: 2.1, tilt: -60 }],
    ["Close and blurred", { hire: "a7iv", glass: "lens70200", lens: 85, base: "tripod", baseKit: "tribex", stop: 4 }],
  ],
  light: [
    ["Key light", { hire: "rc100c", type: "softbox", soft: "softbox", base: "stand", baseKit: "kit" }],
    ["Overhead", { hire: "rc100b", type: "softbox", soft: "softbox", base: "boom", baseKit: "boom", h: 2.1 }],
    ["Small glow", { hire: "mtpro", type: "tube", base: "none", baseKit: "", h: 0.17, power: 60 }],
  ],
};
