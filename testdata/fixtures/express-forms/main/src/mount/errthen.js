const express = require('express');
const app = express();
app.use((err, req, res, next) => { res.status(202); next(); });
app.get('/c/errthen', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
