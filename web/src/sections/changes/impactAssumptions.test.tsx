// The Impact tab says what its paths rest on once, above the groups, and
// marks each path (standing rule "One main thing per view"). Crafted from
// the change-impact goldens: only the assumptions of the steps differ.
import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { ChangesImpact, ImpactPath } from "@/api/changes";
import type { AssumptionCatalogue } from "@/api/schema";
import { CatalogueLoaderContext } from "@/sections/changes/assumptions";
import { ImpactBody } from "@/sections/changes/ImpactTab";
import { impactOf } from "@/test/changesFixtures";

const NO_PATH = { id: "AB-V1", text: "`API_URL` holds no path, so /api/items is the whole address" };
const OWN = { id: "AB-V2", text: "`SITE_URL` points to this application itself, so /api/items is its own route" };

function golden(c: Parameters<typeof impactOf>[0], seed: string): ChangesImpact {
  const d = impactOf(c, seed);
  if (d === null) throw new Error("golden impact missing");
  return d;
}

/** resting gives the first step of path i the assumptions lists[i]. */
function resting(data: ChangesImpact, lists: ImpactPath["steps"][number]["link_assumptions"][]): ImpactPath[] {
  return data.paths.map((p, i) => ({ ...p, steps: p.steps.map((s, j) => (j === 0 ? { ...s, link_assumptions: lists[i] ?? [] } : s)) }));
}

const show = (data: ChangesImpact, paths: ImpactPath[]) => render(<ImpactBody data={data} paths={paths} more={null} />);

describe("Impact tab: what the paths rest on", () => {
  const data = golden("previous-rev1-rev2", "function:server/items.ts#formatRow");

  it("one line above the groups for one assumption, none in a group; a marker on each path that rests on it", () => {
    show(data, resting(data, data.paths.map((_, i) => (i === 0 ? [] : [NO_PATH]))));
    const line = screen.getByTestId("assumption-line");
    expect(line.textContent).toBe("5 of 6 paths assume that API_URL holds no path, so /api/items is the whole address.");
    const groups = screen.getAllByTestId("impact-group");
    expect(groups.length).toBeGreaterThan(1);
    for (const g of groups) {
      expect(within(g).queryByTestId("assumption-line")).toBeNull();
      expect(line.compareDocumentPosition(g) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
    const marks = screen.getAllByTestId("impact-path").map((r) => r.querySelector('[data-marker="assumption"]'));
    expect(marks.filter((m) => m !== null)).toHaveLength(5);
    for (const m of marks) {
      if (m === null) continue;
      expect(m.getAttribute("tabindex")).toBe("0");
      expect(m.getAttribute("aria-label")).toContain("API_URL holds no path");
    }
  });

  it("the marker's tooltip opens on keyboard focus", async () => {
    show(data, resting(data, [[NO_PATH]]));
    const mark = screen.getAllByTestId("impact-path").flatMap((r) => [...r.querySelectorAll<HTMLElement>('[data-marker="assumption"]')])[0];
    if (mark === undefined) throw new Error("no marker");
    fireEvent.focus(mark);
    expect((await screen.findByRole("tooltip")).textContent).toContain("API_URL holds no path");
  });

  it("different assumptions: the paths are counted once, each assumption with its own number", () => {
    show(data, resting(data, [[NO_PATH, OWN], [NO_PATH], [OWN], [NO_PATH]]));
    const line = screen.getByTestId("assumption-line");
    expect(line.textContent).toBe("4 of 6 paths rest on 2 assumptions · Show");
    fireEvent.click(within(line).getByTestId("assumptions-toggle"));
    expect(within(line).getAllByTestId("assumption-item").map((i) => /\((.*)\)$/.exec(i.textContent)?.[1])).toEqual(["3 of 6 paths", "2 of 6 paths"]);
    fireEvent.click(within(line).getByTestId("assumptions-toggle"));
  });

  it("no assumption, no line", () => {
    show(data, resting(data, []));
    expect(screen.queryByTestId("assumption-line")).toBeNull();
  });

  it("the entry points have a line of their own only for what the first line doesn't say", () => {
    const reached = golden("entry-reached", "function:main.go#search");
    const more = { ...reached, entry_points: reached.entry_points.map((e, i) => (i === 0 ? { ...e, assumptions: [NO_PATH] } : e)) };
    show(more, more.paths);
    expect(within(screen.getByTestId("entry-points-reached")).getByTestId("assumption-line").textContent).toMatch(/^2 of 5 entry points rest on \d assumptions · Show$/);
  });

  it("the assumptions of table accesses join the line; the rows have the marker and one line of place, claim and icons", async () => {
    const tables = golden("prisma-unbound", "column:prisma/schema.prisma#Tag.label");
    const entry = (id: string, title: string, text: string) => ({ id, title, text, source: "table_access" });
    const catalogue = { extractor: null, assumptions: [entry("TA-V1", "One schema", "The code uses the one schema."), entry("TA-V3a", "Prisma receiver", "This object is a Prisma client, judging by the calls made on it.")] } as unknown as AssumptionCatalogue;
    render(
      <CatalogueLoaderContext.Provider value={() => Promise.resolve(catalogue)}>
        <ImpactBody data={tables} paths={tables.paths} more={null} />
      </CatalogueLoaderContext.Provider>,
    );
    expect((await screen.findByTestId("assumption-line")).textContent).toBe("All 6 paths rest on 2 assumptions · Show");
    const rows = screen.getAllByTestId("impact-path");
    for (const r of rows) {
      expect(r.children).toHaveLength(2);
      expect(r.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label")).toContain("Assumes: This object is a Prisma client, judging by the calls made on it.");
      expect(r.querySelectorAll('[data-marker="query_checked"], [data-marker="query_read"]')).toHaveLength(1);
      expect(r.textContent).not.toMatch(/CT-|column/);
    }
    expect(screen.getByTestId("column-use").textContent).toBe("These places use the table. Graphvein doesn't know whether they use the column label.");
  });

  it("a changed table has no line about a column", () => {
    const tables = golden("prisma-unbound", "table:prisma/schema.prisma#Tag");
    show(tables, tables.paths);
    expect(screen.queryByTestId("column-use")).toBeNull();
  });
});
