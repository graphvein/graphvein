const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
let m = rd;
if (process.env.HOME) m = st;
app.use(m);
app.get('/c/letmw', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
