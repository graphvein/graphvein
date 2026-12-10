const { Command } = require("commander");
function runGo() {
  console.log("ran runGo");
}
function parseArgs() {
  const program = new Command().name("restore").option("-q, --quiet");
  program.command("go").action(runGo);
  program.parse(process.argv);
  return program.opts();
}
if (require.main === module) {
  parseArgs();
}
module.exports = { parseArgs };
