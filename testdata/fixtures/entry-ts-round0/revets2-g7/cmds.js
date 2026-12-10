import { program } from "commander";
function h1() {
  console.log("ran h1");
}
export const a = program.command("a").action(h1);
