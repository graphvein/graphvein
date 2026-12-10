// Run by ts-node as CommonJS with esModuleInterop: the default import is
// module.exports of yargs 17's index.cjs, the singleton.
import yargs from "yargs";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
yargs.command("a", "the a command", {}, runA).command("b", "the b command", {}, runB);
const { argv } = yargs.strict();
console.log(typeof argv);
