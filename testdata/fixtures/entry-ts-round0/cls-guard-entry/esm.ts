import { program } from "commander";
function runNoParent() {
  console.log("ran runNoParent");
}
// ESM syntax run by babel-node, which compiles it to CommonJS by the
// repository's Babel configuration (not read: the branch may run).
if (!module.parent) {
  program.command("noparent").action(runNoParent);
}
program.parse();
