// Tries the Premiere part as it was packaged, with a stand-in for Premiere: a question goes from the program, through the private folder and the panel, and back.
//   <program>/studio-premiere.exe packaging/try_premiere.mjs <program> <panel>
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';
import vm from 'node:vm';

const [folder, panel] = process.argv.slice(2).map((p) => resolve(p));
let asked = 0, state;
const world = vm.createContext({ require: createRequire(import.meta.url), setInterval, clearInterval, setTimeout, document: { getElementById: () => ({ setAttribute: (_, v) => { state = v; }, set textContent(v) { console.log('Panel:', v); } }) } });
world.window = world;
world.__adobe_cep__ = { getExtensionId: () => 'uk.gorillagear.studio.premiere.quiet', evalScript(script, back) { asked++; back(JSON.stringify({ success: true, data: { name: 'Lucy.prproj' } })); } };
for (const f of ['bridge-directory-security.cjs', 'panel.js']) vm.runInContext(readFileSync(join(panel, f), 'utf8'), world);
assert.equal(state, 'ready');

const program = spawn(process.execPath, [join(folder, 'dist/index.js')], { stdio: ['pipe', 'pipe', 'inherit'],
  env: { ...process.env, PREMIERE_TEMP_DIR: join(homedir(), '.gorillagear-premiere'), PREMIERE_BRIDGE_MODE: 'cep', PREMIERE_MCP_TOOL_LIST: 'get_project_info', PREMIERE_MCP_PROTOCOL_MODE: 'legacy', PREMIERE_CONTEXT_BACKEND: 'memory', PREMIERE_TIMEOUT_MS: '20000' } });
const say = (id, method, params) => program.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', id, method, params })}\n`);
const late = setTimeout(() => { console.error('It took too long'); process.exit(1); }, 60000);
say(1, 'initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'try', version: '1' } });
for await (const line of createInterface({ input: program.stdout })) {
  const said = JSON.parse(line);
  if (said.id === 1) { say(undefined, 'notifications/initialized'); say(2, 'tools/call', { name: 'get_project_info', arguments: {} }); }
  if (said.id === 2) { assert.match(JSON.stringify(said.result), /Lucy\.prproj/); assert.ok(!said.result.isError && asked); break; }
}
clearTimeout(late);
console.log('All right: the program asked, the panel answered.');
program.kill();
process.exit(0);
