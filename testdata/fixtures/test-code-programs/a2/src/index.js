const express = require("express");
const fs = require("fs");
const app = express();
for (const f of fs.readdirSync(__dirname + "/routes")) app.use(require("./routes/" + f));
app.listen(3000);
