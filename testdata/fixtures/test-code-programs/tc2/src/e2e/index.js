const express = require("express"); const app = express(); app.get("/e2e-lib", (q, s) => s.json({})); app.listen(1); module.exports = app;
