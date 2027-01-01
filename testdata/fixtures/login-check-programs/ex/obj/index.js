const express = require("express"); const app = express(); app.get("/obj", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/obj-m", (q, s) => s.json({})); m.listen(9100);
const servers = { api: app, metrics: m }; Object.values(servers).forEach((x) => x.listen(1));
