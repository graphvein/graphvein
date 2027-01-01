const express = require("express");
const fs = require("fs");
const path = require("path");

const app = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
fs.readdirSync(path.join(__dirname, "mods")).forEach((x) => app.use("/" + path.parse(x).name, require("./mods/" + x)));
app.listen(3000);
