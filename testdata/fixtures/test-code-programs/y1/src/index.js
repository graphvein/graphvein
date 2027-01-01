const express = require("express");
const app = express();
app.get("/api/feed", (req, res) => { res.json([1]); });
app.listen(3000);
