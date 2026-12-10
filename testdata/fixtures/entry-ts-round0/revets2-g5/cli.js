import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
program.command("a").action(h1);
await import("./plugin.js");
program.parse();
