const express = require("express");
const app = express();
app.get("/api", (req, res) => res.json([1]));
app.listen(3000);
module.exports = app;
