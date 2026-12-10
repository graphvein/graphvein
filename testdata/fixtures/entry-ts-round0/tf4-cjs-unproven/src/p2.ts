import { program } from "./inst";
import "./late";
program.command("a").action(function runA() {
  console.log("ran runA");
});
program.parse();
