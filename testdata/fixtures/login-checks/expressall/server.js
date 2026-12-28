const express = require("express");
const serverless = require("serverless-http");
const { getClientIp } = require("request-ip");
const { verify, audit, attach } = require("company-auth");

const app = express();

class HttpError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

async function requireUser(req) {
  if (!req.headers.authorization) {
    throw new HttpError(401, "login");
  }
  return { id: 1 };
}

function requireAuth(req, res, next) {
  if (!req.headers.authorization) {
    return res.status(401).end();
  }
  next();
}

function serve({ app }) {
  return serverless(app);
}

function addLogin(router) {
  router.use(requireAuth);
}

function note(req, res, next) {
  next();
}

// Errors that a promise's own functions catch.
app.get("/none/catch", async (req, res) => {
  const user = await requireUser(req).catch(() => null);
  res.json({ user });
});
app.get("/none/then", (req, res) => {
  requireUser(req).then(
    (user) => res.json({ user }),
    () => res.json({ user: null }),
  );
});
app.get("/seen/catch", (req, res) => {
  requireUser(req)
    .then((user) => res.json({ user }))
    .catch((err) => res.status(401).end());
});
app.get("/seen/catch-next", (req, res, next) => {
  requireUser(req).then((user) => res.json({ user })).catch(next);
});
app.get("/unknown/catch", async (req, res) => {
  const user = await requireUser(req).catch(audit);
  res.json({ user });
});

// Code that is not read and gets the login alone.
app.get("/unknown/verify", async (req, res) => {
  await verify(req.headers.authorization);
  res.json({});
});
app.get("/none/logged", (req, res) => {
  console.log(req.headers.authorization);
  res.json({});
});

// A parameter's own function runs before the route.
app.param("team", (req, res, next, team) => {
  if (!req.headers.authorization) {
    return res.sendStatus(401);
  }
  next();
});
app.get("/seen/param/:team", (req, res) => res.json({}));

// The routers below share the path of the one that asks for a login.
const guarded = express.Router();
guarded.use(requireAuth);
guarded.get("/list", (req, res) => res.json([]));
app.use("/seen/shared", guarded);

const beside = express.Router();
beside.get("/beside", (req, res) => res.json([]));
app.use("/seen/shared", beside);

const quiet = express.Router();
quiet.use(note);
app.use("/none/shared", quiet);
app.get("/none/shared/x", (req, res) => res.json([]));

// What a function that is given a router does with it.
const served = express.Router();
served.get("/served", (req, res) => res.json([]));
app.use("/none/given", served);
exports.handler = serve({ app: served });
app.get("/none/given/x", (req, res) => res.json([]));
const changed = express.Router();
app.use("/seen/added", changed);
addLogin(changed);
app.get("/seen/added/x", (req, res) => res.json([]));

const third = express.Router();
app.use("/unknown/given", third);
attach(third);
app.get("/unknown/given/x", (req, res) => res.json([]));

app.get("/none/word/:name", (req, res) => res.json({}));
app.get("/none/word/first", (req, res) => res.json({}));

app.all("/seen/below/*", requireAuth);
app.get("/seen/below/x", (req, res) => res.json({}));
app.get("/seen/:part/x", requireAuth, (req, res) => res.json({}));
app.get("/unknown/:kind/list", requireAuth);
app.get("/unknown/part/:what", (req, res) => res.json({}));

// A package gets the request, and its error is caught: it refuses nothing.
function attachIp(req, res, next) {
  try {
    Object.defineProperty(req, "ip", { value: getClientIp(req) ?? "" });
  } catch (err) {
    console.error(err);
  } finally {
    next();
  }
}

function plainIp(req, res, next) {
  Object.defineProperty(req, "ip", { value: getClientIp(req) });
  next();
}

function refusedIp(req, res, next) {
  try {
    getClientIp(req);
  } catch (err) {
    return res.status(401).end();
  }
  next();
}

app.get("/none/caught-ip", attachIp, (req, res) => res.json({}));
app.get("/unknown/plain-ip", plainIp, (req, res) => res.json({}));
app.get("/unknown/refused-ip", refusedIp, (req, res) => res.json({}));

app.get("/none/before-all", (req, res) => res.json({}));
app.all("*", requireAuth); // "/seen/", every later path
app.get("/seen/after-all", (req, res) => res.json({}));

const api = express.Router();
api.get("/seen/router", (req, res) => res.json({}));
app.use("/api", api);

app.listen(3000);
