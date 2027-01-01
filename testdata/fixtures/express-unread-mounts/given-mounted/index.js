const express = require("express");

const metrics = express();
metrics.listen(9100);
const app = express();
app.delete("/db", (req, res) => res.status(204).end());
const { start } = require("./start");
start(app, metrics);
