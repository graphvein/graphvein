import { readFileSync, writeFileSync } from "node:fs";
import { build } from "esbuild";

await build({
  entryPoints: ["src/cli.ts"],
  bundle: true,
  platform: "node",
  format: "esm",
  outfile: "dist/cli.js",
  external: ["commander"],
});
// A step that changes what the output runs: the command is renamed.
const out = readFileSync("dist/cli.js", "utf8");
writeFileSync("dist/cli.js", out.replace('command("a")', 'command("b")'));
