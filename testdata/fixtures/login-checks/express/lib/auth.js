const jwt = require("jsonwebtoken");
const errors = require("./errors");
const { Unauthorized } = require("./errors");

const ApiError = errors.ApiError;
const settings = require("./settings");

function requireLogin(req, res, next) {
  const header = req.headers.authorization;
  if (!header) {
    return res.status(401).json({ error: "login" });
  }
  req.user = { id: header };
  next();
}

function optionalLogin(req, res, next) {
  const header = req.get("authorization");
  if (!header) return next();
  if (header !== "good") return res.sendStatus(401);
  next();
}

function throwing(req, res, next) {
  if (!req.headers.authorization) {
    throw new Unauthorized();
  }
  next();
}

function passing(req, res, next) {
  const token = req.cookies && req.cookies.token;
  if (!token) return next(new ApiError("login", 401));
  next();
}

function verified(req, res, next) {
  const token = req.headers["authorization"];
  jwt.verify(token, process.env.SECRET, (err, user) => {
    if (err) return res.sendStatus(403);
    req.user = user;
    next();
  });
}

function needsUser(req, res, next) {
  if (!req.user) return res.status(403).end();
  next();
}

// The key of the settings lets a program in; a session a visitor.
function readUser(req, res, next) {
  if (req.header("X-API-Key") === settings.apiKey) {
    req.user = { id: 1 };
  } else if (req.session?.userId) {
    req.user = { id: req.session.userId };
  }
  next();
}

const role = (name) => (req, res, next) => {
  if (!req.user || req.user.role !== name) {
    return res.status(403).json({ need: name });
  }
  next();
};

function asyncRun(fn) {
  return function run(...args) {
    const result = fn(...args);
    const next = args[args.length - 1];
    return Promise.resolve(result).catch(next);
  };
}

module.exports = { asyncRun, requireLogin, optionalLogin, throwing, passing, verified, needsUser, readUser, role };
