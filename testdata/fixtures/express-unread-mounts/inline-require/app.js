const express = require("express");
const app = express();
app.use("/admin", require("./admin")());
app.listen(3000);
