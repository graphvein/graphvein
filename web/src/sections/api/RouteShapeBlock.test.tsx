// The route detail's Request and response block (T029, OX-40..OX-43).
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import golden from "../../../../internal/server/testdata/route-shape.golden.json";

import { parseRouteShape, type RouteShape, type ShapeProvenance } from "@/api/routeShape";
import { EndpointDetailView } from "@/sections/api/EndpointDetail";
import { RouteShapeBlock } from "@/sections/api/RouteShapeBlock";
import type { RouteFacts } from "@/sections/api/shapeView";
import { detailGolden } from "@/test/apiFixtures";

function shape(): RouteShape {
  const s = parseRouteShape(structuredClone(golden), "shape");
  if (s === null) throw new Error("golden shape not read");
  return s;
}

const facts: RouteFacts = { file: "app.py", line: 3, framework: "fastapi", attributes: {} };
const fact: ShapeProvenance = { kind: "fact", rule: "SH-T1", file: "app.py", line: 3, chain: [], confidence: 1 };

/** lines are the sentences of the sections without an item. */
const lines = () => screen.getAllByTestId("empty-line").map((l) => l.textContent);

beforeEach(() => {
  window.localStorage.clear();
});

describe("RouteShapeBlock", () => {
  it("shows each read section with its items and chips, and the sections not read in one line", () => {
    render(<RouteShapeBlock shape={shape()} shapeError={null} facts={facts} />);
    const path = screen.getByTestId("section-path");
    expect(path.getAttribute("data-state")).toBe("complete");
    expect(within(path).getByText("id")).toBeTruthy();
    expect(within(path).getAllByTestId("provenance-chip").length).toBeGreaterThan(0);
    expect(screen.getByTestId("section-header").getAttribute("data-state")).toBe("partial");
    const header = screen.getByTestId("section-header");
    expect(header.textContent).toContain("This list may be incomplete. Show reasons (1)");
    fireEvent.click(within(header).getByTestId("reasons-toggle"));
    expect(header.textContent).toContain("Dependencies may read more headers.");
    // The 200 response's model expands one level, through the shape's models.
    expect(within(screen.getByTestId("section-responses")).getByTestId("schema-fields").textContent).toContain("kind");
    // Cookies and the request body are not read: named in one line, never
    // as an empty section or "none".
    expect(lines()).toContain("Cookies, request body: not read by Graphvein.");
    expect(screen.queryByTestId("section-cookie")).toBeNull();
    expect(screen.getByTestId("shape-depth-cap").textContent).toContain("depth cap reached (4); raise index.shape_depth in graphvein.yaml");
  });

  it("lets a long schema field type wrap anywhere, so it never widens its column (layout checked in a browser)", () => {
    // jsdom does no layout: this pins the class that lets a spec reference
    // such as docs/openapi/openapi.json#/components/schemas/Properties
    // wrap, which keeps the Explorer's two columns from overlapping.
    render(<RouteShapeBlock shape={shape()} shapeError={null} facts={facts} />);
    const types = within(screen.getByTestId("section-responses")).getAllByTestId("schema-field-type");
    expect(types.length).toBeGreaterThan(0);
    for (const t of types) expect(t.className).toContain("[overflow-wrap:anywhere]");
  });

  it("says not read for every section of a route without a shape, and never none", () => {
    render(<RouteShapeBlock shape={null} shapeError={null} facts={facts} />);
    expect(screen.getByTestId("shape-none")).toBeTruthy();
    expect(lines()).toEqual(["Path, query, headers, cookies, request body, responses, security: not read by Graphvein."]);
    expect(screen.queryByTestId("section-item")).toBeNull();
    expect(document.body.textContent).not.toMatch(/None/);
  });

  it("says why a stored shape could not be read", () => {
    render(<RouteShapeBlock shape={null} shapeError="invalid route shape: SM-19" facts={facts} />);
    expect(screen.getByTestId("shape-error").textContent).toContain("invalid route shape: SM-19. Every section reads as not read.");
  });

  it("says none only with its evidence, and never beside a security scheme that reads there", () => {
    const s = shape();
    s.body = { state: "provably_none", reason: null, gaps: [], evidence: fact, items: [] };
    s.header = { state: "provably_none", reason: null, gaps: [], evidence: fact, items: [] };
    render(<RouteShapeBlock shape={s} shapeError={null} facts={facts} />);
    expect(lines()).toContain("Request body: none.Fact · 1.0app.py:3");
    const header = screen.getByTestId("section-header");
    expect(header.getAttribute("data-state")).toBe("none_besides_scheme");
    expect(within(header).getByTestId("read-by-scheme").textContent).toBe("read by the security scheme HTTPBearer (see Security)");
  });

  it("says once per sentence which sections the handler uses nothing of, and marks what stays open", () => {
    const s = shape();
    const inHandler = "None used in the handler. Code that runs before it may still read some.";
    const before = "None used in the handler or the middleware before it.";
    s.query = { state: "none_found", reason: inHandler, gaps: [], evidence: null, items: [] };
    s.cookie = { state: "none_found", reason: inHandler, gaps: [], evidence: null, items: [] };
    s.body = { state: "none_found", reason: before, gaps: [], evidence: null, items: [] };
    render(<RouteShapeBlock shape={s} shapeError={null} facts={facts} />);
    expect(lines()).toEqual(["Query, cookies: none used in the handler.", "Request body: none used in the handler or the middleware before it."]);
    const [first, second] = screen.getAllByTestId("empty-line");
    expect(first?.querySelector("[data-marker]")?.getAttribute("aria-label")).toBe("Code that runs before it may still read some.");
    expect(second?.querySelector("[data-marker]")).toBeNull();
    expect(document.body.textContent).not.toMatch(/proven/);
  });

  it("lists a middleware's items after the handler's own, with its name and condition", () => {
    const s = shape();
    const mw = (condition?: string): ShapeProvenance => ({ kind: "read_in_middleware", rule: "SH-E40", file: "auth.js", line: 9, chain: [{ file: "app.js", line: 4, function: "requireKey" }], confidence: 1, ...(condition !== undefined ? { condition } : {}) });
    s.header = {
      state: "partial",
      reason: "names read in code",
      gaps: [],
      evidence: null,
      items: [
        { name: "a-key", access: "read_by_dependency", presence: "unknown", schema: null, provenance: mw("conditional registration") },
        { name: "x-own", access: "read_by_handler", presence: "unknown", schema: null, provenance: { ...fact, kind: "read_in_handler" } },
      ],
    };
    render(<RouteShapeBlock shape={s} shapeError={null} facts={facts} />);
    const header = screen.getByTestId("section-header");
    // Closed at first: how many and from whom.
    const group = within(header).getByRole("button", { name: /From middleware/ });
    expect(group.textContent).toBe("From middleware· 1requireKey");
    expect(group.getAttribute("aria-expanded")).toBe("false");
    expect(header.textContent).toContain("x-own");
    expect(header.textContent).not.toContain("a-key");
    fireEvent.click(group);
    const from = screen.getByTestId("from-middleware");
    expect(from.textContent).toContain("requireKeyapp.js:4registered only under a condition");
    expect(from.textContent).toContain("a-key");
    // The registration is no call.
    expect(from.textContent).not.toContain("call");
  });
});

