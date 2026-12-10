import { program } from "@commander-js/extra-typings";
import { program as base } from "commander";
function runX() {
  console.log("ran runX");
}
function runY() {
  console.log("ran runY");
}
program.command("x").action(runX);
base.command("y").action(runY);
program.parse();
