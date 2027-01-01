const express = require("express"); const app = express(); app.get("/fnstart2", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/fnstart2-m", (q, s) => s.json({})); m.listen(9100);
require("./boot")(app, 3000);
