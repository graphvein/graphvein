const express = require("express");
const registry = require("./registry");

const users = express.Router();
users.get("/users/:id", (req, res) => res.json({}));

// The registry mounts it: which path it gives is not read.
registry.add("users", users);
