const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function setup(a) { const b = a; b.use(st); }
setup(app);
app.get('/c/recvalias', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
