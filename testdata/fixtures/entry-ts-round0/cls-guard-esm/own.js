import { program } from "commander";
import { realpathSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
function runMeta() {
  console.log("ran runMeta");
}
function runUrl() {
  console.log("ran runUrl");
}
function runReal() {
  console.log("ran runReal");
}
function runNotUrl() {
  console.log("ran runNotUrl");
}
// Run by a package script: directly (every guard holds) and through a
// symbolic link (argv[1] is the link's path).
if (import.meta.main) program.command("meta").action(runMeta);
if (import.meta.url === pathToFileURL(process.argv[1]).href) program.command("url").action(runUrl);
if (fileURLToPath(import.meta.url) === realpathSync(process.argv[1])) program.command("real").action(runReal);
if (import.meta.url !== pathToFileURL(process.argv[1]).href) program.command("noturl").action(runNotUrl);
program.parse();
