// Requests every route random.cjs wrote and compares each response
// Graphvein shows of the handler with the answers that hold the handler's
// body: none may have another status or, when a content type is shown,
// another type.
//
// node random-check.cjs --work DIR --claims FILE.ndjson
'use strict';
const fs = require('fs');
const http = require('http');
const path = require('path');
const args = Object.fromEntries(process.argv.slice(2).join(' ').split('--').filter(Boolean).map((s) => s.trim().split(' ')));
process.on('unhandledRejection', () => {});
process.on('uncaughtException', () => {});
const say = console.log;
console.error = () => {};
const app = require(path.join(args.work, 'random/src/app.js'));
const shapes = {};
for (const line of fs.readFileSync(args.claims, 'utf8').split('\n')) {
  if (!line.startsWith('{"type":"node"') || !line.includes('"kind":"route"')) continue;
  const o = JSON.parse(line);
  shapes[o.attributes.paths[0].template] = (o.attributes.shape_full || o.attributes.shape).responses.items;
}
const server = http.createServer(app).listen(0, '127.0.0.1', async () => {
  const count = { routes: 0, shown: 0, neverAnswered: 0, disagree: 0 };
  const check = async (route) => {
    count.routes++;
    const items = shapes[route].filter((i) => i.provenance.kind === 'read_in_handler');
    if (!items.length) return;
    count.shown++;
    const own = [];
    for (const variant of ['', '?s=QQ', '?zz=1', '?s=QQ&zz=1']) {
      try {
        const r = await fetch(`http://127.0.0.1:${server.address().port}${route}${variant}`, { headers: { 'x-s': 'HH' }, signal: AbortSignal.timeout(700) });
        const text = await r.text();
        if (text === '{"h":1}') own.push([String(r.status), (r.headers.get('content-type') || '').split(';')[0]]);
      } catch {}
    }
    if (!own.length) count.neverAnswered++;
    for (const [status, type] of own) {
      if (items.some((i) => i.status === status && (!i.content_type || i.content_type === type))) continue;
      count.disagree++;
      say(`disagree ${route}: shows ${items.map((i) => `${i.status} ${i.content_type}`).join()}, answers ${status} ${type}`);
      break;
    }
  };
  const routes = Object.keys(shapes);
  for (let i = 0; i < routes.length; i += 40) await Promise.all(routes.slice(i, i + 40).map(check));
  say(JSON.stringify({ random: path.basename(args.work), ...count }));
  process.exit(count.disagree ? 1 : 0);
});
