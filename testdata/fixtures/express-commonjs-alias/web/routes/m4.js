const express = require("express");

const router = express.Router();
router.get("/v", (req, res) => res.send("m4"));

module.exports = router;
exports.helper = function helper() {};
