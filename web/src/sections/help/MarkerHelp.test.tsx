// The Help page's icon table comes from the marker table the lists read
// (T117 A': one source).
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ABSENT_GLYPH, MARKER_ORDER, MARKERS } from "@/lib/markers";
import { CHANGE_GLYPHS } from "@/sections/changes/chips";
import { MarkerHelp, mapHelpRows, markerHelpRows } from "@/sections/help/MarkerHelp";

describe("Help icon table (T117 A')", () => {
  it("has one row per marker, in column order, then the dash and the change signs", () => {
    const keys = markerHelpRows().map((r) => r.key);
    expect(keys).toEqual([...MARKER_ORDER, "absent", ...CHANGE_GLYPHS.map((g) => `change:${g.change}`)]);
    expect(CHANGE_GLYPHS.map((g) => g.sign)).toEqual(["+", "−", "~"]);
  });

  it("shows each marker's plain words, full text, term and lists from the table", () => {
    render(<MarkerHelp />);
    const table = screen.getByTestId("help-icon-table");
    for (const k of MARKER_ORDER) {
      const row = table.querySelector(`[data-marker="${k}"]`);
      expect(row, k).not.toBeNull();
      const d = MARKERS[k];
      expect(row?.textContent).toContain(d.plain);
      expect(row?.textContent).toContain(d.full);
      expect(row?.textContent).toContain(d.term);
      expect(row?.textContent).toContain(d.lists);
    }
    const absent = table.querySelector('[data-marker="absent"]');
    expect(absent?.textContent).toContain(ABSENT_GLYPH);
    // Absent and unknown never look alike.
    expect(within(table.querySelector('[data-marker="unknown"]') as HTMLElement).queryByText(ABSENT_GLYPH)).toBeNull();
    expect(screen.getByTestId("help-icons").textContent).toContain("callers not modelled: invoked from outside the repository");
  });

  it("names every icon of the architecture map once", () => {
    render(<MarkerHelp />);
    const words = mapHelpRows().map((r) => r.words);
    expect(new Set(words).size).toBe(words.length);
    expect(words).toEqual(expect.arrayContaining(["Web app", "CLI", "Role not known", "Calls not linked"]));
    expect(screen.getByTestId("help-map-icons").children).toHaveLength(words.length);
  });
});
