// MA-1: the registration reads app/package.json (base: this directory).
const path = require("path"); // RQ-4 (built-in); binds path (RQ-5)
const early = require("~/early"); // before the registration: alias_unread
require("module-alias")({ base: path.resolve(__dirname) }); // MA-1; RQ-4 (declared package)
const balance = require("~/controllers/balance"); // MA-3: app/controllers/balance.js

function start() {
  balance.balanceController(); // RQ-5: edge to balanceController
  early(); // no edge (the require is refused)
}

module.exports = { start };
