// A CommonJS script: require("yargs") is the singleton.
const yargs = require("yargs");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
yargs.command("a", "the a command", {}, runA);
yargs.command("b", "the b command", {}, runB).help(false).parse();
