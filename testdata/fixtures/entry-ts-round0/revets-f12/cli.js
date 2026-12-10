import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runN() {
  console.log("ran runN");
}
function runM() {
  console.log("ran runM");
}
const nodesc = { command: "nodesc", handler: runN };
const mixed = { command: "mixed", describe: "shown", desc: false, handler: runM };
yargs(hideBin(process.argv)).command(nodesc).command(mixed).parse();
