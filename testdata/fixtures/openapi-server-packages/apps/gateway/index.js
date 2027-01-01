const express = require("express");
const app = express();
app.get("/t212p/stock/items", (req, res) => res.redirect("http://stock:3001/"));
app.listen(3002);
