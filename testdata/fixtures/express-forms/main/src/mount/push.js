const express = require('express');
const rd = (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ m: 1 }); next(); };
const st = (req, res, next) => { res.status(202); next(); };
const app = express();
const ms = [rd];
ms.push(st);
app.get('/c/push', ms, (req, res) => { res.json({ h: 1 }); });
module.exports = app;
