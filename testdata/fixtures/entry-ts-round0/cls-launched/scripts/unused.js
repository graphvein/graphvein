#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runIdle() {
  console.log("ran runIdle");
}
yargs(hideBin(process.argv)).command("idle", "idle", {}, runIdle).parse();
