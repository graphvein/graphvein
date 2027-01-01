const express = require("express"); const app = express(); app.get("/term", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/term-m", (q, s) => s.json({})); m.listen(9100);
const { createTerminus } = require("@godaddy/terminus"); const server = require("http").createServer(app); createTerminus(server); server.listen(1);
