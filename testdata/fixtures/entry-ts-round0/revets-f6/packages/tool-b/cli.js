import { program, Command } from "commander";
function buildB() {
  console.log("ran buildB");
}
function serveB() {
  console.log("ran serveB");
}
program.command("build").action(buildB);
program.command("serve").action(serveB);
program.parse();
