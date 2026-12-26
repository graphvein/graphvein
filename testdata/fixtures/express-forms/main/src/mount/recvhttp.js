const express = require('express');
const app = express();
const http = require('http');
http.createServer(app);
app.get('/c/recvhttp', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
