import { y } from "./inst";
y.command("a", "a", {}, function runA() {
  console.log("ran runA");
});
y.parse();
import "./late";
