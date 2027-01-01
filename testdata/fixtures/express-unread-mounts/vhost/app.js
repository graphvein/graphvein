const express = require("express");
const vhost = require("vhost");
const admin = require("./admin");
const app = express();
app.use("/admin", vhost("admin.example.com", admin()));
app.listen(3000);
