const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.get('/c/after', (req, res) => { res.json({ h: 1 }); });
app.use(st);
module.exports = app;
