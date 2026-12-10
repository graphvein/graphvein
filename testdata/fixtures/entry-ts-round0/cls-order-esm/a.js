import { y } from "./inst.js";
function runA() {
  console.log("ran runA");
}
y.command("x", "x", () => {}, runA);
