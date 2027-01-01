const express = require("express"); const { reg } = require("./reg"); const app = express(); const adm = express(); adm.get("/wreg", (q, s) => s.json({}));
app.use((q, s, n) => q.headers.authorization ? n() : s.status(401).end()); reg(app, "/adm", adm); app.listen(1);
