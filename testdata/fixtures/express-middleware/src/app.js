const express = require('express');
const cookieParser = require('cookie-parser');
const routes = require('./routes');
const libs = require('./libs');
const { requireKey, requireToken, requireRole } = require('./auth');
const stamp = require('./stamp');
const { mounted } = require('./mounted');

const app = express();

// Before every parser: no cookie is parsed for it (SH-E9).
app.use('/early', (req, res, next) => {
  if (req.cookies && req.cookies.sid) return res.sendStatus(409);
  next();
});
app.get('/early/ping', (req, res) => {
  res.json({ pong: true });
});

app.use(express.json());
app.use(cookieParser());
app.use('/routes', routes);
app.use('/libs', libs);
app.use('/mounted', mounted);

// Order and path (SH-E40): requireToken runs before /private/a and not
// before /public or /private-ish, and after /first.
app.get('/first', (req, res) => {
  res.json({ first: true });
});
app.use('/private', requireToken);
app.get('/private/a', (req, res) => {
  res.json({ a: true });
});
app.get('/private-ish', (req, res) => {
  res.json({ b: true });
});
app.get('/public', (req, res) => {
  res.json({ c: true });
});

// SH-E42: registered only in some runs.
if (process.env.ORACLE_KEYS) {
  app.use('/maybe', requireKey);
}
app.get('/maybe/a', (req, res) => {
  res.json({ maybe: true });
});

// SH-E42: one router on two mounts, one of them guarded.
const shared = express.Router();
shared.get('/item', (req, res) => {
  res.json({ item: true });
});
app.use('/open', shared);
app.use('/guarded', requireRole('admin'), shared);

// A cookie read by a middleware after cookie-parser.
app.use('/session', (req, res, next) => {
  if (!req.cookies.sid) {
    return res.redirect('/login');
  }
  next();
});
app.get('/session/me', stamp, (req, res) => {
  res.json({ me: true });
});

// A middleware after the route gives nothing.
app.get('/late', (req, res) => {
  res.json({ late: true });
});
app.use(requireKey);

app.use((err, req, res, next) => {
  res.status(res.statusCode >= 400 ? res.statusCode : 500).json({ failed: true });
});

module.exports = { app };
