// Row SH-E25: a status Express 4 reads from two arguments or a number;
// Express 5 sends these forms with another status.
const express = require('express');
const app = express();
app.get('/o/after', (req, res) => { res.json({ a: 1 }, 203); });
app.get('/o/before', (req, res) => { res.json(203, { a: 1 }); });
app.get('/o/send', (req, res) => { res.send(204); });
app.get('/o/sendtwo', (req, res) => { res.send(203, 'x'); });
module.exports = app;
