// Run by tsx: its module format and default-import interop are not read
// (the standing reading: an ES module, whose default export is the
// factory), so the singleton form is not claimed.
import yargs from "yargs";
function runA() {
  console.log("ran runA");
}
yargs.command("a", "the a command", {}, runA);
yargs.parse();
