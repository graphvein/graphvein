const express = require("express");

const router = express.Router();
router.get("/x", (req, res) => res.send("a1"));

module.exports = router;
