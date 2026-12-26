// ADR 0114: a route without a linked caller shows the server's verdict and,
// folded, the evidence. From the server's uncalled-routes goldens.
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { parseEndpointDetail } from "@/api/endpoints";
import { EndpointDetailView } from "@/sections/api/EndpointDetail";
import { NeverCalled } from "@/sections/api/NeverCalled";

import detail from "../../../../internal/server/testdata/api-endpoint-uncalled.golden.json";
import linked from "../../../../internal/server/testdata/api-endpoint-documentation.golden.json";

describe("routes without a linked caller", () => {
  it("the empty callers tab gives the sentence and the folded evidence", () => {
    const d = parseEndpointDetail(structuredClone(detail));
    render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    const area = screen.getByTestId("never-called");
    expect(within(area).getByTestId("uncalled-text").textContent).toBe("1 call could not be followed and may reach it.");
    expect(area.textContent).not.toContain("Unresolved calls may still reach it");
    const evidence = within(area).getByTestId("uncalled-evidence");
    expect((evidence as HTMLDetailsElement).open).toBe(false);
    expect(evidence.textContent).toContain("web/static/app.js:9");
    expect(evidence.textContent).toContain("jQuery ajax GET /api/user/history/{} fits this route's path, but its client is not read");
  });

  it("an unread client is named in the sentence, without the words of the headline", () => {
    const d = parseEndpointDetail(structuredClone(detail)).uncalled;
    if (d === null) throw new Error("fixture changed");
    const text = "This repository also has Java or Kotlin and PHP HTTP clients, which Graphvein does not read; they may call it.";
    render(<NeverCalled transport="http" repository="r" scope="production" root={null} dynamicCount={0} neverCount={2} documentationCallers={0} uncalled={{ ...d, verdict: "clients_not_read", text: `No linked caller found. ${text}` }} onReviewDynamic={vi.fn()} onAllNever={vi.fn()} />);
    expect(screen.getByTestId("uncalled-text").textContent).toBe(text);
  });

  it("a verdict without evidence has nothing to unfold", () => {
    const none = { verdict: "no_caller", text: "No caller found among the client calls Graphvein reads.", possible_caller_count: 0, possible_callers: [], unread_clients: [], unknown_address_count: 0, unknown_address_calls: [] };
    render(<NeverCalled transport="http" repository="r" scope="production" root={null} dynamicCount={3} neverCount={2} documentationCallers={0} uncalled={none} onReviewDynamic={vi.fn()} onAllNever={vi.fn()} />);
    expect(screen.getByTestId("uncalled-text").textContent).toBe(none.text);
    expect(screen.queryByTestId("uncalled-evidence")).toBeNull();
  });

  it("a route with a caller has no verdict", () => {
    expect(parseEndpointDetail(structuredClone(linked)).uncalled).toBeNull();
  });
});
