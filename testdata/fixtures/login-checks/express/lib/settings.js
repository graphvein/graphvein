const fs = require("fs");

module.exports = JSON.parse(fs.readFileSync("settings.json", "utf8"));
