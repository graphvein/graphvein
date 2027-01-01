const express = require("express"); const app = express(); app.get("/cli", (q, s) => s.json({})); app.listen(3); module.exports = app;
