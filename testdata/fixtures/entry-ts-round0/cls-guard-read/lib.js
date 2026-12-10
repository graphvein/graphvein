const { program } = require("commander");
function runIndirect() {
  console.log("ran runIndirect");
}
function runEither() {
  console.log("ran runEither");
}
function isMain() {
  return require.main === module;
}
// Conditions outside the closed list that read the process entry.
const main = require.main === module;
if (main) program.command("indirect").action(runIndirect);
if (isMain() || process.env.FORCE_LIB) program.command("either").action(runEither);
if (isMain()) program.parse();
