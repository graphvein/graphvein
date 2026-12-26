// Middleware oracle (ADR 0119, rows SH-E37..SH-E43): serves the fixture
// testdata/fixtures/express-middleware with the real packages under one
// Express major, sends the requests of cases.json and compares what
// happens with the stored shapes. Every read of the request's query,
// headers, cookies and body is recorded with the fixture line, or the
// package, that made it.
//
// Usage: node oracle.cjs --work DIR --claims SNAPSHOT --cases FILE --out FILE
'use strict';
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = process.argv[i + 1];
const work = fs.realpathSync(args.work);
const cases = JSON.parse(fs.readFileSync(args.cases, 'utf8'));
const load = (file) => require(path.join(work, file));
const express = JSON.parse(fs.readFileSync(path.join(work, 'node_modules/express/package.json'), 'utf8')).version;
const major = Number(express.split('.')[0]);

// Claims: route shapes of the golden or of an NDJSON snapshot.
const text = fs.readFileSync(args.claims, 'utf8');
const shapes = {};
if (args.claims.endsWith('.ndjson')) {
  for (const line of text.split('\n')) {
    if (line === '') continue;
    const o = JSON.parse(line);
    if (o.kind === 'route') shapes[decodeURIComponent(o.identity)] = o.attributes.shape_full || o.attributes.shape;
  }
} else {
  for (const r of JSON.parse(text).routes) shapes[decodeURIComponent(r.identity)] = r.shape;
}

// Packages that are Express itself: their reads are not middleware's.
const CORE = new Set(['express', 'router', 'body-parser', 'type-is', 'fresh', 'accepts', 'parseurl', 'raw-body', 'content-type', 'finalhandler', 'proxy-addr', 'range-parser', 'negotiator', 'cookie-parser', 'cookie', 'qs', 'http-errors', 'on-finished', 'etag', 'media-typer', 'debug']);
let log = [];
function origin() {
  const out = { fixture: null, packages: [], strategy: false };
  const lines = new Error().stack.split('\n').slice(3);
  for (const l of lines) {
    out.strategy ||= l.includes('HeaderStrategy');
    // Express answering (res.json reads If-None-Match) is Express itself.
    if (/node_modules\/express\/lib\/response\.js/.test(l)) return { fixture: null, packages: [] };
    if (/node_modules\/(router\/|express\/lib\/router\/)/.test(l)) break;
    const m = /node_modules\/((?:@[^/]+\/)?[^/]+)\//.exec(l);
    if (m) {
      if (!CORE.has(m[1])) out.packages.push(m[1]);
      continue;
    }
    const at = l.indexOf(work + path.sep);
    if (at >= 0 && out.fixture === null) {
      const site = /^(.*):(\d+):\d+\)?$/.exec(l.slice(at + work.length + 1));
      if (site) out.fixture = { file: site[1], line: Number(site[2]) };
    }
  }
  return out;
}
function watch(section, value) {
  if (value === null || typeof value !== 'object') return value;
  return new Proxy(value, {
    get(t, key, r) {
      if (typeof key === 'string') log.push({ section, key, ...origin() });
      return Reflect.get(t, key, r);
    },
    has(t, key) {
      if (typeof key === 'string') log.push({ section, key, ...origin() });
      return Reflect.has(t, key);
    },
    ownKeys(t) {
      log.push({ section, key: '*', ...origin() });
      return Reflect.ownKeys(t);
    },
  });
}
function instrument(req, root) {
  let headers = watch('header', req.headers);
  Object.defineProperty(req, 'headers', { configurable: true, get: () => headers, set: (v) => { headers = v; } });
  for (const [key, section] of [['query', 'query'], ['body', 'body'], ['cookies', 'cookie'], ['signedCookies', 'cookie']]) {
    let raw;
    let seen;
    const read = key === 'query' && major === 5;
    const app = root.request;
    Object.defineProperty(req, key, {
      configurable: true,
      get() {
        const v = read ? Object.getOwnPropertyDescriptor(Object.getPrototypeOf(app), 'query').get.call(req) : raw;
        if (!seen || seen.raw !== v) seen = { raw: v, proxy: watch(section, v) };
        return seen.proxy;
      },
      // Express 5 gives req.query no setter: strict code that assigns throws.
      set: read ? undefined : (v) => { raw = v; },
    });
  }
}

function send(port, c) {
  return new Promise((resolve, reject) => {
    let body = c.body === undefined ? null : JSON.stringify(c.body);
    const headers = { ...(c.headers || {}) };
    if (body !== null) headers['content-type'] = 'application/json';
    if (c.multipart) {
      body = `--b\r\nContent-Disposition: form-data; name="${c.multipart}"${c.file ? '; filename="f.txt"' : ''}\r\n\r\nx\r\n--b--\r\n`;
      headers['content-type'] = 'multipart/form-data; boundary=b';
    }
    const req = http.request({ host: '127.0.0.1', port, method: c.method || 'GET', path: c.path, headers }, (res) => {
      const chunks = [];
      res.on('data', (d) => chunks.push(d));
      res.on('end', () => resolve({ status: res.statusCode, type: res.headers['content-type'] || null, body: Buffer.concat(chunks).toString() }));
    });
    req.on('error', reject);
    req.setTimeout(3000, () => req.destroy(new Error('no answer: ' + c.path)));
    req.end(body);
  });
}

