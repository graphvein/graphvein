const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function setup(a) { a.use('/c/zzz', st); }
setup(app);
app.get('/c/recvother', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
