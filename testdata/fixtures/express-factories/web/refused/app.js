const express = require("express");
const refused = require("./factories");

const app = express();

const start = async () => {
  app.use("/r1", refused.makePromise());
  app.use("/r2", refused.makeGenerator());
  app.use("/r3", await refused.makeAsyncGenerator());
  app.use("/r4", refused.makeMaybe(true));
  app.use("/r5", refused.makeEither(true));
  app.use("/r6", refused.makePrefixed());
};

module.exports = { app, start };
