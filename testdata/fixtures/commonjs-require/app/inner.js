function load() {
  const util = require("./util"); // inside a function: require_call
  return util.helper(); // no edge
}

const pick = process.env.X ? require("./util") : null; // conditional: require_call

module.exports = { load, pick };
