const express = require("express"); const app = express(); app.get("/init", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/init-m", (q, s) => s.json({})); m.listen(9100);
const db = require("./db"); db.init(app, m); app.listen(1);
