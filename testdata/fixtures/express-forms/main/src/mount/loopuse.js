const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
[st].forEach((m) => app.use(m));
app.get('/c/loopuse', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
