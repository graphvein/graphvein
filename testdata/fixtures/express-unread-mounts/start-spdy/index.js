const express = require("express");

const metrics = express();
metrics.listen(9100);
const app = express();
app.delete("/db", (req, res) => res.status(204).end());
const spdy = require("spdy");
spdy.createServer({}, app).listen(3000);
