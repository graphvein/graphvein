const express = require("express");
const fs = require("fs");
const path = require("path");

const app = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
for (const m of process.env.MODULES.split(",")) app.use("/m", require(m));
app.listen(3000);
