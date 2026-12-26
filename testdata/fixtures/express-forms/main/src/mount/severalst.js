const express = require('express');
const app = express();
const pick = (on) => { if (!on) return (req, res, next) => next(); return st2; function st2(req, res, next) { res.status(202); next(); } };
app.use(pick(true));
app.get('/c/severalst', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
