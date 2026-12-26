const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.use('/c/pre', st);
app.get('/c/prefix', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
