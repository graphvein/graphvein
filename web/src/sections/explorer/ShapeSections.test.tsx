// The operation page's sections (layout D1): every state, what is open at
// first, what a closed header still says, and the keyboard.
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import type { BeforeHandler, ShapeAssumption, ShapeGap, ShapeProvenance } from "@/api/routeShape";
import { FOLDS_KEY } from "@/components/fold";
import { beforeText, mayRunGroups, MiddlewareSection } from "@/sections/explorer/MiddlewareSection";
import { shapeFields } from "@/sections/explorer/items";
import { SECTION_KEYS, type ItemView, type SectionKey, type SectionView } from "@/sections/explorer/model";
import { gapText } from "@/sections/explorer/reasons";
import { emptyLines, leftOut, ShapeSections, type ShapeSectionsProps } from "@/sections/explorer/ShapeSections";

const handler = (line: number, more: Partial<ShapeProvenance> = {}): ShapeProvenance => ({ kind: "read_in_handler", rule: "SH-E10", file: "server/routes/agents/v1.js", line, chain: [], confidence: 1, ...more });
const middleware = (name: string, line: number, more: Partial<ShapeProvenance> = {}): ShapeProvenance => handler(line, { kind: "read_in_middleware", file: "server/middleware/x.js", chain: [{ file: "server/routes/agents/index.js", line: 187, function: name }], ...more });
const item = (name: string, provenance: ShapeProvenance, more: Partial<ItemView> = {}): ItemView => ({ name, type: "type not read", schema: null, presence: "unknown", access: null, provenance, inDocument: false, row: "OG-76", why: "a name read in code", contentType: null, notes: [], ...more });
const response = (status: string, provenance: ShapeProvenance, more: Partial<ItemView> = {}) => item(status, provenance, { type: "body not read", presence: null, ...more });
const error = { type: "object", contentType: "application/json", schema: { kind: "shape", schema: { type: "object", fields: [{ name: "error", presence: "required", schema: { type: "string" } }, { name: "ids", presence: "optional", schema: { type: "array" } }] } } } satisfies Partial<ItemView>;
const gap = (cause: string, text: string, more: Partial<ShapeGap> = {}): ShapeGap => ({ cause, text, names: [], places: [], ...more });

function views(set: Partial<Record<SectionKey, Partial<SectionView>>>): Record<SectionKey, SectionView> {
  return Object.fromEntries(SECTION_KEYS.map((key) => [key, { key, status: { kind: "not_read" }, items: [], ...set[key] }])) as Record<SectionKey, SectionView>;
}

function show(set: Parameters<typeof views>[0], more: Partial<ShapeSectionsProps> = {}) {
  return render(
    <ShapeSections views={views(set)} fieldsOf={(i) => (i.schema?.kind === "shape" ? shapeFields(i.schema.schema, []) : null)} assumptions={[]} bodyPresence={null} {...more} />,
  );
}

const fold = (id: string) => document.querySelector(`[data-fold="${id}"]`) as HTMLButtonElement;
const isOpen = (id: string) => fold(id).getAttribute("aria-expanded");
const marks = (testId: string) => [...(screen.getByTestId(testId).querySelector(".group\\/mrow")?.querySelectorAll("[data-marker]") ?? [])].map((m) => m.getAttribute("aria-label"));

beforeEach(() => {
  window.localStorage.clear();
});

