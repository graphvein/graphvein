#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runFlake() {
  console.log("ran runFlake");
}
yargs(hideBin(process.argv)).command("flake", "flake", {}, runFlake).parse();
