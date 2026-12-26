const express = require('express');
const app = express();
const make = (o, deps) => (req, res, next) => { if (req.query.s === deps.no) return res.status(403).json({ m: 1 }); next(); };
const deps = { no: 'no' };
const guard = (o) => make(o, deps);
app.use(guard({}));
app.get('/c/delegated', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
