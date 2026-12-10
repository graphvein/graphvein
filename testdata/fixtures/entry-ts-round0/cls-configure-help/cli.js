import { Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
const program = new Command();
program
  .name("cli")
  .configureHelp({
    sortSubcommands: true,
    subcommandTerm: (cmd) => `${cmd.name()} ${cmd.usage()}`,
  })
  .showHelpAfterError(true);
program.configureOutput({
  writeErr: (str) => process.stderr.write(str),
  outputError: (str, write) => {
    program.help();
  },
});
program.command("b").description("b").action(runB);
program.command("a", { hidden: true }).description("a").action(runA);
program.parse();
