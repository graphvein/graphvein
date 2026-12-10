import { defineConfig } from "tsup";

// define replaces process.env.MODE in the output: the built program is
// not the source as written.
export default defineConfig({
  entry: ["src/cli.ts"],
  format: ["esm"],
  define: { "process.env.MODE": '"full"' },
});
