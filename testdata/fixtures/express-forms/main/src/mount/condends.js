const express = require('express');
const app = express();
const stop = (req, res) => { res.status(503).json({ m: 1 }); };
const stops = (req, res, next) => stop(req, res, next);
if (process.env.CLUSTERED) app.use(stops);
app.get('/c/condends', (req, res) => { res.status(201).json({ h: 1 }); });
module.exports = app;
