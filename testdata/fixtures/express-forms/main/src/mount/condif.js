const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
if (process.env.HOME) app.use(st);
app.get('/c/condif', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
