const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); async function go(a) { a.all('/c/regasync', st); }
app.get('/c/regasync', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
