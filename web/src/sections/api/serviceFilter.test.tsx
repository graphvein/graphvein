import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { EndpointRow, EndpointsResponse, TransportSummary } from "@/api/endpoints";
import { parseServices } from "@/api/services";
import { EndpointList } from "@/sections/api/EndpointList";
import { entriesOfService, listedRows, listedServices, transportOfService } from "@/sections/api/serviceFilter";
import { SummaryStrip } from "@/sections/api/SummaryStrip";
import { endpointsGolden } from "@/test/apiFixtures";
import golden from "../../../../internal/server/testdata/services.golden.json";

const data = endpointsGolden("api-endpoints-production");
const base = data.transports.find((t) => t.transport === "http");
const row = base?.endpoints[0];
if (base === undefined || row === undefined) throw new Error("fixture changed");
const at = (id: string, service: string, callers = 0, over: Partial<EndpointRow> = {}): EndpointRow =>
  ({ ...row, id, name: id, method: "GET", path: "/health", service, caller_count: callers, project_caller_count: null, project_possible_caller_count: null, flags: [], ...over }) as EndpointRow;
const http: TransportSummary = {
  ...base,
  never_called_in_project: null,
  possibly_called_in_project: null,
  endpoints: [at("a", "cart", 2), at("b", "cart"), at("c", "user", 1), at("d", "pay"), at("e", "folder:legacy"), at("f", "folder:legacy", 0, { flags: ["conditional"] })],
  endpoint_count: 6,
};
const owners = parseServices(golden).services;
const all: EndpointsResponse = { ...data, services: owners, transports: [http], entry_transports: [] };
const actions = { openGap: () => undefined, setRoot: () => undefined, activeGap: null, root: null };

function list(service: string | null) {
  const t = transportOfService(http, service);
  return render(
    <EndpointList
      transports={[t]}
      repository="r"
      scope="production"
      query=""
      onQuery={() => undefined}
      selected={null}
      onSelect={() => undefined}
      owners={service === null ? owners : null}
      totals={service === null ? null : new Map([["http", http.endpoints.length]])}
    />,
  );
}

describe("services in the API list (ADR 0116)", () => {
  it("names the service of every row, folders apart, and lists equal paths each on its own", () => {
    list(null);
    const names = screen.getAllByTestId("row-service");
    expect(names.map((n) => n.textContent)).toEqual(["cart", "cart", "user", "pay", "legacy/", "legacy/"]);
    expect(names.map((n) => n.dataset.known)).toEqual(["true", "true", "true", "true", "false", "false"]);
    expect(names[4]?.className).toContain("font-mono");
    expect(names[4]?.getAttribute("title")).toBe("Folder legacy/: service not known");
    expect(names[3]?.getAttribute("title")).toContain("Assumes SI-V7");
    // The name ends with the route's login check (the golden's first route).
    const login = ", no login check seen";
    expect(screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"))).toContain(`HTTP GET /health, 2 callers, service cart${login}`);
    expect(screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"))).toContain(`HTTP GET /health, no linked caller in production, folder legacy/, service not known${login}`);
    // Every row has the same tracks and caller width, markers included.
    const rows = names.map((n) => n.parentElement);
    expect(new Set(rows.map((r) => r?.style.gridTemplateColumns)).size).toBe(1);
    expect(rows[0]?.style.gridTemplateColumns).toMatch(/^54px .+ 84px auto auto$/);
    expect(new Set(names.map((n) => (n.nextElementSibling as HTMLElement).style.minWidth)).size).toBe(1);
  });

  it("drops the column and says N of M when one service is chosen", () => {
    list("cart");
    expect(screen.queryByTestId("row-service")).toBeNull();
    expect(screen.getAllByTestId("endpoint-path")).toHaveLength(2);
    for (const h of screen.getAllByTestId("endpoint-group-header")) expect(h.textContent).toMatch(/2 of 6 routes/);
  });

  it("changes nothing without owners", () => {
    render(<EndpointList transports={[base]} repository="r" scope="production" query="" onQuery={() => undefined} selected={null} onSelect={() => undefined} />);
    expect(screen.queryByTestId("row-service")).toBeNull();
  });

  it("counts the select's entries over the listed rows", () => {
    expect(listedServices(all, listedRows(all, "all")).map((o) => [o.key, o.label, o.n])).toEqual([
      ["cart", "cart", 2],
      ["pay", "pay", 1],
      ["user", "user", 1],
      ["folder:*", "Service not known", 2],
    ]);
    expect(listedServices({ ...all, services: undefined } as unknown as EndpointsResponse, [])).toEqual([]);
  });

  it("recounts one service from its rows and leaves the calls out of the strip", () => {
    const t = transportOfService(http, "folder:*");
    expect([t.endpoint_count, t.never_called]).toEqual([2, 2]);
    expect(transportOfService(http, null)).toBe(http);
    render(<SummaryStrip transports={[transportOfService(http, "cart")]} scope="production" actions={actions} open={false} onOpen={() => undefined} filtered />);
    const strip = screen.getByTestId("summary-strip").textContent;
    expect(strip).toContain("2 routes");
    expect(strip).toContain("1with a linked caller");
    expect(strip).toContain("1no linked caller in production");
    expect(strip).not.toMatch(/%|unmatched|client calls|Coverage and roots/);
  });

  it("filters commands and tools by the same key", () => {
    const e = endpointsGolden("api-endpoints-production").entry_transports[0];
    if (e === undefined) return;
    expect(entriesOfService(e, "cart").endpoints).toEqual([]);
    expect(entriesOfService(e, null)).toBe(e);
  });
});
