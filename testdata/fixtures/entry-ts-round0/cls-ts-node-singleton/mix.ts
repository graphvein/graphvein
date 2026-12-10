// Two scripts run this file: ts-node (CommonJS) and node (an ES module,
// whose default export is the factory without singleton methods).
import yargs from "yargs";
function runA() {
  console.log("ran runA");
}
yargs.command("a", "the a command", {}, runA);
yargs.parse();
