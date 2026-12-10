import { program } from "./inst";
program.command("b").action(function runB() {
  console.log("ran runB");
});
