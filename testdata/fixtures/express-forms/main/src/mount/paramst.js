const express = require('express');
const app = express();
app.param('id', (req, res, next, id) => { res.status(202); next(); });
app.get('/c/paramst/:id', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
