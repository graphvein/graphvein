const { program } = require("commander");
function runRun() {
  console.log("ran runRun");
}
program.command("run").action(runRun);
program.parse();
