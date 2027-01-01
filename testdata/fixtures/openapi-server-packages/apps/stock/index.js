const express = require("express");
const app = express();
app.get("/t212p/stock/health", (req, res) => res.send("ok"));
app.listen(3001);
