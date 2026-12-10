import { Command } from "commander";
const program = new Command("same");
program.command("a").action(function runA() {
  console.log("ran runA");
});
program.parse();
