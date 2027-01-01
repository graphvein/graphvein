const express = require("express"); const app = express(); app.get("/ws", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/ws-m", (q, s) => s.json({})); m.listen(9100);
require("express-ws")(app); app.listen(1);
