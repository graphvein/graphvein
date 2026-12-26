const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); function go(a) { a['use'](st); }
app.get('/c/regkey', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
