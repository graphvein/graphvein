const express = require("express"); const fs = require("fs"); const app = express();
app.use((q, s, n) => q.headers.authorization ? n() : s.status(401).end());
fs.readdirSync("./mods").forEach((x) => app.use("/" + x, require("./mods/" + x))); app.listen(1);
