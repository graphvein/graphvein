// Row DA-E7: tests register middleware on this app and mount its router on
// apps of their own; the served app has none of it.
const express = require('express');
const router = require('./router');
const setup = require('./setup');
const app = express();
setup(app);
app.use('/s', router);
app.get('/s/own', (req, res) => { res.json({ own: 1 }); });
module.exports = app;
