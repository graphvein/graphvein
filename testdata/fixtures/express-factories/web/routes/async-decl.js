const express = require("express");
const { reply } = require("../reply");

async function makeAsync() {
  const router = express.Router();
  router.get("/items/:id", reply("f2-item"));
  return router;
}

module.exports = { makeAsync };