describe("what is open at first", () => {
  it("opens what the handler uses and closes what only middleware adds, with count and names", () => {
    show({
      query: { status: { kind: "partial", reason: null, gaps: [] }, items: [item("limit", handler(82))] },
      header: { status: { kind: "partial", reason: null, gaps: [] }, items: [item("authorization", middleware("requireJwtAuth", 33)), item("user-agent", middleware("checkBan", 61))] },
    });
    expect(isOpen("section:query")).toBe("true");
    expect(isOpen("section:header")).toBe("false");
    expect(fold("section:header").textContent).toBe("Headers2from requireJwtAuth and checkBan");
    expect(marks("section-header")).toEqual(["This list may be incomplete"]);
    expect(screen.getByTestId("section-header").textContent).not.toContain("authorization");
  });

  it("opens the first success among the responses, one row per status", () => {
    show({
      responses: {
        status: { kind: "complete", evidence: null },
        items: [
          response("200", handler(10), { type: "object", contentType: "application/json", schema: error.schema }),
          response("200", handler(12), { type: "string", contentType: "text/html" }),
          response("201", handler(14), error),
          response("400", handler(16), error),
          response("404", handler(18, { also: [{ file: "server/routes/agents/v1.js", line: 19, function: "f" }] })),
          response("409", handler(20)),
          response("401", middleware("requireJwtAuth", 9)),
        ],
      },
    });
    expect(screen.getAllByTestId("response-row").map((r) => r.getAttribute("data-status"))).toEqual(["200", "201", "400", "404", "409"]);
    expect(isOpen("responses:handler:200")).toBe("true");
    expect(isOpen("responses:handler:201")).toBe("false");
    expect(fold("responses:handler:200").textContent).toBe("200JSON, text/html2 different bodies");
    expect(fold("responses:handler:400").textContent).toBe("400JSON{ error, ids? }");
    expect(fold("responses:handler:404").textContent).toBe("4042 places");
    // Nothing more to show than its source: no button.
    expect(fold("responses:handler:409")).toBeNull();
    expect(fold("section:responses").textContent).toBe("Responses6");
    expect(fold("section:responses:middleware").textContent).toBe("From middleware· 1401 requireJwtAuth");
    expect(screen.getByTestId("bodies-unread").textContent).toBe("Graphvein didn't read the bodies of 404, 409 and 401.");
    fireEvent.click(fold("responses:handler:400"));
    const open = screen.getAllByTestId("response-row")[2] as HTMLElement;
    expect(within(open).getByTestId("schema-fields").textContent).toBe("errorstringrequiredidsarrayoptional");
  });
});

describe("a middleware that may not run", () => {
  it.each([
    ["conditional registration", "registered only under a condition", null],
    ["declared on some mount chains only", "registered on only some of the routers that lead here", null],
    ["it is registered inside setup(app), which may skip it", "may not run for every request", "it is registered inside setup(app), which may skip it"],
  ])("%s", (condition, text, title) => {
    show({ header: { status: { kind: "complete", evidence: null }, items: [item("x", middleware("gate", 1, { condition }))] } });
    fireEvent.click(fold("section:header"));
    expect(screen.getByText(text).getAttribute("title")).toBe(title);
  });
});

