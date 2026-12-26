const express = require('express');
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
app.route('/c/routeget2').get(st).get((req, res) => { res.json({ h: 1 }); });
module.exports = app;
