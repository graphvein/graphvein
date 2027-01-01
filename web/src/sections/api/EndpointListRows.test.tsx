import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { EndpointRow, TransportSummary } from "@/api/endpoints";
import { EndpointList } from "@/sections/api/EndpointList";
import { endpointsGolden } from "@/test/apiFixtures";

// T073 (T071 questions 9 and 10): quiet row text instead of the "no linked
// caller" chip, and the path-assumption icon once in the group header when
// at least half the group has it.

const http = endpointsGolden("api-endpoints-production").transports.find((t) => t.transport === "http");

function group(assumed: number, size: number): TransportSummary {
  if (http === undefined) throw new Error("fixture changed");
  const row = http.endpoints[0];
  if (row === undefined) throw new Error("fixture changed");
  const endpoints: EndpointRow[] = Array.from({ length: size }, (_, i) => ({
    ...row,
    id: `r${String(i)}`,
    name: `/r${String(i)}`,
    path: `/r${String(i)}`,
    caller_count: i === 0 ? 2 : 0,
    project_caller_count: null,
    project_possible_caller_count: null,
    flags: i < assumed ? ["path_assumed"] : [],
  }));
  return { ...http, endpoints };
}

function list(t: TransportSummary, selected: string | null = null) {
  return render(<EndpointList transports={[t]} repository="owncast" scope="production" query="" onQuery={() => undefined} selected={selected} onSelect={() => undefined} />);
}

describe("endpoint list rows (T073)", () => {
  it("says 0 linked as quiet text and n callers, never the chip", () => {
    list(group(0, 3));
    const quiet = screen.getAllByTestId("row-no-caller");
    expect(quiet).toHaveLength(2);
    expect(quiet[0]?.textContent).toBe("0 linked");
    expect(quiet[0]?.className).not.toMatch(/bg-never-soft/);
    expect(quiet[0]?.getAttribute("title")).toMatch(/^No linked caller in production\. /);
    expect(screen.getByText("2 callers")).toBeTruthy();
    expect(screen.queryByText("no linked caller in production")).toBeNull();
    // The list draws the header twice (in place and pinned).
    for (const h of screen.getAllByTestId("group-no-caller")) expect(h.textContent).toBe("2 no linked caller in production");
  });

  it("marks the path assumption on every row that has it, always, and counts it once in the legend (T117 A')", () => {
    list(group(3, 4), "r1");
    const legend = screen.getByTestId("group-path-assumed");
    expect(legend.textContent).toBe("path rests on an assumption · 3 of 4");
    expect(screen.getByTestId("endpoints-legend").contains(legend)).toBe(true);
    const icons = document.querySelectorAll('[data-marker="path_assumed"]');
    expect(icons).toHaveLength(3);
    // Never hidden at rest: colour only changes on hover or selection.
    for (const i of icons) expect(i.className).not.toMatch(/\bhidden\b|opacity-0|group-hover\/row:inline/);
    // The row without it keeps an empty slot, so nothing moves.
    expect(document.querySelectorAll('[data-marker-gap="path_assumed"]')).toHaveLength(1);
    // The pinned group header names the column.
    expect(document.querySelector('[data-column="path_assumed"]')?.getAttribute("aria-label")).toBe("path rests on an assumption");
  });

  it("keeps the icon on a single row below half the group", () => {
    list(group(1, 4));
    expect(screen.getByTestId("group-path-assumed").textContent).toBe("path rests on an assumption · 1 of 4");
    expect(document.querySelectorAll('[data-marker="path_assumed"]')).toHaveLength(1);
  });

  const prefixed = (assumptions: string[]) => (r: EndpointRow): EndpointRow =>
    r.transport !== "http"
      ? r
      : { ...r, path: null, flags: assumptions.length > 0 ? ["path_assumed", "prefix_unresolved"] : ["prefix_unresolved"], prefix_unknown: { path: `…${r.name}`, reason: "nextjs_base_path_unresolved", reason_text: "prefix unknown: why", hop: null, count: 1, assumptions } };
  const texts = [{ id: "NX-V4", text: "no unread Next.js setting changes pageExtensions" }];

  it("says an assumption of every path once above the list, not on the rows", () => {
    const g = group(0, 3);
    list({ ...g, path_assumptions: texts, endpoints: g.endpoints.map(prefixed(["NX-V4"])) });
    expect(screen.getByTestId("assumption-line").textContent).toBe("All 3 routes assume that no unread Next.js setting changes pageExtensions.");
    expect(document.querySelectorAll('[data-marker="path_assumed"]')).toHaveLength(0);
    expect(screen.queryByTestId("group-path-assumed")).toBeNull();
  });

  it("marks the rows when only some paths rest on it", () => {
    const g = group(0, 3);
    list({ ...g, path_assumptions: texts, endpoints: g.endpoints.map((r, i) => prefixed(i < 2 ? ["NX-V4"] : [])(r)) });
    expect(screen.getByTestId("assumption-line").textContent).toContain("2 of 3 routes");
    expect(document.querySelectorAll('[data-marker="path_assumed"]')).toHaveLength(2);
  });
});
