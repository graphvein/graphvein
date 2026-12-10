import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
program.command("a").action(h1);
program.command("b").action(h1);
program.commands.forEach((c) => {
  c.action(h2);
  c.alias(c.name() + "x");
});
program.parse();
