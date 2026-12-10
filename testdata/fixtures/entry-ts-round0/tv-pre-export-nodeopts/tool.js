const { Command } = require("commander");
const program = new Command("t");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
