#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runShip() {
  console.log("ran runShip");
}
yargs(hideBin(process.argv)).command("ship", "ship", {}, runShip).parse();
