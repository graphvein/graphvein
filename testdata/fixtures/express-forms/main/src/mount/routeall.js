const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.route('/c/routeall').all(st).get((req, res) => { res.json({ h: 1 }); });
module.exports = app;
