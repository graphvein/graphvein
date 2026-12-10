import { program, Command } from "commander";
function runW() {
  console.log("ran runW");
}
function runX() {
  console.log("ran runX");
}
function runY() {
  console.log("ran runY");
}
function runZ() {
  console.log("ran runZ");
}
function runD() {
  console.log("ran runD");
}
program.command("w").action(runW);
process.env.FIXCLI_X && program.command("x").action(runX);
const none = null;
none?.command("y").action(runY);
let c = program;
c ??= program.command("z").action(runZ);
function f(p = program.command("d").action(runD)) {
  return p;
}
f(1);
program.parse();
