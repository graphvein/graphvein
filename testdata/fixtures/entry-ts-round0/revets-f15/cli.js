import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runA() {
  console.log("ran runA");
}
yargs(hideBin(process.argv))
  .command("obj", "an object builder", { builder: (y) => y, handler: runA })
  .parse();
