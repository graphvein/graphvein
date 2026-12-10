import { program, Command } from "commander";
function runRoot() {
  console.log("ran runRoot");
}
function runCheck() {
  console.log("ran runCheck");
}
function runLint() {
  console.log("ran runLint");
}
const D = "deploy things";
const t = (s) => s;
program.command("deploy", D).action(runRoot);
program.command("build", `build ${D}`);
program.command("check", t("check things")).action(runCheck);
program.command("lint", "").action(runLint);
program.parse();
