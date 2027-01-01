const express = require("express"); const app = express(); app.get("/wdyn", (q, s) => s.json({})); module.exports = app;
