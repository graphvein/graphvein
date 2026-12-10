import { defineConfig } from "tsup";

// The bin bin/tsup.js imports dist/tcli.js, which this build writes from
// src/tcli.ts (an object entry names its output).
export default defineConfig({
  entry: { tcli: "src/tcli.ts" },
  format: ["esm"],
  outDir: "dist",
  platform: "node",
  clean: true,
  sourcemap: false,
  banner: ({ format }) => (format === "esm" ? {} : {}),
  esbuildOptions(options) {
    options.bundle = true;
  },
});
