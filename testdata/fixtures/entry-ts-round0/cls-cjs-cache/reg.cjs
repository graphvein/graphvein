const { program } = require("commander");
function runR() {
  console.log("ran runR");
}
program.command("r").action(runR);
