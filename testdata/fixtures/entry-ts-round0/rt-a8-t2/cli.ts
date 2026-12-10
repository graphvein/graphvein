import yargs from "yargs";
function runA() {
  console.log("ran a");
}
yargs.command("a", "the a command", {}, runA);
yargs.parse();
