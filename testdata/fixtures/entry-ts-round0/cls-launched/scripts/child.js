#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runKid() {
  console.log("ran runKid");
}
yargs(hideBin(process.argv)).command("kid", "kid", {}, runKid).parse();
