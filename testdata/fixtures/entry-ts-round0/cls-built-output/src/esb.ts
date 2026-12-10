import { Command } from "commander";
import { runE } from "./handlers.js";
const program = new Command();
program.command("e").action(runE);
program.parse();
