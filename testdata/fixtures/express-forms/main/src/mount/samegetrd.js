const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const app = express();
app.get('/c/samegetrd', rd);
app.get('/c/samegetrd', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
