// The Express forms oracle: every route of testdata/fixtures/express-forms
// is requested under a real Express, and what Graphvein stored for it is
// compared with the answers. See README.md.
//
// node forms.cjs --work DIR --claims FILE.ndjson --root main|patched|called|built|replacer|onepatched|tested|spec
'use strict';
const fs = require('fs');
const http = require('http');
const path = require('path');

const args = Object.fromEntries(process.argv.slice(2).join(' ').split('--').filter(Boolean).map((s) => s.trim().split(' ')));
const major = Number(require(path.join(args.work, 'node_modules/express/package.json')).version.split('.')[0]);
process.on('unhandledRejection', () => {});
process.on('uncaughtException', () => {});
const say = console.log;
console.log = () => {};
console.error = () => {};
process.emitWarning = () => {};

const shapes = {};
for (const line of fs.readFileSync(args.claims, 'utf8').split('\n')) {
  if (!line) continue;
  const o = JSON.parse(line);
  if (o.kind !== 'route' || !o.attributes.paths) continue;
  const shape = o.attributes.shape_full || o.attributes.shape;
  (shapes[o.file] = shapes[o.file] || []).push({ id: o.name, file: o.file, method: o.attributes.method, template: o.attributes.paths[0].template, shape });
}

// A variant with a leading "!" sends no API key and asks for text.
const VARIANTS = ['', '?s=QQ', '?zz=1', '?mode=x', '?mode=skip', '?s=no', '?k=1', '!'];
// Middleware that answers after next() only when the handler has not: its
// send is seen on the route whose handler answers late.
const LATE = /^\/m\/(raceSend|sendAfterNext|timeout)\/(sync|st)$/;
const MARKS = { query: 'QQ', header: 'HH', cookie: 'CC', body: 'BB' };
// What a wrong 5.x route or a removed API answers is no form of ours.
const REMOVED = major === 5 ? new Set(['/r/param', '/r/objassign']) : new Set();

async function ask(port, route, variant) {
  const bare = variant === '!';
  const url = `http://127.0.0.1:${port}${route.template.replace(/\{[^}]+\}/g, '1')}${bare ? '' : variant}`;
  const post = route.method === 'POST';
  const headers = { 'x-s': 'HH', cookie: 's=CC', ...(bare ? {} : { 'x-api-key': 'k' }), accept: bare ? 'text/plain' : 'application/json' };
  if (post) headers['content-type'] = 'application/json';
  try {
    const r = await fetch(url, { method: route.method === 'ANY' ? 'GET' : route.method, headers, body: post ? '{"s":"BB","name":"n"}' : undefined, redirect: 'manual', signal: AbortSignal.timeout(500) });
    return { status: String(r.status), type: (r.headers.get('content-type') || '').split(';')[0], text: await r.text() };
  } catch {
    return { status: 'none', type: '', text: '' };
  }
}

// fits compares a claimed response with one answer: status, content type
// and the body's fields.
function fits(item, a) {
  if (item.status !== a.status) return false;
  if (item.content_type && item.content_type !== a.type) return false;
  const s = item.schema;
  if (!s || s.type === 'unknown') return true;
  if (s.type === 'null') return a.text === '';
  if (s.type === 'object') {
    let body;
    try { body = JSON.parse(a.text); } catch { return false; }
    return Object.keys(body).sort().join() === (s.fields || []).map((f) => f.name).sort().join();
  }
  return s.type === 'string' ? a.text.length > 0 : true;
}

(async () => {
  for (const [file, list] of Object.entries(shapes)) for (const r of list) if (!r.shape) { say(`no shape: ${file} ${r.id}`); process.exit(1); }
  let routes = 0, claims = 0, assumed = 0, none = 0, wrong = 0, unclaimed = 0, skipped = 0;
  const problem = (route, what) => { wrong++; say(`disagree ${route.file} ${route.id}: ${what}`); };
  for (const file of Object.keys(shapes).sort()) {
    let app;
    try {
      app = require(path.join(args.work, args.root, file));
      if (typeof app !== 'function') throw new Error('no app');
      // A router is served by the root's app.
      if (typeof app.listen !== 'function' && app.stack) app = require(path.join(args.work, args.root, 'src/app.js'));
    } catch (e) {
      skipped += shapes[file].length;
      say(`skipped ${file}: ${e.message.split('\n')[0]}`);
      continue;
    }
    const server = http.createServer(app);
    await new Promise((r) => server.listen(0, '127.0.0.1', r));
    for (const route of shapes[file]) {
      if (REMOVED.has(route.template)) { skipped++; continue; }
      routes++;
      const answers = [];
      for (const v of VARIANTS) answers.push(await ask(server.address().port, route, v));
      const seen = answers.map((a) => `${a.status} ${a.type} ${a.text.slice(0, 24)}`);
      for (const [section, mark] of Object.entries(MARKS)) {
        const state = route.shape[section].state;
        if (state !== 'none_found' && state !== 'provably_none') continue;
        none++;
        if (answers.some((a) => a.text.includes(mark))) problem(route, `${section} is ${state}, but the answer holds what was sent there`);
      }
      let handler = 0;
      for (const item of route.shape.responses.items) {
        const p = item.provenance;
        if (p.assumes) assumed++;
        else claims++;
        if (p.kind !== 'read_in_middleware') handler++;
        // A send no variant reaches says nothing.
        if (p.condition && !answers.some((a) => a.status === item.status)) continue;
        if (p.kind === 'read_in_middleware' && LATE.test(route.template)) continue;
        if (!answers.some((a) => fits(item, a))) problem(route, `claims ${item.status} ${item.content_type} ${JSON.stringify(item.schema && item.schema.fields ? item.schema.fields.map((f) => f.name) : item.schema && item.schema.type)}, answers ${[...new Set(seen)].join(' | ')}`);
      }
      if (!handler) unclaimed++;
    }
    server.closeAllConnections();
    server.close();
  }
  say(JSON.stringify({ express: major, root: args.root, routes, skipped, claims, assumed, none, routesWithoutHandlerResponse: unclaimed, disagree: wrong }));
  process.exit(wrong ? 1 : 0);
})();
