const { size } = require("./keys");
const express = require("express");
const app = express();
app.get("/keys", (req, res) => res.json([size]));
app.listen(3001);
module.exports = app;
