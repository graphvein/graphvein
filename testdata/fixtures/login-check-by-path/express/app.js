const express = require("express");

const app = express();
const items = express.Router();
items.get("/items/:id", (req, res) => res.json([]));

const requireLogin = (req, res, next) => {
  if (!req.headers.authorization) return res.status(401).end();
  next();
};
app.use("/seen", requireLogin, items);
app.use("/none", items);
app.listen(3000);
