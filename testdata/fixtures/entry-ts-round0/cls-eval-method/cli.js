import { Command } from "commander";
import { cache } from "./cache.js";
function runA() {
  console.log("ran runA");
}
const program = new Command();
program.command("a").action(runA);
program.parse();
cache.touch();
