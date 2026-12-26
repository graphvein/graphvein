// Middleware in the forms applications write: exported with CommonJS and
// imported by destructuring, by member and as a module.
const { z } = require('zod');
const { deny } = require('./reply');

const KEYS = { 'key-1': { id: 1 } };

// SH-E40, SH-E41: a header read and a 401 of its own.
const requireKey = (req, res, next) => {
  const key = req.headers['x-api-key'];
  if (!KEYS[key]) {
    return res.status(401).json({ error: 'key' });
  }
  req.account = KEYS[key];
  next();
};

function lookup(token, done) {
  setImmediate(() => done(token === 'bad' ? new Error('bad') : null, { token }));
}

// SH-E39: sends inside a callback, each followed by a return, and next()
// after them in the same callback.
function requireToken(req, res, next) {
  const header = req.get('Authorization');
  if (!header) return res.sendStatus(401);
  lookup(header, (err, user) => {
    if (err) {
      return res.status(403).send({ reason: 'token' });
    }
    if (user.token === 'late') {
      res.status(419).end();
    } else {
      req.user = user;
      next();
    }
  });
}

// SH-E39: a factory of one middleware; SH-E35: the sends are in a function
// it calls.
function requireRole(role) {
  return (req, res, next) => {
    const roles = (req.query.role || '').split(',');
    if (!roles.includes(role)) {
      return deny(res, 'role');
    }
    return next();
  };
}

// SH-E39: a status that only a new error follows never reaches the handler.
function requireTenant(req, res, next) {
  if (!req.headers['x-tenant']) {
    res.status(400);
    return next(new Error('tenant'));
  }
  next();
}

const Paging = z.object({ limit: z.string(), offset: z.string().optional() });

// SH-E40: a schema names what it reads; never required.
function paging(req, res, next) {
  const page = Paging.safeParse(req.query);
  if (!page.success) {
    return res.status(422).json({ issues: page.error.issues.length });
  }
  next();
}

// SH-E42: an answer to OPTIONS only is none of a GET route's.
const preflight = (req, res, next) => {
  if (req.method === 'OPTIONS') {
    return res.sendStatus(204);
  }
  next();
};

module.exports = { preflight, requireKey, requireToken, requireRole, requireTenant, paging };
