// Fetch method oracle for the fetch-init-identifier fixture (T085,
// docs/extract/clients.md "Fetch init identifier (T085 FI)").
//
// Usage: node --experimental-strip-types fetch_init_identifier.mjs <dir> <file>...
// where <dir> holds a copy of the fixture prepared by TestFINodeOracle
// (import specifiers with a .ts extension). Only the fixture's own code
// runs, with a stub fetch: every call records the method Node's Request
// constructor gives its init (or "throws"), with the fixture file lines on
// its stack. A module or function that throws before its fetch records
// nothing. Prints one JSON line per fetch, prefixed "ORACLE ".
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = path.resolve(process.argv[2]);
const page = 'http://page.example';
const out = [];
// The globals a fixture file may replace (T111 Revision 4: rows FI-11 to
// FI-18 read them by name) are restored after each file, and the stub
// uses the built-in Request, URL, String and JSON, as Node's own fetch
// does whatever the page's globals hold.
const NativeRequest = Request;
const NativeURL = URL;
const NativeString = String;
const NativeJSON = JSON;
const guarded = ['Blob', 'File', 'FormData', 'Headers', 'JSON', 'Request', 'String', 'URLSearchParams'];
const stub = async (input, init) => {
  let method = 'throws';
  try {
    // A Request input keeps its own method unless the init gives one.
    const target = input instanceof NativeRequest ? input : new NativeURL(NativeString(input), page).href;
    method = new NativeRequest(target, init).method;
  } catch {
    // The Request constructor throws for forbidden methods and for a GET
    // or HEAD request with a body.
  }
  const lines = [];
  for (const frame of String(new Error().stack).split('\n')) {
    const m = frame.match(/([A-Za-z0-9_-]+\.ts):(\d+):\d+/);
    if (m) lines.push(`${m[1]}:${m[2]}`);
  }
  out.push({ method, lines });
  return new Response('');
};
globalThis.fetch = stub;
// The fixture calls window.fetch and self.fetch as a browser would.
globalThis.window = globalThis;
globalThis.self = globalThis;
// Closures given to setTimeout run at once: a later write still happens
// after the call it follows.
globalThis.setTimeout = (f) => { f(); return 0; };

for (const file of process.argv.slice(3)) {
  const saved = guarded.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  let mod;
  try {
    mod = await import(pathToFileURL(path.join(dir, file)).href);
  } catch {
    mod = {}; // a module whose top level throws (tdz.ts)
  }
  for (const value of Object.values(mod)) {
    if (typeof value !== 'function') continue;
    try {
      await value(() => {});
    } catch {
      // A call that throws before its fetch records nothing.
    }
  }
  for (const [name, descriptor] of saved) Object.defineProperty(globalThis, name, descriptor);
}
// The fixture logs too: oracle lines carry a prefix.
for (const line of out) process.stdout.write(`ORACLE ${NativeJSON.stringify(line)}\n`);
