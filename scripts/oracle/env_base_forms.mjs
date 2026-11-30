// Environment-base oracle for the client-env-base-forms fixture (T086,
// docs/extract/clients.md "Client env-base forms (T086)").
//
// Usage: node --experimental-strip-types env_base_forms.mjs <dir>
// where <dir> holds a copy of the fixture prepared by TestEBNodeOracle
// (import.meta.env read as process.env). Only the fixture's own code runs,
// with a stub fetch, once per reading: every combination of the fixture's
// environment variables EB_A and EB_B unset, empty, set to an origin and
// set to an origin with a trailing slash. Each fetch records the reading,
// the absolute URL Node builds and the fixture file lines on its stack.
// Prints one JSON line per fetch, prefixed "ORACLE ".
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = path.resolve(process.argv[2]);
const page = 'http://page.example';
const values = [undefined, '', 'http://localhost:9999', 'http://localhost:9999/'];
const names = ['EB_A', 'EB_B'];
let reading = {};
const out = [];
globalThis.fetch = async (input) => {
  let url = '';
  try {
    url = new URL(String(input), page).href;
  } catch {
    url = 'throws';
  }
  const lines = [];
  for (const frame of String(new Error().stack).split('\n')) {
    const m = frame.match(/([A-Za-z0-9_-]+\.ts)(?:\?[^:]*)?:(\d+):\d+/);
    if (m) lines.push(`${m[1]}:${m[2]}`);
  }
  out.push({ reading, url, lines });
  return new Response('');
};

let run = 0;
for (const a of values) {
  for (const b of values) {
    reading = { EB_A: a ?? null, EB_B: b ?? null };
    for (const [name, value] of [[names[0], a], [names[1], b]]) {
      if (value === undefined) delete process.env[name];
      else process.env[name] = value;
    }
    run++;
    for (const file of ['chains.ts', 'locals.ts', 'authority.ts']) {
      // A fresh module instance per reading: module consts read the
      // environment when the module is evaluated.
      let mod;
      try {
        mod = await import(`${pathToFileURL(path.join(dir, file)).href}?reading=${run}`);
      } catch {
        continue;
      }
      for (const value of Object.values(mod)) {
        try {
          if (typeof value === 'function') await value('host.example');
          else await value;
        } catch {
          // A call that throws before its fetch records nothing.
        }
      }
    }
  }
}
for (const line of out) process.stdout.write(`ORACLE ${JSON.stringify(line)}\n`);
