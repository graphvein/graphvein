const express = require('express');
const app = express();
app.get('/c/twohandlers', (req, res) => { res.json({ h: 1 }); }, (req, res) => { res.status(201).json({ x: 1 }); });
module.exports = app;
