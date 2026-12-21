const express = require("express");
const { reply } = require("./reply");
const { makeAsync } = require("./routes/async-decl");
const { makeSync } = require("./routes/sync");
const { makeCond, makeEarly } = require("./routes/cond");

const app = express();
app.get("/health", reply("health"));

const start = async () => {
  // F1: a module object required inside the start function; an async
  // arrow factory exported in an object literal, awaited at the mount
  // (LibreChat's files router).
  const routes = require("./routes");
  app.use("/f1", await routes.files.initialize());

  // F2: an async function declaration, awaited into a const first.
  const f2 = await makeAsync();
  app.use("/f2", f2);

  // F3: a factory that is not async, awaited.
  app.use("/f3", await makeSync("f3"));

  // F4, F5, F6: registrations in the body under an `if`, in a callback,
  // after an early return.
  app.use("/f4", makeCond(true));
  app.use("/f6", makeEarly(true));

  // F7: a registration outside the body on one call's router.
  const f7 = makeSync("f7");
  f7.get("/extra", reply("f7-extra"));
  app.use("/f7", f7);

  // F8: one factory mounted twice, each call its own router.
  app.use("/f8a", makeSync("f8a"));
  app.use("/f8b", makeSync("f8b"));
};

const ready = start();

module.exports = { app, ready };
