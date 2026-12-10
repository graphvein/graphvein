const { Command } = require("commander");

function runA() {
  console.log("ran runA");
}

const program = new Command("c");
program.command("a").action(runA);
program.parse();
