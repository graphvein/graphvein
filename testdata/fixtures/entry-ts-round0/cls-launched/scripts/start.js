#!/usr/bin/env node
import { execSync } from "node:child_process";
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runStart() {
  console.log("ran runStart");
}
if (process.env.FIXRUN_CHILD) execSync("node scripts/child.js", { stdio: "inherit" });
yargs(hideBin(process.argv)).command("start", "start", {}, runStart).parse();
