import { Command } from "commander";
const program = new Command("c");
import { addA } from "./reg.mjs";

addA(program);
program.parse();
