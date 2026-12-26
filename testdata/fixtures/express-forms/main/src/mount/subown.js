const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const sub = express();
sub.use(st);
sub.get('/c/subown', (req, res) => { res.json({ h: 1 }); });
app.use(sub);
module.exports = app;
