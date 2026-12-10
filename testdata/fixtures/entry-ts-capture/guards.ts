// Process-entry guards (toolchain rows GTS-43, GTS-47..GTS-49): each
// branch is marked with the form its condition matches, its polarity, or
// "read" for a condition outside the closed list.
import { Command } from "commander";
import { fileURLToPath, pathToFileURL } from "node:url";
import { realpathSync } from "node:fs";
declare const require: { main: unknown };
declare const module: { parent: unknown };
const program = new Command();
if (require.main === module) program.command("a");
if (module !== require.main) {
  program.command("b");
} else {
  program.command("c");
}
if (!module.parent) program.command("d");
module.parent || program.command("e");
import.meta.main && program.command("f");
const g = import.meta.url === pathToFileURL(process.argv[1]).href ? program.command("g") : program.command("h");
if (fileURLToPath(import.meta.url) === realpathSync(process.argv[1])) program.command("i");
if (import.meta.url !== `file://${process.argv[1]}`) program.command("j");
if (require.main === module && process.env.X) {
  program.command("k");
} else {
  program.command("l");
}
const isMain = require.main === module;
if (isMain) program.command("m");
if (require.main === module || process.env.Y) program.command("n");
if (process.argv[1].endsWith("cli.js")) program.command("o");
if (process.env.Z) program.command("p");
program.parse();
