const express = require('express');
const app = express();
app.get('/c/wrapfn', (req, res) => { res.json({ h: 1 }); });
const outer = (req, res) => { res.statusCode = 202; app(req, res); };
module.exports = outer;
