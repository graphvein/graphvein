const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); function go(a) { a.route('/c/regchain').get((req, res) => { res.status(203).json({ s: 1 }); }); }
app.get('/c/regchain', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
