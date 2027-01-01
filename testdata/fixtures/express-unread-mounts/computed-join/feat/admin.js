const express = require("express");

const app = express();
app.delete("/db", (req, res) => res.status(204).end());
module.exports = app;
