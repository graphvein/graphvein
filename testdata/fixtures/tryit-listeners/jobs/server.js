const express = require("express");
const settings = require("./settings");
const app = express();

app.get("/jobs", (req, res) => res.json([]));

app.listen(settings.port());
