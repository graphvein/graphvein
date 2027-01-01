const express = require("express"); const app = express(); app.get("/adm", (req, res) => { res.json({}); }); module.exports = app;
