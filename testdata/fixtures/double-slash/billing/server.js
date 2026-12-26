const express = require("express");

const app = express();
const api = express.Router();
api.post("/refunds", (req, res) => res.json({}));
app.use("/api", api);
app.post("/charge", (req, res) => res.json({}));
app.get("/:tenant/plans", (req, res) => res.json([]));
app.listen(8080);
