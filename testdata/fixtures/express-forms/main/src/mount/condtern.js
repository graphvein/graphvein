const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.use(process.env.HOME ? st : rd);
app.get('/c/condtern', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
