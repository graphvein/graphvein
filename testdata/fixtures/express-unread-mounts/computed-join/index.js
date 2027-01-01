const express = require("express");
const fs = require("fs");
const path = require("path");

const app = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
for (const n of ["admin"]) app.use("/f", require(path.join(__dirname, "feat", n)));
app.listen(3000);
