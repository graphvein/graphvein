import { Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
const program = new Command();
program.command("a").action(runA);
if (process.env.MODE === "full") {
  program.command("b").action(runB);
}
program.parse();
