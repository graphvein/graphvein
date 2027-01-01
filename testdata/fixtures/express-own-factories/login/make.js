const express = require('express');
module.exports = () => { const app = express(); app.use(requireLogin); app.get('/inside', send); return app; };
function requireLogin(req, res, next) { if (!req.headers.authorization) return res.status(401).end(); next(); }
function send(req, res) { res.json({}); }
