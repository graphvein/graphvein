const express = require("express");

const router = express.Router();
router.get("/z", (req, res) => res.send("m2"));

module.exports = router;
module.exports.use = function use() {};
