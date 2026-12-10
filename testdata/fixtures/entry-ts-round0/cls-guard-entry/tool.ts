const { program } = require("commander");
function runMain() {
  console.log("ran runMain");
}
function runNoParent() {
  console.log("ran runNoParent");
}
// A CommonJS TypeScript file run by tsx and by ts-node.
if (require.main === module) program.command("main").action(runMain);
if (!module.parent) program.command("noparent").action(runNoParent);
program.parse();
