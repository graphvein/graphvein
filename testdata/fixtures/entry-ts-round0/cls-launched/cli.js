#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runMain() {
  console.log("ran runMain");
}
yargs(hideBin(process.argv)).command("main", "main", {}, runMain).parse();
