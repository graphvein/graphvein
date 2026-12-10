const { program } = require("commander");
function runPre() {
  console.log("ran runPre");
}
function runOrphan() {
  console.log("ran runOrphan");
}
// Preloaded with -r: module.parent is set and require.main is undefined;
// preloaded with --import: module.parent is undefined.
if (!module.parent) program.command("orphan").action(runOrphan);
if (require.main === module) {
  program.command("pre").action(runPre);
  program.parse();
}
