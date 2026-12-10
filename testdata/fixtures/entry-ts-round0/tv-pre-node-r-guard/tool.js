const { Command } = require("commander");
function build() {
  const program = new Command("t");
  program.command("a").action(() => console.log("ran a"));
  program.command("b").action(() => console.log("ran b"));
  return program;
}
module.exports = { build };
if (require.main === module) {
  build().parse();
}
