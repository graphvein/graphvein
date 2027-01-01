// Change-impact row G9 (T104): a changed function lists every route,
// command and tool it reaches in one list ordered by kind, from the
// golden the server computes (testdata/fixtures/entry-shared); the
// inferred command says "may depend on" and names its assumption.
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ImpactBody } from "@/sections/changes/ImpactTab";
import { impactOf } from "@/test/changesFixtures";

describe("entry points reached (row G9)", () => {
  it("lists the route, the commands and the tool in one list by kind", () => {
    const data = impactOf("entry-reached", "function:main.go#search");
    if (data === null) throw new Error("golden impact missing");
    expect(data.entry_points.map((e) => e.kind)).toEqual(["route", "cli_command", "cli_command", "cli_command", "mcp_tool"]);
    render(<ImpactBody data={data} paths={data.paths} more={null} />);
    const rows = within(screen.getByTestId("entry-points-reached")).getAllByTestId("entry-point-reached");
    expect(rows.map((r) => r.getAttribute("data-kind"))).toEqual(["route", "cli_command", "cli_command", "cli_command", "mcp_tool"]);
    // Names as the user types them, never the node's "CLI …" / "TOOL …".
    expect(data.entry_points.map((e) => e.label)).toEqual([null, "docs-tool docs find", "docs-tool docs search", "docs-tool docs", "search_docs"]);
    for (const r of rows) expect(r.textContent).not.toMatch(/\b(CLI docs|TOOL )/);
    const find = rows.find((r) => r.textContent.includes("docs-tool docs find"));
    expect(find?.textContent).toContain("may depend on");
    expect(find?.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label")).toContain("its own startup code");
    // The line above the groups says it: the list has the marker only.
    expect(screen.getAllByTestId("assumption-line").map((l) => l.textContent)).toEqual([expect.stringMatching(/^\d+ of 10 paths rests? on \d assumptions? · Show$/)]);
    expect(within(screen.getByTestId("entry-points-reached")).queryByTestId("assumption-line")).toBeNull();
    // Only the inferred record's name is italic; the fact route's never.
    expect(rows.map((r) => r.querySelector("span.font-mono.italic")?.textContent ?? null)).toEqual([null, "docs-tool docs find", null, null, null]);
  });
});
