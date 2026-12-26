const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const sub = express();
sub.get('/c/sub', (req, res) => { res.json({ h: 1 }); });
app.use(st);
app.use(sub);
module.exports = app;
