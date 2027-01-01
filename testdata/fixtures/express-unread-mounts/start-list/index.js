const express = require("express");

const metrics = express();
metrics.listen(9100);
const app = express();
app.delete("/db", (req, res) => res.status(204).end());
const servers = [{ app, port: 3000 }];
for (const s of servers) {
  s.app.listen(s.port);
}
