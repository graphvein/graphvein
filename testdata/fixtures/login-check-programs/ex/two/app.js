const express = require("express"); const app = express(); app.get("/two", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/two-m", (q, s) => s.json({})); m.listen(9100);
module.exports = app;
