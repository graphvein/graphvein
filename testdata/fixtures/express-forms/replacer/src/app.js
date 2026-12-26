// The application setting `json replacer` removes a field of every body.
const express = require('express');
const app = express();
app.set('json replacer', (key, value) => (key === 'secret' ? undefined : value));
app.get('/j/json', (req, res) => { res.json({ a: 1, secret: 2 }); });
app.get('/j/send', (req, res) => { res.status(201).send({ a: 1, secret: 2 }); });
app.get('/j/text', (req, res) => { res.send('text'); });
app.get('/j/mw', (req, res, next) => { if (req.query.s === 'no') return res.status(401).json({ no: 1, secret: 2 }); next(); }, (req, res) => { res.json({ secret: 1 }); });
module.exports = app;
