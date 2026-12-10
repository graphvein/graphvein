#!/usr/bin/env node
import { program } from "./prog";
import "@app/reg";
program.command("a").action(() => console.log("ran a"));
program.parse();
