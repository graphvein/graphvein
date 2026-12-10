import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
program.option("-v, --verbose", "verbose");
program.option("-v, --version-check", "check");
program.command("a").action(runA);
program.parse();
