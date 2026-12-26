#!/usr/bin/env node
import { Command } from "commander";

const remove = new Command("rm");
remove.action(() => {});

const program = new Command("shop");
program.addCommand(remove);
program.addCommand(new Command("add").action(() => {}));
program.parse();
