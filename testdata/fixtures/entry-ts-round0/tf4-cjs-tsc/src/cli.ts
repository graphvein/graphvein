import { program } from "./inst";
program.command("a").action(function runA() {
  console.log("ran runA");
});
program.parse();
import "./late";
