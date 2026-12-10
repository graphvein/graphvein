const { program } = require("commander");
function runMain() {
  console.log("ran runMain");
}
function runNotMain() {
  console.log("ran runNotMain");
}
function runNoParent() {
  console.log("ran runNoParent");
}
function runParent() {
  console.log("ran runParent");
}
function runArgv() {
  console.log("ran runArgv");
}
function runNotArgv() {
  console.log("ran runNotArgv");
}
// Each branch decides on the process entry: true in the module's own
// program (node lib.js), false in the program of cli.js, which requires it.
if (require.main === module) program.command("main").action(runMain);
if (module !== require.main) program.command("notmain").action(runNotMain);
if (!module.parent) program.command("noparent").action(runNoParent);
if (module.parent) program.command("parent").action(runParent);
if (process.argv[1] === __filename) {
  program.command("argv").action(runArgv);
} else {
  program.command("notargv").action(runNotArgv);
}
require.main === module && program.parse();
