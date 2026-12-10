import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
program.name("c12").summary("summary").showSuggestionAfterError();
program.command("a").action(h1);
program.parse();
