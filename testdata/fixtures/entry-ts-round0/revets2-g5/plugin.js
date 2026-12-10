import { program } from "commander";
function h2() {
  console.log("ran h2");
}
program.command("a").action(h2);
