import yargs from "yargs";
import { hideBin } from "yargs/helpers";
function h2() {
  console.log("ran h2");
}
const a = {
  command: "a",
  describe: "a",
  get handler() {
    return h2;
  },
};
const base = { handler: h2 };
const b = { command: "b", describe: "b", __proto__: base };
yargs(hideBin(process.argv)).command(a).command(b).parse();
