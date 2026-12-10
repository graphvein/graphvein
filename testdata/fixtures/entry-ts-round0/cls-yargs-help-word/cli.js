import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runHelp() {
  console.log("ran runHelp");
}
function runS() {
  console.log("ran runS");
}
yargs(hideBin(process.argv))
  .command("help", "a help command", () => {}, runHelp)
  .command(["start", "s"], "start", () => {}, runS)
  .parse();
