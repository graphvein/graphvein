let w = require("./util"); // RQ-2
var v = require("./util"); // RQ-2
const m = require("./mixed"); // RQ-2
w = {};

function calls() {
  w.helper(); // TSX-19: written after its declaration: no edge
  v.helper(); // TSX-27: edge to util.js helper
  m(); // RQ-5: edge to mixed.js main
  m.side(); // RQ-5: edge to mixed.js side
  m.name(); // no edge
}

module.exports = calls;
