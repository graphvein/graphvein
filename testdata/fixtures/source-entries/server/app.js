const { aliasWith } = require("./lib/steps"); // WS-6
const { Part, parts } = require("./lib/parts"); // WS-6: the folder's index
const { elsewhere } = require("./built/elsewhere"); // written to out/: nothing
const missing = require("./lib/missing"); // nothing

function browse() {
  elsewhere();
  missing();
  parts();
  new Part();
  return aliasWith("members");
}
module.exports = browse;
