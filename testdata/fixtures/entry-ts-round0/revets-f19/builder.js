export function runD() {
  console.log("ran runD");
}
export function runS() {
  console.log("ran runS");
}
export function builder(y) {
  return y.command("$0", "default", () => {}, runD).command("status", "status", () => {}, runS);
}
