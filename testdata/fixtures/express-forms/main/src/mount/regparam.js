const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); function go(a) { a.param('id', st); a.response.json = function (b) { return this.send({ w: b }); }; }
app.get('/c/regparam', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
