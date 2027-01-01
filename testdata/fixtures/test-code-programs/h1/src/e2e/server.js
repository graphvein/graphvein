const express = require("express");
const app = express();
app.get("/keys", (req, res) => res.json([1]));
app.listen(3000);
module.exports = app;
