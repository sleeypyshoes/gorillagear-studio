/* Runs what Studio's Premiere program asks for. Each request is a file in a private folder, cmd_<id>.jsx, which Premiere runs;
 * its answer goes back as res_<id>.json. Cut down from premiere-pro-mcp's panel (MIT, LICENSE.txt): no chat, no updates, and
 * nothing goes to the internet. The folder's rules are the program's (src/bridge/file-bridge.ts there). */
(function () {
  "use strict";
  var LOOK_EVERY = 200, ALIVE_EVERY = 1000, BUSY_EVERY = 2000, QUIET_IS_ALIVE_FOR = 3000;
  var adobe = window.__adobe_cep__;
  var load = typeof require !== "undefined" ? require : window.cep_node && window.cep_node.require;
  var me = Math.random().toString(36).slice(2, 8);
  // The panel and its windowless twin both run this. The twin outlives the closing of a project, and the panel doesn't.
  var quiet = false;
  try { quiet = /\.quiet$/.test(String(adobe.getExtensionId())); } catch (e) { /* the panel, then */ }
  var fs, path, folder = "", working = false;

  function show(state, text) {
    var el = document.getElementById("state");
    el.setAttribute("data-state", state);
    el.textContent = text;
  }

  function remove(file) {
    try { fs.unlinkSync(file); } catch (e) { /* it has gone */ }
  }

  // Written beside it and then renamed, so half a file is never read.
  function publish(name, value) {
    var file = path.join(folder, name), half = file + "." + me + ".staged", mine = false;
    try {
      var f = fs.openSync(half, "wx", 384);      // 0600
      mine = true;
      try { fs.writeFileSync(f, JSON.stringify(value), "utf-8"); } finally { fs.closeSync(f); }
      fs.renameSync(half, file);
      return true;
    } catch (e) {
      if (mine) remove(half);
      return false;
    }
  }

  function alive() {
    publish("bridge-heartbeat.json", { protocolVersion: 1, commandSchemaVersion: 1, receiptVersion: 1, state: "running" });
    if (quiet) publish("headless-engine.json", { engine: me });
  }

  function quietIsAlive() {
    try {
      var age = Date.now() - fs.statSync(path.join(folder, "headless-engine.json")).mtime.getTime();
      return age >= 0 && age < QUIET_IS_ALIVE_FOR;
    } catch (e) { return false; }
  }

  function waiting() {
    var leave = !quiet && quietIsAlive();
    try {
      return fs.readdirSync(folder).filter(function (f) {
        return /^cmd_.*\.jsx$/.test(f) && !(leave && /\.headless\.jsx$/.test(f));
      }).sort();
    } catch (e) { return []; }
  }

  // What Premiere gave back, as an answer. Nothing at all, or its own word for a script that broke, is a failure.
  function answer(result) {
    if (!result || result === "undefined" || result === "null") return { success: false, error: "Premiere gave no answer, so the change may not have been made." };
    try { return JSON.parse(result); } catch (e) { /* plain words */ }
    if (/^EvalScript error/i.test(result)) return { success: false, error: "Premiere couldn't run the script. Treat the change as failed." };
    return /^Error/.test(result) ? { success: false, error: result } : { success: true, data: result };
  }

  // One at a time: Premiere's scripting keeps state, and two edits at once would get in each other's way.
  function next() {
    if (working) return;
    var name = waiting()[0];
    if (!name) return;
    var mine = path.join(folder, name + "." + me + ".claimed"), script = "";
    try { fs.renameSync(path.join(folder, name), mine); } catch (e) { return; }      // the twin has it
    try { script = fs.readFileSync(mine, "utf-8"); } catch (e) { /* answered below */ }
    remove(mine);
    var id = name.replace(/^cmd_/, "").replace(/\.jsx$/, ""), began = Date.now(), busy = "busy_" + id + ".json";
    function done(result) {
      clearInterval(timer);
      remove(path.join(folder, busy));
      publish("res_" + id + ".json", result);
      working = false;
      setTimeout(next, 0);
    }
    working = true;
    // Says that it is still at work, so a long change isn't taken for a panel that has closed.
    var timer = setInterval(function () { publish(busy, { id: id, elapsedMs: Date.now() - began }); }, BUSY_EVERY);
    if (!script) { done({ success: false, error: "The request couldn't be read, so nothing was changed." }); return; }
    if (script.indexOf("/* @panel-command */") === 0) { done({ success: false, error: "Studio's panel doesn't do this." }); return; }
    try { adobe.evalScript(script, function (result) { done(answer(result)); }); } catch (e) { done({ success: false, error: String(e && e.message || e) }); }
  }

  try {
    fs = load("fs"); path = load("path");
    var os = load("os");
    folder = window.MCPBridgeDirectorySecurity.createBridgeDirectorySecurity({
      fs: fs, path: path, platform: os.platform(), process: load("process"), childProcess: load("child_process"), Buffer: load("buffer").Buffer
    }).ensurePrivateBridgeDirectory(path.join(os.homedir(), ".gorillagear-premiere"));      // internal/premiere/premiere.go says the same
  } catch (e) {
    show("wrong", "It couldn't start: " + (e && e.message || e));
    return;
  }
  alive();
  setInterval(alive, ALIVE_EVERY);
  setInterval(next, LOOK_EVERY);
  show("ready", "Ready for Studio");
})();
