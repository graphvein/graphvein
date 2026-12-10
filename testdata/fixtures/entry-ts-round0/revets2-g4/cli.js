import yargs from "yargs";
import { hideBin } from "yargs/helpers";
import { registerPlugins } from "./plugins.js";
function h1() {
  console.log("ran h1");
}
const y = yargs(hideBin(process.argv)).command("a", "a", () => {}, h1);
registerPlugins(y);
y.parse();
