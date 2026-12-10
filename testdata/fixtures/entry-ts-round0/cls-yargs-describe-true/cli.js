import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runA() {
  console.log("ran runA");
}
const m = { command: "a", describe: true, handler: runA };
yargs(hideBin(process.argv)).command(m).parse();
