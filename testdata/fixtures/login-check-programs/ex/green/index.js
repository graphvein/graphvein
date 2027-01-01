const express = require("express"); const app = express(); app.get("/green", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/green-m", (q, s) => s.json({})); m.listen(9100);
require("greenlock-express").init({}).serve(app);
