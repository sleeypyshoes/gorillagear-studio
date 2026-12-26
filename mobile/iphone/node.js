// AnySync's engine in the same program: does it load? Syncing needs FFmpeg as a library too, which isn't here yet.
let s; s |= 0;
console.log('PROBE node', process.version, process.platform, process.arch, s === 0 ? 'sums right' : 'sums WRONG');
const E = require(process.argv[2] + '/anysync/src/engine');
console.log('PROBE anysync engine', typeof E.sync === 'function' ? 'loaded' : 'empty');
setInterval(() => {}, 60000);
