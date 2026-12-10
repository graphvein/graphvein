import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runC() {
  console.log("ran runC");
}
const serve = { command: "serve", aliases: "$0", describe: "serve", handler: runC };
yargs(hideBin(process.argv)).command(serve).parse();
