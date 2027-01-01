const express = require("express"); const fs = require("fs"); const path = require("path"); const app = express();
app.use((req, res, next) => { if (!req.headers.authorization) return res.status(401).end(); next(); });
fs.readdirSync(path.join(__dirname, "mods")).forEach((x) => app.use("/" + path.parse(x).name, require("./mods/" + x)));
for (const n of ["admin"]) app.use("/f", require(`./feat/${n}`));
app.get("/top", (req, res) => { res.json({}); });
app.listen(process.env.PORT || 3998);
