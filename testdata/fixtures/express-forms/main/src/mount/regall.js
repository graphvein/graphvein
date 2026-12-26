const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); function go(a) { a.all('/c/regall', st); }
app.get('/c/regall', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
