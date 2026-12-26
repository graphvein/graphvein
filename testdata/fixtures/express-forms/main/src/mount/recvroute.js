const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function setup(a) { a.get('/c/recvroute', st); }
setup(app);
app.get('/c/recvroute', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
