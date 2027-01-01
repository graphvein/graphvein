const express = require("express"); const app = express(); app.get("/fnstart", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/fnstart-m", (q, s) => s.json({})); m.listen(9100);
const { start } = require("./start"); start(app);
