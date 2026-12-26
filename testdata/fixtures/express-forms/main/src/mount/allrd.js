const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const app = express();
app.all('/c/*', rd);
app.get('/c/allrd', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
