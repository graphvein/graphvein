const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const common = express.Router();
common.use(st);
app.use(common);
app.get('/c/sib', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
