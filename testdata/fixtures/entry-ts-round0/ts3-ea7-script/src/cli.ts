import { Command } from "commander";

function runA(): void {
  console.log("ran runA");
}

const program = new Command("c");
program.command("a").action(runA);
program.parse();
