const express = require('express');
const c = require('./ctrl');
const app = express();
app.use(express.json());
const wrap = (fn) => (...args) => Promise.resolve(fn(...args)).catch(args[2]);
const wrap2 = (fn) => (req, res, next) => Promise.resolve(fn(req, res, next)).catch(next);
const wrap3 = (fn) => function (req, res, next) { return fn.apply(this, arguments); };
const H = (req, res) => { res.json({ v: req.query.s }); };
app.get('/w/rest', (...args) => c.get(...args));
app.get('/w/wrap', wrap(H));
app.get('/w/wrap2', wrap2(H));
app.get('/w/wrap3', wrap3(H));
app.get('/w/apply', function () { return c.m.apply(c, arguments); });
app.get('/w/bind', c.m.bind(c));
app.get('/w/arrow', (req, res) => c.m(req, res));
app.get('/w/oneparam', (req) => { req.res.json({ v: req.query.s }); });
app.get('/w/cookie', (req, res) => { const t = (req.header('cookie') || '').split('=')[1]; res.json({ v: t }); });
app.get('/w/cookie2', (req, res) => { const t = req.header('Cookie'); res.json({ v: t }); });
app.get('/w/dflt', (req, res) => { const f = (r, { s = r.query.s } = {}) => s; res.json({ v: f(req) }); });
function page(req, n = parseInt(req.query.s, 36)) { return n; }
app.get('/w/page', (req, res) => { res.json({ v: page(req).toString(36).toUpperCase() }); });
app.get('/w/hof', (req, res) => { const with_ = (cb) => cb(req); res.json({ v: with_((r) => r.query.s) }); });
app.get('/w/map', (req, res) => { res.json({ v: ['s'].map((k) => req.query[k]) }); });
app.get('/w/ret2', (req, res) => { const ctx = createCtx(req); res.json({ v: ctx.q() }); });
function createCtx(req) { return { q: () => req.query.s, req }; }
app.get('/w/this', function (req, res) { this.r = req; res.json({ v: this.r.query.s }); });
app.get('/w/if', (req, res) => { let q; ({ query: q } = req); res.json({ v: q.s }); });
app.get('/w/if2', (req, res) => { let q; [q] = [req.query]; res.json({ v: q.s }); });
app.get('/w/jsonspread', (req, res) => { res.json({ ...req.query }); });
app.get('/w/send', (req, res) => { res.send(req.query); });
const pre = (req, res) => { res.status(202); };
app.get('/w/argsfirst', function (req, res) { pre.apply(null, arguments); res.json({ a: 1 }); });
app.get('/w/restfirst', (req, ...rest) => { pre(req, ...rest); rest[0].json({ a: 1 }); });
app.get('/w/argscalled', (req, res) => { sendArgs(req, res); });
function sendArgs(req, res) { pre.apply(null, arguments); res.json({ a: 1 }); }
module.exports = app;
