#!/usr/bin/env node
import { Command } from "commander";
import { helper, load, log, report } from "./chain-helpers";

const program = new Command();

// Each action belongs to the command whose part of the chain it stands in.
program
  .command("a")
  .action(() => {
    helper(); // command a
  })
  .command("b")
  .action(() => {
    load(); // command a b
  });

const second = new Command();
second
  .name("w3")
  .action(() => {
    report(); // the program's own action: the file
  })
  .command("d")
  .action(() => {
    helper(); // command d
  });

const third = new Command();
third
  .command("c")
  .description("one command")
  .option("--n <n>", "a number", (v) => {
    load(); // a parser of an option: the file
    return Number(v);
  })
  .action(() => {
    log(); // command c
  });

program.parse();
second.parse();
third.parse();
