import yargs from "yargs";
import { hideBin } from "yargs/helpers";
import { builder } from "./builder.js";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
yargs(hideBin(process.argv))
  .command("a", "a", builder, runA)
  .command("b", "b", builder, runB)
  .parse();
