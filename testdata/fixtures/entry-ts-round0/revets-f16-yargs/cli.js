import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
const y = yargs(hideBin(process.argv));
if (process.env.FIXYARGS_LEGACY) {
  y.command("sync", "sync", () => {}, runB);
} else {
  y.command("sync", "sync", () => {}, runA);
}
y.parse();
