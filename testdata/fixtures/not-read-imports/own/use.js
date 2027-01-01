// FN-I2: `cron` is a package of this repository, `~jobs` a path alias and
// `agenda` is declared by no manifest.
const cron = require("cron");
const agenda = require("agenda");

module.exports = { cron, agenda };
