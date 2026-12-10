import "./a.js";
import { y } from "./inst.js";
function runB() {
  console.log("ran runB");
}
y.command("x", "x", () => {}, runB);
