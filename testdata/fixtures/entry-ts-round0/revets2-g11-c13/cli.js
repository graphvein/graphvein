import { program, Command } from "commander";
function ha() {
  console.log("ran ha");
}
function hb() {
  console.log("ran hb");
}
program.command("a", {
  get hidden() {
    return true;
  },
}).action(ha);
program.command("b", { __proto__: { hidden: true, isDefault: true } }).action(hb);
program.command("c").action(ha);
program.parse();
