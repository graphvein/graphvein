const fs = require("fs");
module.exports = (app) => fs.readdirSync(__dirname + "/testing").forEach((f) => app.use("/t", require("./testing/" + f)));
