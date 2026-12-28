const express = require("express");
const helmet = require("helmet");
const { asyncRun, requireLogin, optionalLogin, throwing, passing, verified, needsUser, readUser, role } = require("./lib/auth");
const limits = require("some-limits");
const { cleanEnv, bool } = require("envalid");
const passport = require("passport");

const env = cleanEnv(process.env, { CLOSED: bool() });

const session = require("cookie-session");

const app = express();
app.use(helmet());
if (env.CLOSED) {
  app.use(session({ keys: ["k"] }));
}
app.use(express.json());

app.get("/none/open", (req, res) => {
  res.json({ ok: true });
});
app.get("/none/optional", optionalLogin, list);
app.get("/seen/route", requireLogin, list);
app.get("/seen/wrapped", asyncRun(requireLogin), list);
app.get("/none/wrapped", asyncRun(optionalLogin), list);
app.get("/none/wrapped-handler", asyncRun(list));
app.get("/seen/throws", throwing, list);
app.get("/seen/next-error", passing, list);
app.get("/seen/callback", verified, list);
app.get("/seen/user", needsUser, list);
app.get("/seen/session", readUser, needsUser, list);
app.get("/none/session", readUser, list);
app.get("/seen/role", role("admin"), list);
app.get("/seen/handler", (req, res) => {
  if (!req.headers.authorization) {
    return res.status(401).json({});
  }
  res.json({});
});
app.get("/unknown/configured", (req, res) => {
  if (env.CLOSED && !req.user) {
    return res.redirect("/login");
  }
  res.json({});
});
app.get("/seen/passport", passport.authenticate("jwt", { session: false }), list);
app.get("/unknown/provider", passport.authenticate("google"), list);
app.get("/unknown/library", limits({ max: 3 }), list);
app.post("/unknown/login", (req, res) => {
  if (req.body.password !== "x") {
    return res.status(401).json({});
  }
  res.json({});
});

function list(req, res) {
  res.json([]);
}

app.listen(3000);
