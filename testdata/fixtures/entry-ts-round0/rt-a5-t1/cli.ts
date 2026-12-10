import yargs from "yargs";
import { hideBin } from "yargs/helpers";
import { y } from "./inst";
y.command("x", "x", {}, () => console.log("ran x-body"));
import "./late";
y.parse();
