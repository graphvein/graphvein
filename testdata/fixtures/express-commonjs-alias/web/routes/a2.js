const express = require("express");

const router = express.Router();
const avatar = express.Router();
router.get("/v1", (req, res) => res.send("v1"));
avatar.post("/upload", (req, res) => res.send("avatar"));

module.exports = { v1: router, avatar };
