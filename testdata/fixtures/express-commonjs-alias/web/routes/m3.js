const express = require("express");

const router = express.Router();
router.get("/w", (req, res) => res.send("m3"));

module.exports.helper = function helper() {};
module.exports = router;
