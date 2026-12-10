import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function runServe() {
  console.log("ran runServe");
}
function runStatus() {
  console.log("ran runStatus");
}
export async function parseArguments(rawArgv) {
  const y = yargs(hideBin(rawArgv))
    .command("serve", "serve", () => {}, runServe)
    .command("status", "status", () => {}, runStatus)
    .option("verbose", { type: "boolean" });
  return y.parse();
}
