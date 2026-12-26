// Compares the stored sections of the Next.js forms with what the served
// handlers echo; see forms.sh.
import fs from 'node:fs';

const [claims, base, label] = process.argv.slice(2);
let routes = 0;
let none = 0;
let echoed = 0;
let wrong = 0;
for (const line of fs.readFileSync(claims, 'utf8').split('\n')) {
  if (!line) continue;
  const o = JSON.parse(line);
  if (o.kind !== 'route') continue;
  routes++;
  const shape = o.attributes.shape_full || o.attributes.shape;
  const method = o.attributes.method;
  const r = await fetch(`${base}${o.attributes.paths[0].template}?s=QQ`, {
    method,
    headers: { 'content-type': 'application/json' },
    body: method === 'POST' ? '{"s":"BB"}' : undefined,
  });
  const text = await r.text();
  for (const [section, mark] of [['query', 'QQ'], ['body', 'BB']]) {
    const read = text.includes(mark);
    if (read) echoed++;
    const state = shape[section].state;
    if (state !== 'none_found' && state !== 'provably_none') continue;
    none++;
    if (read) {
      wrong++;
      console.log(`disagree ${o.name}: ${section} is ${state}, but the answer holds what was sent there`);
    }
  }
}
console.log(JSON.stringify({ next: label, routes, none, echoed, disagree: wrong }));
process.exit(wrong > 0 || echoed === 0 ? 1 : 0);
