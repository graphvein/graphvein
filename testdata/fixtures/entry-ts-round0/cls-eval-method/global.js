import { Command } from "commander";
function runA() {
  console.log("ran runA");
}
const program = new Command();
program.command("a").action(runA);
globalThis.eval("1 + 1");
program.parse();
