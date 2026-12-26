const express = require("express");

const router = express.Router();
router.get("/y", (req, res) => res.send("m1"));

function handleUpload(req, res) {
  res.send("upload");
}

module.exports = router;
module.exports.handleUpload = handleUpload;
