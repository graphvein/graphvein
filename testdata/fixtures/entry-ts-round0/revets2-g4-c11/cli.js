import { program, Command } from "commander";
import { patch } from "./plugins.js";
function h1() {
  console.log("ran h1");
}
program.command("a").action(h1);
patch(program);
program.parse();
