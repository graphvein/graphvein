const express = require('express');
const app = express();
require('./setuphelper')(app);
app.get('/c/setupimp', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
