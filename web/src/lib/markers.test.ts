// The marker table (T117 A'): its entries, the column order, the legend's
// counts and words, and that every component reads its markers from it.
import { describe, expect, it } from "vitest";

import { countWords, hitText, legendText, markerColumns, markerCounts, MARKER_ORDER, MARKERS, NOT_STATED, type MarkerDef, type MarkerKind } from "@/lib/markers";

// Vite reads the sources as text at test time (no Node file API).
const SOURCES = import.meta.glob<string>(["/src/**/*.ts", "/src/**/*.tsx", "!/src/**/*.test.ts", "!/src/**/*.test.tsx"], { query: "?raw", import: "default", eager: true });

describe("marker table (T117 A')", () => {
  it("gives every entry an icon, plain words, a term, a full text and its lists", () => {
    for (const k of MARKER_ORDER) {
      const d = MARKERS[k];
      expect(typeof d.Icon, k).not.toBe("undefined");
      expect(d.plain.length, k).toBeGreaterThan(0);
      expect(d.term.length, k).toBeGreaterThan(0);
      expect(d.full.length, k).toBeGreaterThan(d.plain.length);
      expect(d.lists.length, k).toBeGreaterThan(0);
    }
  });

  it("uses the warning tone only for inferred information", () => {
    const inferred = MARKER_ORDER.filter((k) => MARKERS[k].tone === "inferred").sort();
    // "declared by you" is inferred: what rests on a declaration holds only
    // if the answer is right (ADR 0108).
    expect(inferred).toEqual(["assumption", "declared", "inferred_link", "may_share", "path_assumed", "refined"]);
    // Conditional is neutral (developer decision 2026-12-13).
    expect(MARKERS.conditional.tone).toBe("neutral");
  });

  it("gives each Help question kind its own chip colour, never amber", () => {
    const help = MARKER_ORDER.filter((k) => k.startsWith("help_"));
    const colours = help.map((k) => {
      const d: MarkerDef = MARKERS[k];
      expect(d.word, k).toBeTruthy();
      expect(d.chip, k).toMatch(/dark:text-/);
      expect(d.chip, k).not.toMatch(/amber|yellow|orange/);
      return /bg-([a-z]+)-50/.exec(d.chip ?? "")?.[1];
    });
    expect(new Set(colours).size).toBe(help.length);
  });

  it("draws handler not confirmed as a link with a question mark, apart from inferred", () => {
    expect(MARKERS.handler_unproven.plain).toBe("handler function not confirmed");
    expect(MARKERS.handler_unproven.lucide).toContain("question mark");
    expect(MARKERS.refined.lucide).toBe("circle-dashed");
  });

  it("orders columns by the table, whatever order the rows give", () => {
    const rows: { kind: MarkerKind }[][] = [[{ kind: "handler_unproven" }, { kind: "conditional" }], [{ kind: "hidden" }], []];
    expect(markerColumns(rows)).toEqual(["conditional", "hidden", "handler_unproven"]);
    expect(markerCounts(rows).get("hidden")).toBe(1);
    expect(markerCounts([[{ kind: "hidden" }, { kind: "hidden" }]]).get("hidden")).toBe(1);
  });

  it("counts in words: all, the number, n of N", () => {
    expect(countWords(110, 110, true)).toBe("all");
    expect(countWords(109, 109)).toBe("109");
    expect(countWords(7, 109)).toBe("7 of 109");
  });

  it("writes the legend in plain words, the term only in the technical style", () => {
    expect(legendText("conditional", "109")).toBe("only registered on some code paths · 109");
    expect(legendText("refined", "109")).toBe("more known if an assumption holds · 109");
    expect(legendText("hidden", "7 of 109")).toBe("hidden from --help · 7 of 109");
    expect(legendText("handler_unproven", "all")).toBe("handler function not confirmed · all");
    expect(legendText("conditional", "109", true)).toBe("conditional · 109");
    // No internal term in a plain legend.
    for (const k of MARKER_ORDER) {
      expect(MARKERS[k].plain, k).not.toMatch(/\b(EA-\d|EP-\d|conditional|inferred details|handler not proven)\b/);
    }
  });

  it("uses a row's own words when it has them, else the full text", () => {
    expect(hitText({ kind: "hidden" })).toBe(MARKERS.hidden.full);
    expect(hitText({ kind: "assumption", text: "Holds only if:\nEA-3: x" })).toBe("Holds only if:\nEA-3: x");
    expect(NOT_STATED).toBe("not stated for this row");
  });

  it("is the only place lists import their marker icons from", () => {
    // A list that draws a marker reads it through the shared component
    // (components/markers/Markers.tsx), never its own icon.
    const users = Object.entries(SOURCES).filter(([, t]) => t.includes("MarkerSlots"));
    expect(users.map(([f]) => f).sort()).toEqual(
      [
        "/src/components/markers/Markers.tsx",
        "/src/sections/api/CallerRow.tsx",
        "/src/sections/api/EndpointList.tsx",
        "/src/sections/api/EntryView.tsx",
        "/src/sections/api/ProjectCallers.tsx",
        "/src/sections/api/SharesCode.tsx",
        "/src/sections/explorer/PathValues.tsx",
        "/src/sections/unread/UnreadSection.tsx",
        "/src/sections/unread/HelpPanel.tsx",
      ].sort(),
    );
    // The API route list no longer hides an icon until hover (T117: the
    // Session 40 layout shift).
    expect(SOURCES["/src/sections/api/EndpointList.tsx"]).not.toContain("hidden group-hover/row:inline");
  });
});