describe("the remembered choice", () => {
  it("keeps a section's state in this browser, not a response's, and not Expand all", () => {
    const set = { responses: { status: { kind: "complete" as const, evidence: null }, items: [response("400", handler(1), error)] } };
    const first = show(set);
    fireEvent.click(fold("responses:handler:400"));
    fireEvent.click(screen.getByTestId("expand-all"));
    expect(window.localStorage.getItem(FOLDS_KEY)).toBeNull();
    fireEvent.click(fold("section:responses"));
    expect(JSON.parse(window.localStorage.getItem(FOLDS_KEY) ?? "")).toEqual({ "section:responses": false });
    first.unmount();
    show(set);
    expect(isOpen("section:responses")).toBe("false");
    expect(fold("section:responses").textContent).toBe("Responses1");
  });

  it("starts with the defaults when the stored value is not readable", () => {
    window.localStorage.setItem(FOLDS_KEY, "{");
    show({ query: { status: { kind: "complete", evidence: null }, items: [item("q", handler(1))] } });
    expect(isOpen("section:query")).toBe("true");
  });

  it("expands and collapses everything, and a part can still be toggled", () => {
    show({ body: { status: { kind: "partial", reason: null, gaps: [gap("content_type", "Graphvein didn't read the body's content type")] }, items: [item("content type not read", handler(1)), item("content type not read", middleware("checkBan", 2))] } });
    const all = screen.getByTestId("expand-all");
    expect(all.textContent).toBe("Expand all");
    fireEvent.click(all);
    expect(all.textContent).toBe("Collapse all");
    for (const b of document.querySelectorAll("[data-testid=shape-sections] [aria-expanded]")) expect(b.getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(fold("section:body:middleware"));
    expect(isOpen("section:body:middleware")).toBe("false");
    fireEvent.click(all);
    expect(isOpen("section:body")).toBe("false");
  });
});

describe("assumptions of the responses", () => {
  const assumptions: ShapeAssumption[] = [
    { id: "SH-V1", rule: "SH-V1", text: "requireJwtAuth and checkBan don't change what this route sends", short: null, middleware: [{ file: "app.js", line: 3, function: "requireJwtAuth" }, { file: "app.js", line: 4, function: "checkBan" }], places: [] },
    { id: "SH-V1.2", rule: "SH-V1", text: "requireJwtAuth doesn't change what this route sends", short: null, middleware: [{ file: "app.js", line: 3, function: "requireJwtAuth" }], places: [] },
  ];
  const items = [response("200", handler(1, { assumes: ["SH-V1"], confidence: 0.3 }), error), response("404", handler(2, { assumes: ["SH-V1"], confidence: 0.3 }), error), response("500", handler(3))];

  it("says one assumption once and marks each row that rests on it", () => {
    show({ responses: { status: { kind: "complete", evidence: null }, items } }, { assumptions });
    const line = screen.getByTestId("assumption-line");
    expect(line.textContent).toBe("2 of 3 responses assume that requireJwtAuth and checkBan don't change them.");
    const row = (s: string) => document.querySelector(`[data-status="${s}"] [data-marker="assumption"]`)?.getAttribute("aria-label") ?? null;
    expect([row("200"), row("404"), row("500")]).toEqual(["Assumes that requireJwtAuth and checkBan don't change what this route sends.", "Assumes that requireJwtAuth and checkBan don't change what this route sends.", null]);
    // The closed section keeps the marker.
    fireEvent.click(fold("section:responses"));
    expect(marks("section-responses")).toEqual(["Assumes that requireJwtAuth and checkBan don't change what this route sends."]);
  });

  it("opens the names to where each is registered; Escape gives the focus back", () => {
    show({ responses: { status: { kind: "complete", evidence: null }, items } }, { assumptions });
    const names = within(screen.getByTestId("assumption-line")).getByTestId("places-button");
    fireEvent.click(names);
    expect(names.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("places").textContent).toBe("app.js requireJwtAuth:3, checkBan:4");
    fireEvent.keyDown(screen.getByTestId("places"), { key: "Escape" });
    expect(names.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(names);
  });

  it("closes two assumptions to one line, marks the middleware group too", () => {
    show({ responses: { status: { kind: "complete", evidence: null }, items: [...items, response("403", middleware("checkBan", 9, { assumes: ["SH-V1.2"], confidence: 0.3 }), error)] } }, { assumptions });
    expect(screen.getByTestId("assumption-line").textContent).toBe("3 of 4 responses rest on 2 assumptions · Show");
    const group = fold("section:responses:middleware").closest(".group\\/mrow");
    expect(group?.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label")).toBe("Assumes that requireJwtAuth doesn't change what this route sends.");
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    expect(screen.getAllByTestId("assumption-item").map((i) => i.textContent)).toEqual(["requireJwtAuth and checkBan don't change what this route sends. (2 of 4 responses)", "requireJwtAuth doesn't change what this route sends. (1 of 4 responses)"]);
    expect(JSON.parse(window.localStorage.getItem(FOLDS_KEY) ?? "")).toEqual({ "assumptions:responses": true });
  });
});

describe("why a list may be incomplete", () => {
  const at = (n: number, name = "f") => Array.from({ length: n }, (_, i) => ({ file: "server/routes/agents/v1.js", line: 1337 + i, function: `${name}${String(i)}` }));

  it("shows each cause with its places from the server's data", () => {
    const gaps = [
      gap("call_not_followed", "Graphvein couldn't follow two calls", { places: at(2) }),
      gap("middleware_answers", "Middleware may send other responses: m0, m1, m2 and m3", { names: ["m0", "m1", "m2", "m3"], places: at(4, "m") }),
      gap("error_handling", "Errors thrown by called functions and error handlers may add responses"),
    ];
    show({ responses: { status: { kind: "partial", reason: null, gaps }, items: [response("200", handler(1))] } });
    const box = screen.getByTestId("incomplete");
    expect(box.textContent).toBe("This list may be incomplete. Show reasons (3)");
    fireEvent.click(within(box).getByTestId("reasons-toggle"));
    const reasons = [...box.querySelectorAll("li")];
    expect(reasons.map((r) => r.textContent)).toEqual([
      "Graphvein couldn't follow two calls: agents/v1.js:1337, 1338.",
      "Middleware may send other responses. 4 places",
      "Errors thrown by called functions and error handlers may add responses.",
    ]);
    fireEvent.click(within(reasons[1] as HTMLElement).getByTestId("places-button"));
    expect(reasons[1]?.textContent).toContain("agents/v1.js m0:1337, m1:1338, m2:1339, m3:1340");
  });

  it("counts many names and shortens code, keeping the server's sentence", () => {
    const code = "canAccessAgentResource({requiredPermission:PermissionBits.EDIT,resourceIdParam:'id'})";
    expect(gapText(gap("middleware_changes", `${code} may change what the handler sends`, { names: [code], places: at(1) }))).toBe("canAccessAgentResource(…) may change what the handler sends");
    expect(gapText(gap("middleware_changes", "a, b, c and d may change what the handler sends", { names: ["a", "b", "c", "d"], places: at(4) }))).toBe("4 middleware functions may change what the handler sends");
    expect(gapText(gap("other", "Something else", { names: ["x"] }))).toBe("Something else");
  });
});

describe("sections without an item", () => {
  it("joins those that say the same into one line", () => {
    const evidence = handler(3, { kind: "fact" });
    const lines = emptyLines(
      Object.values(
        views({
          path: { status: { kind: "no_template_params" } },
          query: { status: { kind: "none_found", reason: "None used in the handler. Code that runs before it may still read some." } },
          header: { status: { kind: "none_found", reason: "None used in the handler. Code that runs before it may still read some." } },
          cookie: { status: { kind: "provably_none", evidence } },
          body: { status: { kind: "none_besides_scheme", evidence, schemes: ["HTTPBearer"] } },
          responses: { status: { kind: "partial", reason: null, gaps: [gap("unread_code", "Code Graphvein didn't read may use other responses")] } },
        }),
      ),
    );
    expect(lines.map((l) => [l.keys.join(), l.text, l.unsure])).toEqual([
      ["path", "the path has no parameters.", null],
      ["query,header", "none used in the handler.", "Code that runs before it may still read some."],
      ["cookie", "none.", null],
      ["body", "none besides what the security scheme HTTPBearer reads.", null],
      ["responses", "none found, but there may be some.", null],
      ["security", "not read by Graphvein.", null],
    ]);
  });

  it("says a reason of several sections for all of them, never for one", () => {
    const partial = (gaps: ShapeGap[]) => ({ status: { kind: "partial" as const, reason: null, gaps } });
    const unread = (what: string) => gap("unread_code", `Code Graphvein didn't read may use other ${what}`);
    const lines = emptyLines(Object.values(views({ path: partial([unread("path parameters")]), query: partial([unread("query parameters")]), header: partial([gap("middleware_reads", "Middleware may read other headers: a", { names: ["a"] })]), cookie: partial([gap("middleware_reads", "Middleware may read other cookies: a", { names: ["a"] })]) })));
    expect(lines.map((l) => [l.keys.join(), l.gaps.map((g) => g.text)])).toEqual([
      ["path,query", ["Code Graphvein didn't read may use some of these"]],
      ["header,cookie", ["Middleware may read other headers: a", "Middleware may read other cookies: a"]],
      ["body,responses,security", []],
    ]);
  });

  it("offers the reasons of a section that was not read", () => {
    show({ query: { status: { kind: "not_read", gaps: [gap("whole_value", "The code uses the query as a whole")] } } });
    const line = screen.getAllByTestId("empty-line").find((l) => l.getAttribute("data-sections") === "query") as HTMLElement;
    expect(line.textContent).toBe("Query: not read by Graphvein. Show reasons (1)");
    fireEvent.click(within(line).getByTestId("reasons-toggle"));
    expect(line.textContent).toContain("The code uses the query as a whole.");
  });
});

describe("what is not known of the items", () => {
  const note = (items: ItemView[]) => {
    const { unmount } = show({ query: { status: { kind: "complete", evidence: null }, items } });
    const text = screen.getByTestId("section-query").textContent;
    unmount();
    return text;
  };
  it("is said once below them", () => {
    expect(note([item("a", handler(1))])).toContain("Type and whether it's required: not known");
    expect(note([item("a", handler(1)), item("b", handler(2))])).toContain("Types and which are required: not known");
    expect(note([item("a", handler(1), { presence: "required" })])).toContain("Type: not known");
    expect(note([item("a", handler(1), { type: "string" })])).toContain("Whether it's required: not known");
    expect(note([item("a", handler(1)), item("b", handler(2), { type: "string", presence: "required" })])).toContain("Type, or whether it's required, not known: a");
    expect(note([item("a", handler(1), { type: "string", presence: "optional" })])).not.toContain("not known");
  });
});

describe("the OpenAPI file", () => {
  it("names what it leaves out, once", () => {
    const v = (items: ItemView[], key: SectionKey): SectionView => ({ key, status: { kind: "not_read" }, items });
    const kept = item("a", handler(1), { inDocument: true });
    expect(leftOut([v([kept], "query")])).toBeNull();
    const status = (name: string, inDocument: boolean) => ({ ...item("a", handler(1)), name, inDocument });
    // Two bodies of 500 are one response, as the list counts them.
    expect(leftOut([v([status("200", false), status("500", false), status("500", false)], "responses")])?.text).toBe("Left out of the OpenAPI file: both responses.");
    expect(leftOut([v([status("500", true), status("500", false)], "responses")])?.text).toBe("Left out of the OpenAPI file: 1 of 2 responses.");
    expect(leftOut([v([item("content type not read", handler(1))], "body")])?.text).toBe("Left out of the OpenAPI file: the request body.");
    expect(leftOut([v([item("a", handler(1)), item("b", handler(1)), item("c", handler(1))], "header"), v([kept, item("b", handler(1))], "responses")])?.text).toBe("Left out of the OpenAPI file: all 3 headers and 1 of 2 responses.");
    expect(leftOut([v([item("404", handler(1), { why: "its content type is not read; OpenAPI needs one for a body" }), item("a", handler(1)), item("b", handler(1))], "responses")])?.why).toBe("404: its content type is not read; OpenAPI needs one for a body\na and b: a name read in code");
    expect(leftOut([v([item("a", handler(1)), item("b", handler(1))], "query")])?.text).toContain(": both query parameters.");
  });
});

describe("middleware before the handler", () => {
  const before: BeforeHandler = {
    runs: [{ file: "server/index.js", line: 3, function: "cors()" }, { file: "server/index.js", line: 4, function: "(req,res,next)=>{next();}" }],
    may_run: [
      { file: "server/index.js", line: 9, function: "users", cause: "earlier_router", text: "The router users is registered earlier and may answer first" },
      { file: "server/index.js", line: 10, function: "admin", cause: "earlier_router", text: "The router admin is registered earlier and may answer first" },
      { file: "server/index.js", line: 11, function: "gate", cause: "conditional", text: "Registered only under a condition" },
    ],
  };

  it("is one closed line with both counts, grouped by why inside", () => {
    render(<MiddlewareSection auth={{ middleware: ["cors()"], mounted_middleware_unknown: [{ expression: "gate" }] }} before={before} />);
    expect(fold("section:middleware").textContent).toBe("Middleware2 · 3 more may run first");
    fireEvent.click(fold("section:middleware"));
    expect(screen.getAllByTestId("middleware-group").map((g) => g.textContent)).toEqual([
      "Runs before the handler · 2server/index.js cors():3, inline function:4",
      "Routers registered earlier, which may answer first · 2server/index.js users:9, admin:10",
      "Registered only under a condition · 1server/index.js gate:11",
    ]);
    expect(screen.getByTestId("middleware").textContent).toContain("What the code declares, not proof that the route is protected.");
  });

  it("counts either side alone", () => {
    expect([beforeText(5, 0), beforeText(0, 3), beforeText(10, 67)]).toEqual(["5", "3 may run first", "10 · 67 more may run first"]);
    expect(mayRunGroups([])).toEqual([]);
  });

  it("shows the attributes of a route without that list, and never says that it is public", () => {
    const { rerender } = render(<MiddlewareSection auth={{ middleware: ["authRequired"], security_dependencies: [{ class: "OAuth2PasswordBearer" }] }} before={null} />);
    expect(fold("section:middleware").textContent).toBe("Middleware1");
    expect(fold("section:security-dependencies").textContent).toBe("Security dependencies1OAuth2PasswordBearer");
    rerender(<MiddlewareSection auth={{ middleware: [] }} before={null} />);
    expect(screen.getByTestId("middleware-none").textContent).toBe("Middleware: none read by Graphvein.");
    expect(screen.getByTestId("middleware-none").getAttribute("title")).toBe("This doesn't mean that the route is public.");
    rerender(<MiddlewareSection auth={{}} before={null} />);
    expect(screen.queryByTestId("middleware-none")).toBeNull();
  });
});
