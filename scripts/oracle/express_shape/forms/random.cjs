// Random middleware for the forms oracle: writes COUNT middleware built
// from branches, loops, try, switch, callbacks and awaits around next(), a
// status, a Content-Type and sends, each registered before a handler
// without and with a status, half of them through a wrapper (row SH-E51).
//
// node random.cjs --seed N --count N --out DIR
'use strict';
const fs = require('fs');
const path = require('path');
const args = Object.fromEntries(process.argv.slice(2).join(' ').split('--').filter(Boolean).map((s) => s.trim().split(' ')));
let state = Number(args.seed) >>> 0;
const rnd = () => { state = (state + 0x6d2b79f5) >>> 0; let t = state; t = Math.imul(t ^ (t >>> 15), t | 1); t ^= t + Math.imul(t ^ (t >>> 7), t | 61); return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
const pick = (list) => list[Math.floor(rnd() * list.length)];
const tests = ['req.query.s', 'req.query.zz', "req.get('x-s') && req.query.s", '!req.query.s', "req.query.s === 'QQ'", 'res.headersSent', "req.method === 'POST'"];
const simple = ['next();', 'next();', 'next();', 'res.status(202);', 'res.statusCode = 202;', "res.type('text/x');", "res.set('Content-Type', 'text/x');", "res.set('X-A', '1');", 'res.locals.a = 1;', 'req.x = 1;',
  'res.status(401).json({ m: 1 });', 'return res.status(401).json({ m: 1 });', 'return;', 'return next();', "next('route');", "return next(new Error('e'));", "throw new Error('t');", 'done();', 'set(202);', 'await 0;',
  'req.query.zz && res.status(202);', 'req.query.s ? next() : res.status(202);', 'res.status(203).end();', "res['status'](202);", 'req.res.status(202);'];
function statement(depth, loop) {
  const block = (l = loop) => { const n = 1 + Math.floor(rnd() * 3); return Array.from({ length: n }, () => statement(depth + 1, l)).join(' '); };
  if (depth > 3 || rnd() < 0.55) return loop && rnd() < 0.15 ? pick(['break;', 'continue;']) : pick(simple);
  switch (pick(['if', 'ifelse', 'for', 'while', 'try', 'finally', 'switch', 'then', 'timer', 'call', 'label'])) {
    case 'if': return `if (${pick(tests)}) { ${block()} }`;
    case 'ifelse': return `if (${pick(tests)}) { ${block()} } else { ${block()} }`;
    case 'for': return `for (const i of [1, 2]) { ${block(true)} }`;
    case 'while': return `do { ${block(true)} } while (0);`;
    case 'try': return `try { ${block()} } catch (e) { ${block()} }`;
    case 'finally': return `try { ${block()} } finally { ${block()} }`;
    case 'switch': return `switch (req.query.s) { case 'QQ': ${block(false)} break; default: ${block(false)} }`;
    case 'then': return `Promise.resolve().then(async () => { ${block(false)} }).catch(() => {});`;
    case 'timer': return `setImmediate(async () => { try { ${block(false)} } catch {} });`;
    case 'call': return `await (async () => { ${block(false)} })();`;
    default: return `a${depth}: { if (${pick(tests)}) break a${depth}; ${block(false)} }`;
  }
}
const wrappers = ['chain', 'block', 'answers'];
const lines = ["const express = require('express');", 'const app = express();',
  'const H = (req, res) => { if (!res.headersSent) res.json({ h: 1 }); };', 'const L = (req, res) => { if (!res.headersSent) res.status(201).json({ h: 1 }); };',
  'const chain = (fn) => (req, res, next) => Promise.resolve(fn(req, res, next)).catch(next);',
  'const block = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { next(e); } };',
  'const answers = (fn) => async (req, res, next) => { try { await fn(req, res, next); } catch (e) { if (!res.headersSent) res.status(500).json({ e: 1 }); } };'];
for (let i = 0; i < Number(args.count); i++) {
  const n = 1 + Math.floor(rnd() * 5);
  lines.push(`const m${i} = async (req, res, next) => { const done = () => next(); const set = (c) => res.status(c); ${Array.from({ length: n }, () => statement(0, false)).join(' ')} };`);
  const use = rnd() < 0.5 ? `m${i}` : `${pick(wrappers)}(m${i})`;
  lines.push(`app.get('/f/${i}/h', ${use}, H);`, `app.get('/f/${i}/l', ${use}, L);`);
}
lines.push('module.exports = app;');
fs.mkdirSync(path.join(args.out, 'src'), { recursive: true });
fs.writeFileSync(path.join(args.out, 'package.json'), '{ "name": "random", "version": "1.0.0", "private": true, "dependencies": { "express": "4.21.1" } }\n');
fs.writeFileSync(path.join(args.out, 'src/app.js'), lines.join('\n') + '\n');
