const express = require("express");
const { reply } = require("../reply");

function makeSync(name) {
  const router = express.Router();
  router.get("/ping", reply(name + "-ping"));
  return router;
}

module.exports = { makeSync };
