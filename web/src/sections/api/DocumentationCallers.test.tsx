// T124 (row DS-A2): an endpoint's callers in production scope say how many
// documentation examples they leave out; with all scope those callers are
// listed with a docs badge. From the server's answer-scope goldens.
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { parseEndpointDetail } from "@/api/endpoints";
import { EndpointDetailView } from "@/sections/api/EndpointDetail";
import { apiHash, parseApiParams } from "@/sections/api/params";

import { render as renderList } from "@testing-library/react";
import { NeverCalled } from "@/sections/api/NeverCalled";
import { parseEndpoints } from "@/api/endpoints";
import { routeHits, rowAriaLabel } from "@/sections/api/EndpointList";

import endpoints from "../../../../internal/server/testdata/api-endpoints-documentation.golden.json";
import production from "../../../../internal/server/testdata/api-endpoint-documentation.golden.json";
import all from "../../../../internal/server/testdata/api-endpoint-documentation-all.golden.json";

describe("documentation callers", () => {
  it("production scope: the left-out documentation callers are counted", () => {
    const d = parseEndpointDetail(structuredClone(production));
    expect(d.documentation_callers).toEqual({ count: 2, how: "scope=with_documentation" });
    render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    // The developer's wording (2026-12-20).
    expect(screen.getByTestId("documentation-callers").textContent).toContain("2 more callers are code examples in the documentation, not production code.");
    expect(document.querySelector('tr [data-marker="docs_only"]')).toBeNull();
  });

  it("all scope: documentation callers carry the documentation icon", () => {
    const d = parseEndpointDetail(structuredClone(all));
    expect(d.documentation_callers).toBeNull();
    render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    expect(screen.queryByTestId("documentation-callers")).toBeNull();
    expect(document.querySelectorAll('tr [data-marker="docs_only"]')).toHaveLength(2);
  });

  it("the note is a one-click way to show them", () => {
    const d = parseEndpointDetail(structuredClone(production));
    const onIncludeDocs = vi.fn();
    render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" onIncludeDocs={onIncludeDocs} />);
    fireEvent.click(screen.getByTestId("include-docs"));
    expect(onIncludeDocs).toHaveBeenCalledTimes(1);
  });

  it("an endpoint only documentation examples call says so in its empty state", () => {
    renderList(<NeverCalled transport="http" repository="r" scope="production" root={null} dynamicCount={0} neverCount={2} documentationCallers={1} onReviewDynamic={vi.fn()} onAllNever={vi.fn()} />);
    expect(screen.getByTestId("docs-only").textContent).toBe("Only documentation examples call this route; no production client call is linked to it.");
  });

  it("without documentation callers the empty state names both switches", () => {
    renderList(<NeverCalled transport="http" repository="r" scope="production" root={null} dynamicCount={0} neverCount={2} documentationCallers={0} onReviewDynamic={vi.fn()} onAllNever={vi.fn()} />);
    expect(screen.queryByTestId("docs-only")).toBeNull();
    expect(screen.getByTestId("never-called").textContent).toContain("(test calls and documentation examples are excluded; turn on Include tests or Include docs examples to see them)");
  });

  it("marks routes whose only callers are documentation examples, with the count, and no other row", () => {
    const http = parseEndpoints(structuredClone(endpoints)).transports.find((t) => t.transport === "http");
    expect(http).toBeDefined();
    const marked = (http?.endpoints ?? []).filter((r) => routeHits(r).some((h) => h.kind === "docs_only"));
    // GET /export and GET /health: called only by documentation examples.
    expect(marked.map((r) => r.name).sort()).toEqual(["GET /export", "GET /health"]);
    for (const r of marked) {
      const hit = routeHits(r).find((h) => h.kind === "docs_only");
      expect(hit?.text).toBe("Only called from documentation examples: 1 caller is a code example in the documentation, not production code");
      expect(rowAriaLabel(r, "production")).toContain("only called from documentation examples (1)");
    }
  });

  it("the docs choice is kept in the address like Include tests", () => {
    const p = parseApiParams("#/api?docs=1");
    expect(p.docs).toBe(true);
    expect(apiHash(p)).toContain("docs=1");
    expect(parseApiParams("#/api").docs).toBe(false);
  });
});
