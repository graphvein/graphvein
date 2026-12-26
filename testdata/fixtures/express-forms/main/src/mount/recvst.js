const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function setup(a) { a.use(st); }
setup(app);
app.get('/c/recvst', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
