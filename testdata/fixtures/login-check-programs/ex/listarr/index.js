const express = require("express"); const app = express(); app.get("/listarr", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/listarr-m", (q, s) => s.json({})); m.listen(9100);
const all = [{ app, port: 1 }]; for (const x of all) x.app.listen(x.port);
