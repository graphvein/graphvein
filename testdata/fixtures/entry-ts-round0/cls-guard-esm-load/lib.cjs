const { program } = require("commander");
function runMain() {
  console.log("ran runMain");
}
function runParent() {
  console.log("ran runParent");
}
function runNoParent() {
  console.log("ran runNoParent");
}
// Loaded by an ES module import: require.main is undefined and so is
// module.parent, although this module is not the entry.
if (require.main === module) program.command("main").action(runMain);
if (module.parent) program.command("parent").action(runParent);
if (!module.parent) program.command("noparent").action(runNoParent);
