import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
const c = { command: "c", describe: "c", handler: h1 };
Object.assign(c, { handler: h2 });
yargs(hideBin(process.argv)).command(c).parse();
