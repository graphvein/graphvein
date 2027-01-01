const express = require("express"); const app = express(); app.get("/spdy", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/spdy-m", (q, s) => s.json({})); m.listen(9100);
require("spdy").createServer({}, app).listen(1);