// Items of a middleware the fixture registers only with ORACLE_KEYS set.
const conditional = (i) => (i.provenance.condition || '').startsWith('conditional') && !process.env.ORACLE_KEYS;

const problems = [];
const counts = { routes: 0, requests: 0, statuses: 0, contentTypes: 0, bodies: 0, names: 0, none: 0, refused: 0 };
const problem = (id, what) => problems.push(`${id}: ${what}`);

function check(id, shape, answers, reads, c) {
  counts.routes++;
  const unseen = new Set(c.unobservable || []);
  for (const r of shape.responses.items) {
    const at = answers.filter((a) => String(a.status) === r.status);
    if (unseen.has(r.status) || conditional(r)) continue;
    if (c.conditional === r.status) {
      // Claimed only under a condition the route's requests never meet.
      if (!r.provenance.condition) problem(id, `status ${r.status} has no condition`);
      if (at.length > 0) problem(id, `status ${r.status} was observed`);
      continue;
    }
    counts.statuses++;
    if (at.length === 0) problem(id, `status ${r.status} (${r.provenance.kind}) never observed; got ${answers.map((a) => a.status)}`);
    if (shape.responses.items.filter((o) => o.status === r.status).length > 1) continue;
    for (const a of at) {
      if (r.content_type !== null) {
        counts.contentTypes++;
        if (a.type === null || a.type.split(';')[0] !== r.content_type) problem(id, `status ${r.status} answered ${a.type}, claimed ${r.content_type}`);
      }
      if (r.schema !== null && r.schema.type === 'object') {
        counts.bodies++;
        const got = Object.keys(JSON.parse(a.body)).sort().join();
        const want = (r.schema.fields || []).map((f) => f.name).sort().join();
        if (got !== want) problem(id, `status ${r.status} body has ${got}, claimed ${want}`);
      }
    }
  }
  // A route whose handler's answer is withheld must have a reason to be:
  // the plain 200 application/json {..} is not what every request gets.
  if (c.refused) {
    counts.refused++;
    if (shape.responses.items.some((r) => r.provenance.kind === 'read_in_handler' && r.status === '200')) problem(id, 'the handler\'s 200 is claimed');
    if (answers.every((a) => a.status === 200 && (a.type || '').startsWith('application/json') && a.body === c.refused)) problem(id, 'refused, but every request got the answer as written');
  }
  for (const section of ['query', 'header', 'cookie', 'body']) {
    const sec = shape[section];
    const here = reads.filter((l) => l.section === section);
    if (sec.state === 'none_found') {
      counts.none++;
      // A read inside a library a function calls is the library's.
      const own = here.filter((l) => l.fixture !== null && l.packages.length === 0 && !l.strategy);
      // beforeReads: the route's middleware reads it, which the first
      // sentence leaves open.
      if (own.length > 0 && !(c.beforeReads && !sec.reason.includes('middleware before it'))) problem(id, `${section}: none used, but ${JSON.stringify(own[0])}`);
      if (sec.reason.includes('middleware before it') && here.some((l) => l.packages.length > 0)) problem(id, `${section}: none used before the handler, but ${JSON.stringify(here.find((l) => l.packages.length > 0))}`);
      continue;
    }
    const items = section === 'body' ? sec.items.flatMap((i) => (i.schema.fields || []).map((f) => ({ name: f.name, body: true, provenance: i.provenance }))) : sec.items;
    for (const i of items) {
      if (conditional(i)) continue;
      counts.names++;
      const fold = (s) => (section === 'header' ? s.toLowerCase() : s);
      const hits = here.filter((l) => fold(l.key) === fold(i.name) && l.fixture !== null && l.fixture.file === i.provenance.file);
      // A body item keeps the place of its first field only.
      if (!hits.some((l) => i.body || l.fixture.line === i.provenance.line)) problem(id, `${section} ${i.name}: not read at ${i.provenance.file}:${i.provenance.line} (${JSON.stringify(hits)})`);
    }
  }
}

async function main() {
  for (const g of cases.groups) {
    if (g.major && g.major !== major) continue;
    const app = load(g.module)[g.export];
    const server = http.createServer((req, res) => {
      instrument(req, app);
      app(req, res);
    });
    await new Promise((r) => server.listen(0, '127.0.0.1', r));
    const { port } = server.address();
    for (const [id, c] of Object.entries(g.routes)) {
      if (c.major && c.major !== major) continue;
      const shape = shapes[id];
      if (!shape) {
        problem(id, 'no stored shape');
        continue;
      }
      log = [];
      const answers = [];
      for (const r of c.requests) {
        const { times = 1 } = r;
        for (let i = 0; i < times; i++) {
          counts.requests++;
          try {
            answers.push(await send(port, r));
          } catch (e) {
            problem(id, e.message);
          }
        }
      }
      check(id, shape, answers, log, c);
      delete shapes[id];
    }
    await new Promise((r) => server.close(r));
  }
  const result = { express, counts, unchecked: Object.keys(shapes), disagreements: problems };
  fs.writeFileSync(args.out, JSON.stringify(result, null, 2) + '\n');
  console.log(JSON.stringify({ express, ...counts, unchecked: result.unchecked.length, disagreements: problems.length }));
  for (const p of problems) console.log('  ' + p);
  process.exit(problems.length === 0 ? 0 : 1);
}
main();
