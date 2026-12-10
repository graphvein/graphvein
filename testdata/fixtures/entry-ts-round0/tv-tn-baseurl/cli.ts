import yargs from "yargs";
import { reg } from "src/reg";
reg(yargs);
yargs.command("b", "b", {}, () => console.log("ran b"));
yargs.parse();
