const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
class Server { constructor(a) { a.listen; } } const start = () => new Server(app);
app.get('/c/givenafter', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
