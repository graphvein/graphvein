import { program } from "commander";
import { pathToFileURL } from "node:url";
function runBundled() {
  console.log("ran runBundled");
}
// The bundle tsup writes inlines this module into dist/cli.js, the
// process's entry: import.meta.url is the bundle's URL, so the guard
// holds there.
if (import.meta.url === pathToFileURL(process.argv[1]).href) program.command("bundled").action(runBundled);
