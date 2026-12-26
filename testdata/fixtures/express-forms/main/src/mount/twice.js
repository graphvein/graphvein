const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const r = express.Router();
r.get('/twice', (req, res) => { res.json({ h: 1 }); });
app.use('/c', st, r);
app.use('/d', r);
module.exports = app;
