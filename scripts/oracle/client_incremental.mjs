// WHATWG URL oracle for the client-url-incremental fixture (T087,
// docs/extract/clients.md "Query-only changes keep the path (T087 QM)").
//
// Usage: node --experimental-strip-types client_incremental.mjs <dir>
// where <dir> holds a copy of the fixture prepared by TestQMNodeOracle
// (import specifiers with a .ts extension, the axios import replaced by
// globalThis.oracleAxios). Only the fixture's own code runs, on a page at
// http://page.example/app/page: a stub fetch records the absolute URL
// Node's WHATWG URL parser builds for each request, with the fixture file
// lines on its stack, and a stub axios applies axios's own base rule (an
// absolute URL ignores baseURL; a relative one is joined to it with one
// slash) before calling fetch. Each request also records the method
// Node's Request derives from the init. Prints one JSON line per request, prefixed
// "ORACLE ".
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = path.resolve(process.argv[2]);
const page = 'http://page.example/app/page';
globalThis.location = new URL(page);
globalThis.window = { location: globalThis.location };
globalThis.document = { baseURI: page };
let current = '';
const out = [];
globalThis.fetch = async (input, init) => {
  let url = '';
  try {
    url = new URL(String(input), page).href;
  } catch {
    url = 'throws';
  }
  // The method Node's Request derives from the init (T089 integration:
  // a local init const read by T085 FI-2 joins a QM-3 path).
  let method = '';
  try {
    method = new Request(url === 'throws' ? page : url, init).method;
  } catch {
    method = 'throws';
  }
  const lines = [];
  for (const frame of String(new Error().stack).split('\n')) {
    const m = frame.match(/([A-Za-z0-9_-]+\.ts):(\d+):\d+/);
    if (m) lines.push(`${m[1]}:${m[2]}`);
  }
  out.push({ function: current, url, method, lines });
  return new Response('');
};
const absolute = /^([a-z][a-z\d+\-.]*:)?\/\//i;
globalThis.oracleAxios = {
  create(config) {
    const base = config.baseURL;
    return {
      get(url) {
        const full = absolute.test(url) || !base ? url : base.replace(/\/?\/$/, '') + '/' + url.replace(/^\/+/, '');
        return fetch(full);
      },
    };
  },
};
console.log = () => {};

for (const file of ['create-query-param-string.ts', 'lets.ts', 'helpers.ts', 'urls.ts', 'shadow.ts', 'poll.ts', 'extend.ts', 'exec.ts', 'exec-use.ts']) {
  const mod = await import(pathToFileURL(path.join(dir, file)).href);
  for (const [name, value] of Object.entries(mod)) {
    if (typeof value !== 'function' || name === 'default') continue;
    current = `${file}#${name}`;
    try {
      await value();
    } catch {
      // A call that throws before its request records nothing.
    }
  }
}
for (const line of out) process.stdout.write(`ORACLE ${JSON.stringify(line)}\n`);
