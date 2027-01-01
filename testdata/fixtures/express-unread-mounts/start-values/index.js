const express = require("express");

const metrics = express();
metrics.listen(9100);
const app = express();
app.delete("/db", (req, res) => res.status(204).end());
const servers = { api: app };
Object.values(servers).forEach((s) => s.listen(3000));
