const express = require('express');
const app = express();
const make = (o) => (req, res, next) => { res.status(o.s); next(); };
const guard = (o) => { return make(o); };
app.use(guard({ s: 202 }));
app.get('/c/delegatedst', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
