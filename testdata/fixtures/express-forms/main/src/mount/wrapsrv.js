const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const outer = express();
outer.use(st);
outer.use(app);
app.get('/c/wrapsrv', (req, res) => { res.json({ h: 1 }); });
module.exports = outer;
