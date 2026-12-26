// MA-2: register without a base in a package outside any workspace.
require("module-alias/register"); // MA-2; RQ-4 (declared package)
const { hello } = require("~lib/hello"); // MA-3: standalone/lib/hello.js

function main() {
  hello(); // RQ-5: edge to hello
}

module.exports = main;
