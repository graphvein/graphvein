import { defineConfig } from "vitest/config";
export default defineConfig({ test: { include: ["packages/*/src/**/*.ts"], typecheck: { include: ["packages/**/*.api.ts"] }, coverage: { include: ["src/**/*.server.ts"] }, benchmark: { include: ["src/**/*.server.ts"] }, projects: [{ test: { include: ["**/*.server.ts"] } }] } });
