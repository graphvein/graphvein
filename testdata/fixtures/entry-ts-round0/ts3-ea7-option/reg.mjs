export function runA() {
  console.log("ran runA");
}

export function addA(program) {
  program.command("a").action(runA);
}
