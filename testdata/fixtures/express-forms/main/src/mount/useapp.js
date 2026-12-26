const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.use((req, res, next) => { sub2(req, res, next); });
const sub2 = express.Router();
sub2.use(st);
app.get('/c/useapp', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
