const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
for (const m of [st]) app.use(m);
app.get('/c/loopuse2', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