describe("EndpointDetailView: Request and response (T029)", () => {
  it("shows the block in an HTTP route's Overview with the Explorer link", async () => {
    const d = detailGolden("api-endpoint-route");
    render(<EndpointDetailView detail={d} summary={undefined} openGap={() => undefined} tab="overview" />);
    const line = screen.getByTestId("shape-line");
    expect(line.textContent).toMatch(/^Request and response(\d+ parameters?, )?(body, )?\d+ responses?$|not read|nothing found/);
    expect(screen.queryByTestId("route-shape")).toBeNull();
    fireEvent.click(line);
    expect(await screen.findByTestId("route-shape")).toBeTruthy();
    expect(screen.getByTestId("open-in-explorer").getAttribute("href")).toBe(`#/explorer?route=${encodeURIComponent(d.endpoint.identity)}`);
  });

  it("is not shown for a Tauri command", () => {
    render(<EndpointDetailView detail={detailGolden("api-endpoint-command")} summary={undefined} openGap={() => undefined} tab="overview" />);
    expect(screen.queryByTestId("shape-section")).toBeNull();
  });

  it("names the member in project mode", async () => {
    const d = detailGolden("api-endpoint-route");
    d.project = { callers: [], possible_callers: [], declaration_conflicts: [] } as unknown as NonNullable<typeof d.project>;
    render(<EndpointDetailView detail={d} summary={undefined} openGap={() => undefined} tab="overview" />);
    expect(screen.getByTestId("shape-rest").textContent).toMatch(new RegExp(`^in ${d.repository} · `));
    fireEvent.click(screen.getByTestId("shape-line"));
    await screen.findByTestId("route-shape");
    expect(screen.getByText(`in ${d.repository}`)).toBeTruthy();
  });
});
