// A module-level declaration of require: its calls are not sites.
const require = (name) => name;
const util = require("./util"); // require_call

function f() {
  util.helper(); // no edge
}

module.exports = f;
