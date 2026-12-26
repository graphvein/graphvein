const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const r = express.Router();
app.use(r);
r.use(st);
r.get('/c/lateuse', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
