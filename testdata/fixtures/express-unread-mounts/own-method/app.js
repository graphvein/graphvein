const express = require("express");
const admin = require("./admin");
const app = express();
app.lazyUse = (path, load) => app.use(path, (req, res, next) => load()(req, res, next));
app.lazyUse("/admin", admin);
app.listen(3000);
