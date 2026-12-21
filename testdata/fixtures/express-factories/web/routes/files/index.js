const express = require("express");
const { reply } = require("../../reply");
const speech = require("./speech");

const settle = () => Promise.resolve("ready");

const initialize = async () => {
  const router = express.Router();
  await settle();
  router.post("/images", reply("f1-images"));
  router.post("/images/avatar", reply("f1-avatar"));
  router.use("/speech", speech);
  return router;
};

module.exports = { initialize };
