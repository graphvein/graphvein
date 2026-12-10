// The factory call through the singleton export makes a new instance and
// binds the export's methods to it.
import yargs from "yargs";
function runA() {
  console.log("ran runA");
}
function runC() {
  console.log("ran runC");
}
yargs.command("a", "on the first instance", {}, runA);
yargs(process.argv.slice(2));
yargs.command("c", "on the second instance", {}, runC);
yargs.parse();
