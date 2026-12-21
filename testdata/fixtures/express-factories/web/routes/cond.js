const express = require("express");
const { reply } = require("../reply");

function makeCond(admin) {
  const router = express.Router();
  router.get("/always", reply("f4-always"));
  if (admin) {
    router.get("/admin", reply("f4-admin"));
  }
  ["one"].forEach((name) => {
    router.get("/" + name, reply("f5-" + name));
    router.get("/each", reply("f5-each"));
  });
  return router;
}

function makeEarly(full) {
  const router = express.Router();
  router.get("/before", reply("f6-before"));
  if (!full) {
    return router;
  }
  router.get("/after", reply("f6-after"));
  return router;
}

module.exports = { makeCond, makeEarly };
