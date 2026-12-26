const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const ctx = {}; ctx.app = app; go(ctx); function go(c) { c.app.use(st); }
app.get('/c/givenmember', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
