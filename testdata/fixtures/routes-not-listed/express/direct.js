// UR-6: a route that is listed.
const express = require("express");

const app = express();
app.get("/direct", (req, res) => res.end());
app.listen(3000);
