'use strict';
// Read by Node before AnySync, on an iPhone: Node is part of the app there, so AnySync ending itself would end all of Studio.
const { isMainThread } = require('worker_threads');
require('./door.js');
require('./video.js');

const stay = (code) => { console.log(`AnySync wanted to leave (${code || 0})`); };
if (isMainThread) {       // one of its other threads ends only itself
  process.exit = stay;
  process.reallyExit = stay;
}

if (isMainThread && process.env.GORILLAGEAR_TRY) {       // for try_it.sh: does a whole sync work in here?
  const engine = `${__dirname}/anysync/src/engine`;
  setTimeout(async () => {
    try {
      const shoot = await require(`${engine}/practice-shoot`).makePracticeShoot(`${process.env.HOME}/Videos/Shoots`);
      const { result, notes } = await require(`${engine}/shootjob`).runShoot(shoot, { appVersion: '0', onStep: () => {} });
      const files = require('fs').readdirSync(shoot, { recursive: true });
      console.log('TRIED sync', result === 'stopped' ? 'gave' : 'ok', result, notes, files);
    } catch (e) { console.log('TRIED sync gave', e); }
  }, 8000);
}
