const express = require('express');
const app = express();
const oj = express.response.json; app.response.json = function (b) { return oj.call(this, { w: b }); };
app.get('/c/protores', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
