const express = require("express"); const cfg = require("./cfg"); const app = express(); const adm = express(); adm.get("/wcfg", (q, s) => s.json({}));
app.use(cfg.prefix, adm); app.listen(1);
