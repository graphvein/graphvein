import { mergeConfig } from "vitest/config";
import shared from "./vitest.shared.mts";

function project(name: string, include: string[]) {
  return { test: { name, include, coverage: { include: ["src/**/*.ts"] } } };
}

export default mergeConfig(shared, {
  optimizeDeps: { include: ["src/**/*.lib.ts"] },
  test: {
    projects: [
      // Tests inside production files: the files stay production code.
      { test: { name: "in-source", include: [], includeSource: ["src/**/*.ts"] } },
      { test: { name: "server", include: ["src/**/*.servertest.{ts,tsx}", "!src/old/**"] } },
      // Names more than tests: production code imports one of its files.
      { test: { name: "node", include: ["src/**/*.node.ts"] } },
      // A wide entry: only files that call the runner count by it.
      { test: { name: "types", include: ["src/checks/**/*.ts"] } },
      project("made", ["src/made/*.madetest.ts"]),
    ],
  },
});
