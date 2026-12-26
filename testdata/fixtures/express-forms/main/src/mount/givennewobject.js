const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
class Server { constructor({ web }) { web.use(st); } } new Server({ web: app });
app.get('/c/givennewobject', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
