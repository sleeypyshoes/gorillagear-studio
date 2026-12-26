'use strict';
// Read by Node before AnySync, on an iPhone: Node is part of the app there, so AnySync ending itself would end all of Studio.
require('./door.js');

const stay = (code) => { console.log(`AnySync wanted to leave (${code || 0})`); };
process.exit = stay;
process.reallyExit = stay;
