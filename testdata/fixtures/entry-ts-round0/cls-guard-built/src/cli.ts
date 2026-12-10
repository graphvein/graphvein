import { program } from "commander";
import "./lib";
function runRun() {
  console.log("ran runRun");
}
program.command("run").action(runRun);
program.parse();
