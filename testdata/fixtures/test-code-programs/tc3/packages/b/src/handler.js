const express = require("express"); const app = express(); app.get("/h", (q, s) => s.json({})); app.listen(1);
