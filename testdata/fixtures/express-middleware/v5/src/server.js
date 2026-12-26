const express = require('express');
const mongoSanitize = require('express-mongo-sanitize');

const server = express();
server.use(express.json());

// SH-E38: under Express 5 express-mongo-sanitize throws, because
// req.query has no setter: the entry holds for Express 4 only.
server.get('/sanitized', mongoSanitize(), (req, res) => {
  res.json({ ok: true });
});

function requireKey(req, res, next) {
  if (!req.headers['x-api-key']) {
    return res.status(401).json({ error: 'key' });
  }
  next();
}
server.get('/key', requireKey, (req, res) => {
  res.json({ ok: true });
});

module.exports = { server };
