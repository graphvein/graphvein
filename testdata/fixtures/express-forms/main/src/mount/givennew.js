const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
class Server { constructor(a) { a.use(st); } } new Server(app);
app.get('/c/givennew', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
