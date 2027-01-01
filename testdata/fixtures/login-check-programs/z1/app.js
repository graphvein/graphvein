const express = require("express");
const app = express();
const items = express.Router();
const deep = express.Router();
const need = (req, res, next) => { if (!req.headers.authorization) return res.status(401).end(); next(); };
const needAsync = async (req, res, next) => { check(req); next(); };
async function check(req) { if (!req.headers.authorization) { const e = new Error("x"); e.status = 401; throw e; } }
items.get("/x", (req, res) => { res.json([1]); });
items.use("/deep", deep);
deep.get("/y", (req, res) => { res.json([1]); });
app.use("/open", items);
app.use("/shut", need, items);
app.use("/loose", needAsync, items);
app.use("/deep2", need, deep);
app.listen(3000);
module.exports = app;
