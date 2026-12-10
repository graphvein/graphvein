import { program, Command } from "commander";
function runBase() {
  console.log("ran runBase");
}
function runAdmin() {
  console.log("ran runAdmin");
}
program.command("base").action(runBase);
function main() {
  if (!process.env.FIXCLI_ADMIN) {
    program.parse();
    return;
  }
  program.command("admin").action(runAdmin);
  program.parse();
}
main();
