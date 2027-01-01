const express = require("express");
const { reply } = require("../reply");

// R1: an async factory; its call is a promise.
async function makePromise() {
  const router = express.Router();
  router.get("/r1", reply("r1"));
  return router;
}

// R2: a generator; its call is a generator object.
function* makeGenerator() {
  const router = express.Router();
  router.get("/r2", reply("r2"));
  return router;
}

// R3: an async generator, awaited: still a generator object.
async function* makeAsyncGenerator() {
  const router = express.Router();
  router.get("/r3", reply("r3"));
  return router;
}

// R4: no return at the end of the body.
function makeMaybe(ok) {
  const router = express.Router();
  router.get("/r4", reply("r4"));
  if (ok) {
    return router;
  }
}

// R5: two different routers returned.
function makeEither(first) {
  const a = express.Router();
  const b = express.Router();
  a.get("/r5a", reply("r5a"));
  b.get("/r5b", reply("r5b"));
  if (first) {
    return a;
  }
  return b;
}

// R6: a router whose get is replaced: routes do not go where Express puts them.
function makePrefixed() {
  const router = express.Router();
  const get = router.get.bind(router);
  router.get = (path, handler) => get("/v1" + path, handler);
  router.get("/r6", reply("r6"));
  return router;
}

module.exports = { makePromise, makeGenerator, makeAsyncGenerator, makeMaybe, makeEither, makePrefixed };
