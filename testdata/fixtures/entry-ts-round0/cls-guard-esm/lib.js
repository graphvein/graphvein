import { program } from "commander";
import { fileURLToPath, pathToFileURL } from "node:url";
function runMeta() {
  console.log("ran runMeta");
}
function runNotMeta() {
  console.log("ran runNotMeta");
}
function runUrl() {
  console.log("ran runUrl");
}
function runTmpl() {
  console.log("ran runTmpl");
}
function runPath() {
  console.log("ran runPath");
}
function runNotUrl() {
  console.log("ran runNotUrl");
}
// Imported by cli.js: every guard is false here.
if (import.meta.main) program.command("meta").action(runMeta);
if (!import.meta.main) program.command("notmeta").action(runNotMeta);
if (import.meta.url === pathToFileURL(process.argv[1]).href) program.command("url").action(runUrl);
if (import.meta.url === `file://${process.argv[1]}`) program.command("tmpl").action(runTmpl);
if (fileURLToPath(import.meta.url) === process.argv[1]) program.command("path").action(runPath);
if (pathToFileURL(process.argv[1]).href !== import.meta.url) program.command("noturl").action(runNotUrl);
