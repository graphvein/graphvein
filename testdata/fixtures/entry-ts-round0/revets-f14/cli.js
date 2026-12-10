import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runD() {
  console.log("ran runD");
}
function runE() {
  console.log("ran runE");
}
const one = { command: "one", aliases: "x", describe: "one", handler: runD };
const two = { command: "two", aliases: "x", describe: "two", handler: runE };
yargs(hideBin(process.argv)).command(one).command(two).parse();
