const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
go(app); function go(a) { a.all('/c/other', st); a.post('/c/regother', st); a.set('etag', false); a.get('etag'); }
app.get('/c/regother', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
