import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runC() {
  console.log("ran runC");
}
yargs(hideBin(process.argv))
  .command("completion", "completion", () => {}, runC)
  .completion()
  .parse();
