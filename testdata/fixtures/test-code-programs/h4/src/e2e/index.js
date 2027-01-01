const express = require("express");
const router = express.Router();
router.get("/k", (req, res) => res.json([1]));
module.exports = router;
