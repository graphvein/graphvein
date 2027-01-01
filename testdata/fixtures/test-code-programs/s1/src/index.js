const express = require("express");
const app = express();
app.get("/x", (req, res) => res.json([1]));
app.listen(3000);
module.exports = app;
