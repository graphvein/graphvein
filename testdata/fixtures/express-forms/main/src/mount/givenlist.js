const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
[app].forEach((a) => a.use(st));
app.get('/c/givenlist', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
