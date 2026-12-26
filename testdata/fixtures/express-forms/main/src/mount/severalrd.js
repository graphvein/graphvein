const express = require('express');
const app = express();
const pick = (on) => { if (!on) return (req, res, next) => next(); return (req, res, next) => { if (req.query.s === 'no') return res.status(403).json({ m: 1 }); next(); }; };
app.use(pick(true));
app.get('/c/severalrd', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
