const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
async function outer(a) { inner(a); }
function inner(b) { b.use(st); }
outer(app);
app.get('/c/recvnest', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
