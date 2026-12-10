import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runL() {
  console.log("ran runL");
}
program.command("a").action(runA);
setTimeout(() => program.command("late1").action(runL), 0);
Promise.resolve().then(() => program.command("late2").action(runL));
queueMicrotask(() => program.command("late3").action(runL));
process.nextTick(() => program.command("late4").action(runL));
async function reg() {
  await null;
  program.command("late5").action(runL);
}
reg();
program.parse();
