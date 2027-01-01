const express = require("express");
const admin = require("./admin");
const app = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
app.lazyUse = (path, load) => app.use(path, (req, res, next) => load()(req, res, next));
app.lazyUse("/admin", admin);
app.listen(3000);
