import { Command } from "commander";
import { runA } from "./lib/run";

const program = new Command("c");
program.command("a").action(runA);
program.parse();
