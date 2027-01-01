const express = require("express"); const app = express(); const { k } = require("./keys"); app.get("/keys", (q, s) => s.json(k)); app.listen(2);
