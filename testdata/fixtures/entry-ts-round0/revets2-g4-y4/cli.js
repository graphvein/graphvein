import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
const y = yargs(hideBin(process.argv)).command("a", "a", () => {}, h1);
const { command } = y;
command.call(y, "a", "a", () => {}, h2);
y.parse();
