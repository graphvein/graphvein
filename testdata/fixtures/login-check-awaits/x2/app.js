const express = require("express");
const app = express();
app.get("/one", (req, res) => { res.json([1]); });
app.listen(3000);
