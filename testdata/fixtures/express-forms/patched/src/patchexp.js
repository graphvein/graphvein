const express = require('express');
const app = express();
require('./patch');
app.get('/c/patchexp', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
