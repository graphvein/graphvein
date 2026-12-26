const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function setup(a) { [st].forEach((m) => a.use(m)); }
setup(app);
app.get('/c/recvloop', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
