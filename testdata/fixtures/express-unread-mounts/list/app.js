const express = require("express");
const app = express();
const admin = express();
admin.delete("/db", (req, res) => res.status(204).end());
const mounts = [["/admin", admin]];
for (const [path, target] of mounts) app.use(path, target);
app.listen(3000);
