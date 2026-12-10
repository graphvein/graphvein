import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
const y = yargs(hideBin(process.argv)).command("a", "a", () => {}, h1);
const argv = y.argv;
y.command("late", "late", () => {}, h2);
