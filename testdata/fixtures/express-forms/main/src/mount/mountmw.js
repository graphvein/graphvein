const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const app = express();
const r = express.Router();
r.get('/mountmw', (req, res) => { res.json({ h: 1 }); });
app.use('/c', rd, r);
module.exports = app;
