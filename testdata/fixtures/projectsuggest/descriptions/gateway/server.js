const express = require("express");
const app = express();
app.get("/t212s/customers", (req, res) => res.json([]));
app.get("/t212s/cards", (req, res) => res.json([]));
app.get("/t212s/tags", (req, res) => res.json([]));
app.listen(3000);
