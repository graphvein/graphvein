import { program } from "commander";
function runA() {
  console.log("ran runA");
}
program.command("a").action(runA);
program.parse();
