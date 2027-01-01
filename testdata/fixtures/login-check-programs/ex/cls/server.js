const express = require("express");
class Server { constructor() { this.app = express(); this.app.get("/cls", (q, s) => s.json({})); } start() { this.app.listen(1); } }
new Server().start();
