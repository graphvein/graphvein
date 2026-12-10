import { defineConfig } from "tsup";

// A tsup configuration file is captured in full (gate build): the build
// output row GTS-46 reads its object literal keys.
export default defineConfig({
  entry: { cli: "src/cli.ts" },
  format: ["esm"],
  outDir: "dist",
  banner: ({ format }) => (format === "esm" ? {} : {}),
  esbuildOptions(options) {
    options.bundle = true;
  },
});
