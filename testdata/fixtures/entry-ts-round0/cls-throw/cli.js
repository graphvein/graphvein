import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
program.command("a").action(runA);
function check() {
  if (process.env.FIXCLI_BOOM) throw new Error("boom at startup");
}
check();
program.parse();
