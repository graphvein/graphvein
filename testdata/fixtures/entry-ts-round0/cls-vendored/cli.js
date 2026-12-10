import { program } from "./vendor/commander.js";
function runH() {
  console.log("ran runH");
}
program.command("hello").action(runH);
program.parse();
