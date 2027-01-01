const express = require("express");
const app = express();
const port = process.env.PORT || 4100;

app.get("/users", (req, res) => res.json([]));

app.listen(port, () => console.log("ready"));
