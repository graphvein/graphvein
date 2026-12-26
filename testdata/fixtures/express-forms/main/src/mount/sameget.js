const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.get('/c/sameget', st);
app.get('/c/sameget', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
