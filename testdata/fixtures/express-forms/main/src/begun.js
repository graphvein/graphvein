// Rows SH-E23, SH-E25 and SH-E27: a response written in parts, a status
// set in another form, and the forms Express 4 reads a status from.
const express = require('express');
const app = express();
app.get('/p/head', (req, res) => { res.writeHead(404); res.end(); });
app.get('/p/headtype', (req, res) => { res.writeHead(404, { 'Content-Type': 'text/plain' }).end('no'); });
app.get('/p/headbranch', (req, res) => { if (req.query.s) { res.writeHead(404); return res.end(); } res.json({ a: 1 }); });
app.get('/p/write', (req, res) => { res.write('x'); res.end(); });
app.get('/p/writestatus', (req, res) => { res.status(201).write('x'); res.end(); });
app.get('/p/writelate', (req, res) => { res.write('x'); res.status(404).end(); });
app.get('/p/writebranch', (req, res) => { if (req.query.s === 'no') return res.status(400).json({ m: 1 }); res.write('x'); res.end(); });
app.get('/p/flush', (req, res) => { res.set({ 'Content-Type': 'text/event-stream' }); res.flushHeaders(); res.write('data: 1\n\n'); res.end(); });
app.get('/p/chained', (req, res) => { res.status(201).set('X-A', '1'); res.json({ a: 1 }); });
app.get('/p/reqres', (req, res) => { req.res.status(203); res.json({ a: 1 }); });
app.get('/p/reqresalias', (req, res) => { const r = req.res; r.status(203); res.json({ a: 1 }); });
app.get('/p/reqreskeys', (req, res) => { const { res: r } = req; r.status(203); res.json({ a: 1 }); });
app.get('/p/reqrespass', (req, res) => { over(req); res.json({ a: 1 }); });
function over(r) { r.res.status(203); }
app.get('/p/resreqres', (req, res) => { res.req.res.status(203); res.json({ a: 1 }); });
app.get('/p/reqrestype', (req, res) => { req.res.type('text/x'); res.json({ a: 1 }); });
app.get('/p/reqresliteral', (req, res) => { req.res.status(203); res.status(201).json({ a: 1 }); });
app.get('/p/key', (req, res) => { res['status'](203); res.json({ a: 1 }); });
app.get('/p/keychain', (req, res) => { res['status'](203)['json']({ a: 1 }); });
app.get('/p/keyread', (req, res) => { const m = 'status'; res[m](203); res.json({ a: 1 }); });
app.get('/p/taken', (req, res) => { const st = res.status.bind(res); st(203); res.json({ a: 1 }); });
app.get('/p/called', (req, res) => { res.status.call(res, 203); res.json({ a: 1 }); });
app.get('/p/replaced', (req, res) => { const end = res.end; res.end = function (...a) { this.statusCode = 203; return end.apply(this, a); }; res.json({ a: 1 }); });
app.get('/p/two', (req, res) => { if (res.json.length > 5) res.json({ a: 1 }, 203); else res.status(200).json({ a: 1 }); });
app.get('/p/number', (req, res) => { if (express.json.length > 5) return res.send(204); res.json({ a: 1 }); });
app.get('/p/default', (req, res) => { const f = (r = req) => r.query.s; res.json({ v: f() }); });
app.get('/p/defaultkey', (req, res) => { const f = ({ r = req } = {}) => r.query.s; res.json({ v: f() }); });
app.get('/p/defaultfn', (req, res) => { function f(a, r = req.query) { return r.s; } res.json({ v: f(1) }); });
module.exports = app;
