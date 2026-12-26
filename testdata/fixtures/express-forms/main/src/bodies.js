// Rows SH-E27, SH-E46 and SH-E47: bodies read from a const and from a
// string, and every place that sends the same response.
const express = require('express');
const app = express();
const TEXT = 'module';
app.get('/b/const', (req, res) => { const out = { a: 1, b: 2 }; res.json(out); });
app.get('/b/constsend', (req, res) => { const out = { a: 1 }; res.send(out); });
app.get('/b/literal', (req, res) => { res.send('text'); });
app.get('/b/template', (req, res) => { res.send(`v ${req.path}`); });
app.get('/b/conststring', (req, res) => { const s = 'text'; res.status(202).send(s); });
app.get('/b/jsonstring', (req, res) => { res.json('text'); });
app.get('/b/endstring', (req, res) => { res.end('text'); });
app.get('/b/typed', (req, res) => { res.type('text/plain').send('text'); });
app.get('/b/module', (req, res) => { res.send(TEXT); });
app.get('/b/empty', (req, res) => { res.status(204).send('text'); });
app.get('/b/written', (req, res) => { const out = { a: 1 }; out.b = 2; res.json(out); });
app.get('/b/deleted', (req, res) => { const out = { a: 1, b: 2 }; delete out.a; res.json(out); });
app.get('/b/assigned', (req, res) => { const out = { a: 1 }; Object.assign(out, { b: 2 }); res.json(out); });
app.get('/b/aliased', (req, res) => { const out = { a: 1 }; const o = out; o.b = 2; res.json(out); });
app.get('/b/passed', (req, res) => { const out = { a: 1 }; add(out); res.json(out); });
app.get('/b/looped', (req, res) => { const out = {}; for (const k of ['a', 'b']) out[k] = 1; res.json(out); });
app.get('/b/held', (req, res) => { const out = { a: 1 }; const box = { out }; box.out.b = 2; res.json(out); });
app.get('/b/logged', (req, res) => { const out = { a: 1 }; console.log(out); JSON.stringify(out); res.json(out); });
app.get('/b/let', (req, res) => { let out = { a: 1 }; if (req.query.zz) out = { c: 1 }; res.json(out); });
app.get('/b/places', (req, res) => {
  if (req.query.s === 'no') return res.status(400).json({ message: 'a' });
  if (req.query.zz) return res.status(400).json({ message: 'b' });
  return refuse(res);
});
function refuse(res) { res.status(400).json({ message: 'c' }); }
function add(o) { o.b = 2; }
module.exports = app;
