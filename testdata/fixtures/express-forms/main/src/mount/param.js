const express = require('express');
const app = express();
app.param('id', (req, res, next, id) => { if (req.query.s === 'no') return res.status(404).json({ m: 1 }); next(); });
app.get('/c/param/:id', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
