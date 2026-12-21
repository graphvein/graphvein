const express = require("express");
const { reply } = require("../../reply");

const router = express.Router();
router.post("/tts", reply("f1-tts"));

module.exports = router;
