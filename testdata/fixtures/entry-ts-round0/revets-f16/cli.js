import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
if (process.env.FIXCLI_LEGACY) {
  program.command("sync").action(runB);
} else {
  program.command("sync").action(runA);
}
program.parse();
