'use strict';
// Starting a program, on an iPhone: ffmpeg and ffprobe are part of the app there (../video/runner.c) and run inside it, looking
// to AnySync as they always do. There are no other programs. Read before AnySync, in each of its threads: node_here.js.
const EventEmitter = require('events');
const net = require('net');
const path = require('path');
const programs = require('child_process');

const inside = { exports: {} };
process.dlopen(inside, process.env.GORILLAGEAR_VIDEO);
const TELL = { SIGSTOP: 1, SIGCONT: 2, SIGKILL: 3 };        // anything else asks it to end

class Program extends EventEmitter {
  constructor(name, args, options = {}) {
    super();
    Object.assign(this, { stdin: null, stdout: null, stderr: null, exitCode: null, signalCode: null, killed: false });
    this.spawnfile = name;
    this.spawnargs = [name, ...args];
    const tool = path.basename(name);
    if (tool !== 'ffmpeg' && tool !== 'ffprobe') {
      const error = Object.assign(new Error(`spawn ${name} ENOENT`), { code: 'ENOENT', errno: -2, syscall: `spawn ${name}`, path: name, spawnargs: args });
      process.nextTick(() => this.emit('error', error));
      return;
    }
    const ends = typeof options.stdio === 'string' ? Array(3).fill(options.stdio) : options.stdio || [];
    const got = inside.exports.start([tool, ...args.map(String)], ...[0, 1, 2].map((i) => (ends[i] || 'pipe') === 'pipe'));
    this.id = got.id;
    this.pid = 1e6 + got.id;        // no program's number, but AnySync asks whether it has one
    if (got.in !== undefined) this.stdin = new net.Socket({ fd: got.in, readable: false, writable: true });
    const from = (fd) => new net.Socket({ fd, readable: true, writable: false });
    if (got.out !== undefined) this.stdout = from(got.out);
    if (got.err !== undefined) this.stderr = from(got.err);
    const done = from(got.done);
    let said = '';
    done.on('data', (d) => { said += d; });
    const over = [done, this.stdout, this.stderr].filter(Boolean).map((s) => new Promise((r) => { s.once('close', r); }));
    over[0].then(() => {
      if (!this.signalCode) this.exitCode = Number(said);
      if (this.stdin) this.stdin.destroy();
      this.emit('exit', this.exitCode, this.signalCode);
    });
    Promise.all(over).then(() => this.emit('close', this.exitCode, this.signalCode));
    process.nextTick(() => this.emit('spawn'));
  }

  kill(signal = 'SIGTERM') {
    if (!this.id || this.exitCode !== null || this.signalCode) return false;
    if (signal === 0) return true;
    inside.exports.tell(this.id, TELL[signal] || 0);
    if (TELL[signal] !== 1 && TELL[signal] !== 2) {
      this.killed = true;
      this.signalCode = signal;
      for (const s of [this.stdout, this.stderr]) if (s) s.destroy();      // or it could wait for ever for someone to read them
    }
    return true;
  }

  ref() {}

  unref() {}
}

programs.spawn = (name, args, options) => (Array.isArray(args) ? new Program(name, args, options) : new Program(name, [], args));

programs.execFile = (name, ...rest) => {
  const args = Array.isArray(rest[0]) ? rest.shift() : [];
  const done = rest.pop() || (() => {});
  const { timeout = 0, maxBuffer = 1024 * 1024, encoding = 'utf8' } = rest[0] || {};
  const child = new Program(name, args);
  const got = { stdout: [], stderr: [] };
  let wrong = null;
  const finish = (error) => {
    clearTimeout(timer);
    const [out, err] = [got.stdout, got.stderr].map((g) => (encoding && encoding !== 'buffer' ? Buffer.concat(g).toString(encoding) : Buffer.concat(g)));
    done(error, out, err);
  };
  const timer = timeout > 0 ? setTimeout(() => child.kill(), timeout) : null;
  for (const which of ['stdout', 'stderr']) {
    let size = 0;
    if (child[which]) child[which].on('data', (d) => {
      got[which].push(d);
      size += d.length;
      if (size > maxBuffer && !wrong) { wrong = Object.assign(new RangeError(`${which} maxBuffer length exceeded`), { code: 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER' }); child.kill(); }
    });
  }
  child.once('error', finish);
  child.once('close', (code, signal) => finish(wrong || (code === 0 ? null : Object.assign(new Error(`Command failed: ${[name, ...args].join(' ')}\n${Buffer.concat(got.stderr)}`),
    { code, killed: child.killed, signal, cmd: [name, ...args].join(' ') }))));
  return child;
};
