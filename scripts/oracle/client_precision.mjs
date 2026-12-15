// Fetch method and URL oracle for the client-precision-u0 fixture (T081,
// docs/extract/clients.md "Client precision corrections (T081)").
//
// Usage: node --experimental-strip-types client_precision.mjs <dir>
// where <dir> holds a copy of the fixture prepared by
// TestClientPrecisionNodeOracle (import specifiers with a .ts extension,
// import.meta.env read as process.env, the axios call removed). Only the
// fixture's own code runs, with a stub fetch: every call records the
// method Node's Request constructor gives its init (or "throws") and the
// absolute URL, with the fixture file lines on its stack. Prints one JSON
// line per fetch, prefixed "ORACLE ".
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = path.resolve(process.argv[2]);
const page = 'http://page.example';
let current = '';
const out = [];
globalThis.fetch = async (input, init) => {
  let method = 'throws';
  let url = '';
  try {
    url = new URL(String(input), page).href;
    method = new Request(url, init).method;
  } catch {
    // The Request constructor throws for forbidden and invalid methods.
  }
  const lines = [];
  for (const frame of String(new Error().stack).split('\n')) {
    const m = frame.match(/([A-Za-z0-9_-]+\.(?:ts|cjs)):(\d+):\d+/);
    if (m) lines.push(`${m[1]}:${m[2]}`);
  }
  out.push({ function: current, method, url, lines });
  return new Response('');
};
// Closures given to setTimeout run at once: a later write still happens
// after the call it follows.
globalThis.setTimeout = (f) => { f(); return 0; };
// setInterval runs its function once (a code string throws, as above).
globalThis.setInterval = (f) => { f(); return 0; };

for (const file of ['importer.ts', 'spread.ts', 'methods.ts', 'env.ts', 'urls.ts', 'ns.ts', 'patterns.ts', 'table.ts', 'escape.ts', 'evaluated.ts', 'constructed.ts', 'sloppy.cjs', 'escape-importer.ts', 'shared.ts', 'timers.ts', 'timers-safe.ts', 'timers-unknown.ts', 'timers-written.ts', 'params.ts']) {
  const mod = await import(pathToFileURL(path.join(dir, file)).href);
  for (const [name, value] of Object.entries(mod)) {
    if (typeof value !== 'function') continue;
    current = `${file}#${name}`;
    try {
      await value(() => {});
    } catch {
      // A call that throws before its fetch records nothing.
    }
  }
}
// The fixture logs too: oracle lines carry a prefix.
for (const line of out) process.stdout.write(`ORACLE ${JSON.stringify(line)}\n`);
