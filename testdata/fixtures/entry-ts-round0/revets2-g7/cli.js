import { program, Command } from "commander";
import * as ns from "./cmds.js";
function h2() {
  console.log("ran h2");
}
ns.a.action(h2);
program.parse();
