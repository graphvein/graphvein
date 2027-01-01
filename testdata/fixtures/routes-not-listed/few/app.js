// UR-7: an app, and no route that Graphvein lists.
const express = require("express");
const register = require("./register");

const app = express();
register(app);
app.listen(3000);
