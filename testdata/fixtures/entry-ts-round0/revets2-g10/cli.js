import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
process.argv = [process.argv[0], process.argv[1], "a"];
program.parse();
