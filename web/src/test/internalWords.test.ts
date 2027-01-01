// Texts people read name no decision record and no stored code.
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>(["/src/**/*.{ts,tsx}", "!/src/**/*.test.*", "!/src/test/**"], { query: "?raw", import: "default", eager: true });

/** Rules of a contract that stand beside the code and are never shown. */
const INSIDE = /\/(?:cells|rows)\.ts$/;

const withoutComments = (code: string) => code.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|\s)\/\/.*$/gm, "$1");

describe("texts of the pages", () => {
  it("name no decision record and no raw status", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(200);
    const found = Object.entries(sources)
      .filter(([file]) => !INSIDE.test(file))
      .flatMap(([file, code]) => (withoutComments(code).match(/.*(?:\bADR \d{4}\b|\braw status(?! \$)|knowledge gap).*/g) ?? []).map((l) => `${file}: ${l.trim()}`));
    expect(found).toEqual([]);
  });

  it("show no stored code of a diagnostic beside its message", () => {
    const shown = Object.entries(sources).flatMap(([file, code]) => (withoutComments(code).match(/<(?:code|span|td)[^>]*>\{(?:\w+\.)*code\}/g) ?? []).map((l) => `${file}: ${l}`));
    expect(shown).toEqual([]);
  });
});
