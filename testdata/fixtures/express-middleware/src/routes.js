const express = require('express');
const { requireKey, requireToken, requireRole, requireTenant, paging } = require('./auth');
const auth = require('./auth');
const effects = require('./effects');
const stamp = require('./stamp');
const { show } = require('./handlers');
const mw = require('./middleware');
const gate = require('./mixed');
const { half } = require('./mixed');

const router = express.Router();

// SH-E37: nothing used, in the handler or in the middleware before it.
router.get('/plain', stamp, (req, res) => {
  res.json({ ok: true });
});

// SH-E38..SH-E41: CommonJS imports by destructuring and by member.
router.get('/key', requireKey, (req, res) => {
  res.json({ id: req.account.id });
});
router.get('/member', auth.requireKey, (req, res) => {
  res.json({ id: req.account.id, q: req.query.q });
});
router.get('/token', requireToken, (req, res) => {
  res.json({ user: req.user.token });
});
router.get('/role', requireRole('admin'), (req, res) => {
  res.json({ admin: true });
});
router.get('/tenant', requireTenant, (req, res) => {
  res.json({ tenant: true });
});
router.get('/paging', paging, (req, res) => {
  res.json({ page: true });
});

router.get('/preflight', auth.preflight, (req, res) => {
  res.json({ get: true });
});

// Exports spread together, and a function with members.
router.get('/settled', mw.requireKey, mw.stamp, (req, res) => {
  res.json({ settled: true });
});
router.get('/spread', mw.requireRole('admin'), (req, res) => {
  res.json({ spread: true });
});
router.get('/gate', gate, half, (req, res) => {
  res.json({ gate: true });
});

// Arrays, inline and named; the same middleware twice is one reading.
const guards = [requireKey, requireRole('admin')];
router.get('/array', [stamp, requireKey], (req, res) => {
  res.json({ array: true });
});
router.get('/named-array', guards, (req, res) => {
  res.json({ array: true });
});

// SH-E35: a handler exported with CommonJS.
router.get('/exported', requireKey, show);

// SH-E36: a handler that is not a proven function keeps what its
// middleware reads and answers.
const wrap = (f) => (req, res, next) => f(req, res).catch(next);
router.get('/wrapped-handler', requireKey, wrap(async (req, res) => {
  res.json({ wrapped: true });
}));

// SH-E25: each of these withholds the handler's response.
router.get('/status', effects.setsStatus, (req, res) => {
  res.json({ a: 1 });
});
router.get('/type', effects.setsType, (req, res) => {
  res.json({ a: 1 });
});
router.get('/attachment', effects.setsTypeByName, (req, res) => {
  res.json({ a: 1 });
});
router.get('/wrapped', effects.replacesJson, (req, res) => {
  res.json({ a: 1 });
});
router.get('/soft', effects.setsStatusOnError, (req, res) => {
  res.json({ a: 1 });
});
router.get('/kept', effects.passesResponse, (req, res) => {
  res.json({ a: 1 });
});
router.get('/closed', effects.closed, (req, res) => {
  res.json({ a: 1 });
});

// An error handler among the arguments is skipped.
router.get('/skipped', effects.onError, (req, res) => {
  res.json({ a: 1 });
});

// SH-E43: owner is the server's, title is the client's.
router.post('/stamped', effects.stampBody, (req, res) => {
  res.status(201).json({ owner: req.body.owner, title: req.body.title, note: req.body.note });
});
router.post('/replaced', effects.replacesQuery, (req, res) => {
  res.status(201).json({ seen: req.body.seen });
});

// An alias of the request is the request.
const byAlias = (req, res, next) => {
  const r = req;
  if (!r.query.alias) return res.sendStatus(406);
  next();
};
router.get('/alias', byAlias, (req, res) => {
  const incoming = req;
  res.json({ lang: incoming.get('accept-language') });
});

// SH-E37 does not hold: the request leaves in a form not read.
router.get('/leaves', (req, res) => {
  const context = { req, user: 1 };
  res.json({ keys: Object.keys(context).length });
});
router.get('/arguments', function counted() {
  arguments[1].json({ count: arguments.length });
});
router.get('/url', (req, res) => {
  res.json({ length: req.originalUrl.length, host: req.hostname });
});
router.get('/twice', (req, res) => {
  const { query } = req;
  const size = ((query) => query)(3);
  res.json({ size, first: query.first });
});

module.exports = router;
