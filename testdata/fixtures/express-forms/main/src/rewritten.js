// Row SH-E42: code of this repository writes req.url, so no test of the
// address or the method is decided here.
const express = require('express');
const app = express();
const deny = (req, res) => { if (req.originalUrl.startsWith('/api/chat')) { res.status(400).json({ no: 1 }); return true; } return false; };
app.get('/t/kept', (req, res) => { if (deny(req, res)) return; res.json({ a: 1 }); });
module.exports = app;
