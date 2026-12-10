import { Command } from "commander";
import { mark } from "./mark";
mark("early");
import { addCommands } from "./reg";

const program = new Command("c");
addCommands(program);
program.parse();
