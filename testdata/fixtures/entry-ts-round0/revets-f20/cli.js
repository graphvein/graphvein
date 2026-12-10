import { program, Command } from "commander";
function runX() {
  console.log("ran runX");
}
function runT() {
  console.log("ran runT");
}
function make() {
  return new Command("tool");
}
const g1 = program.command("g1");
const g2 = program.command("g2");
const t1 = make();
t1.command("extra").action(runX);
g1.addCommand(t1);
const t2 = make().action(runT);
g2.addCommand(t2);
program.parse();
