// CommonJS output without esModuleInterop: the default import reads a
// `default` property module.exports does not have.
import yargs from "yargs";
function runA() {
  console.log("ran runA");
}
yargs.command("a", "the a command", {}, runA);
yargs.parse();
