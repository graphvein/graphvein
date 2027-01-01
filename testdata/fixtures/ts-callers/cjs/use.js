const { Named } = require("./named");
const named = require("./named");
const Value = require("./value");
const Expression = require("./expression");

function use() {
  new Named(); // NX-2 through a require
  new named.Listed();
  new Value();
  new Expression();
}
module.exports = use;
