const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const app = express();
async function setup(a) { a.use(rd); }
setup(app);
app.get('/c/recvuse', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
