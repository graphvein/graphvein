const { findBalance } = require("~/models"); // MA-3: app/models/index.js
const util = require("../util"); // RQ-2: app/util.js

function local() {}

function balanceController() {
  findBalance(); // RQ-5 through the models barrel: edge to models/balance.js findBalance
  util.helper(); // RQ-5: edge to util.js helper
  local(); // TSX-3: edge
}

module.exports = { balanceController };
