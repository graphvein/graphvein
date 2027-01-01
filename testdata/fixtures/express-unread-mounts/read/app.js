const express = require("express");
const admin = require("./admin");
const app = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
app.use("/admin", admin());
app.listen(3000);
