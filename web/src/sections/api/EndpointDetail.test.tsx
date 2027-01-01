import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { EndpointDetail } from "@/api/endpoints";
import { EndpointDetailView } from "@/sections/api/EndpointDetail";
import type { DetailTab } from "@/sections/api/params";
import { detailGolden, endpointsGolden } from "@/test/apiFixtures";

const all = endpointsGolden("api-endpoints-all");

function view(d: EndpointDetail, openGap = vi.fn(), tab: DetailTab = "callers") {
  render(<EndpointDetailView detail={d} summary={all.transports.find((t) => t.transport === d.transport)} openGap={openGap} tab={tab} />);
  return openGap;
}

beforeEach(() => {
  window.localStorage.clear();
});

describe("EndpointDetailView", () => {
  // ADR 0116, row RS-17: with fewer than two known services the details
  // alone offer to name one, and only where the server says so.
  it("offers to name the service of a route in a repository that is not split", () => {
    const d = structuredClone(detailGolden("unknown-prefix-endpoint"));
    const { rerender } = render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="overview" />);
    expect(screen.queryByTestId("detail-service")).toBeNull();
    const owner = { key: "folder:server", label: "server/", known: false, folder: "server", file: "", line: 0, assumption: null };
    rerender(<EndpointDetailView detail={{ ...d, nameableService: owner }} summary={undefined} openGap={vi.fn()} tab="overview" />);
    expect(screen.getByTestId("detail-service").textContent).toBe("server/");
    expect(screen.getByRole("button", { name: "Name the service of server/" })).toBeTruthy();
  });

  it("shows a route whose prefix is unknown with the prefix marked, its reason and its UP callers' assumptions (T033)", async () => {
    const d = detailGolden("unknown-prefix-endpoint");
    view(d, vi.fn(), "callers");
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("…/upb/orders/{id}");
    expect(screen.getByTestId("prefix-unknown-badge").textContent).toBe("prefix unknown");
    expect(screen.queryByText("not mounted")).toBeNull();
    // One path: the badge says why, for the pointer and the keyboard, and
    // nothing else stands above the tabs.
    expect(screen.queryByTestId("paths-button")).toBeNull();
    fireEvent.focus(screen.getByTestId("prefix-unknown-badge"));
    expect((await screen.findByRole("tooltip")).textContent).toBe("The code puts base in front of this path, and Graphvein can't read its value. \"…\" stands for it.");
    // Said once above the callers, whole on each caller's marker, never
    // by the id of a row.
    expect(screen.getByTestId("assumption-line").textContent).toMatch(/rest on 2 assumptions · Show$/);
    expect(document.querySelectorAll("[data-reason='prefix_assumed']")).toHaveLength(0);
    const marks = [...document.querySelectorAll('tr [data-marker="assumption"]')].map((e) => e.getAttribute("aria-label") ?? "");
    expect(marks.some((t) => t.startsWith("Assumes that the route is served below a prefix the code does not fix") && t.includes("and that the call's unknown base") || t.includes("The call's unknown base"))).toBe(true);
    for (const t of marks) expect(t).not.toMatch(/UP-V/);
    // Row UP-37: the Precise route label does not
    // cover unknown-prefix paths; the mark beside the badge says so.
    expect(d.precision?.unverified).toContain("prefix-unknown paths");
    expect(document.querySelector("[data-testid='unverified-prefix-unknown paths']")).not.toBeNull();
  });

  it("shows a route whose every path an earlier mount takes as shadowed, never not mounted", () => {
    const d = structuredClone(detailGolden("unknown-prefix-endpoint"));
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [], unresolved_prefix_paths: undefined, shadowed_paths: [{ path: "/sh/a", by: 'app.mount("/sh",shadow_sub) (api/app/main.py:228)' }] };
    view(d, vi.fn(), "callers");
    expect(screen.getByTestId("shadowed-badge").textContent).toBe("shadowed");
    expect(screen.queryByText("not mounted")).toBeNull();
    expect(screen.getByTestId("shadowed-paths").textContent).toContain('taken first byapp.mount("/sh",shadow_sub) (api/app/main.py:228)');
  });

  // JX-F4: a route with no path of any kind is "path withheld" when the
  // server marks it (row CR-44, owncast's ANY /* on the root router), else
  // "path not known"; never "not mounted".
  it("shows a route with no path as path withheld or path not known, never not mounted", () => {
    const d = structuredClone(detailGolden("unknown-prefix-endpoint"));
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [], unresolved_prefix_paths: undefined };
    const { unmount } = render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    expect(screen.getByTestId("no-path-badge").textContent).toBe("path not known");
    expect(screen.getByTestId("no-path-badge").title).toContain("not proof that it is unreachable");
    expect(screen.queryByText("not mounted")).toBeNull();
    unmount();
    render(<EndpointDetailView detail={{ ...d, path_withheld: true }} summary={undefined} openGap={vi.fn()} tab="callers" />);
    expect(screen.getByTestId("no-path-badge").textContent).toBe("path withheld");
    expect(screen.getByTestId("no-path-badge").title).toContain("another pattern of the ServeMux");
    expect(screen.queryByText("not mounted")).toBeNull();
  });

  it("names the assumption a composed path rests on (RO-V2)", () => {
    const d = structuredClone(detailGolden("unknown-prefix-endpoint"));
    d.endpoint.attributes = {
      ...d.endpoint.attributes,
      unresolved_prefix_paths: undefined,
      paths: [{ template: "/z/b", conditional: true, resolution: "literal", assumptions: ["RO-V2"], may_answer_first: ["catchSub (web/app.js:109)"] }],
    };
    view(d, vi.fn(), "callers");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("This path assumes that the routers registered before it let the request through.");
    const mark = document.querySelector('[data-testid="route-facts"] [data-marker="assumption"]');
    expect(mark?.getAttribute("aria-label")).toBe("Assumes that the routers registered before it let the request through (catchSub (web/app.js:109)).");
  });

  it("shortens a middleware's long code to its name, the code in the tooltip", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const code = "canAccessAgentResource({requiredPermission:PermissionBits.EDIT,resourceIdParam:'id',})";
    d.endpoint.attributes = { ...d.endpoint.attributes, middleware: ["checkAgentCreate", code] };
    view(d, vi.fn(), "overview");
    expect(screen.getByText("canAccessAgentResource(…)").getAttribute("title")).toBe(code);
  });

  it("titles a route with its production path where a test's path is stored first", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: "/agents/{id}", resolution: "literal", scope: "test" }, { template: "/api/agents/{id}", resolution: "literal" }] };
    const { unmount } = render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("/api/agents/{id}");
    // The paths stand behind "2 paths", closed, and open in place.
    const button = screen.getByRole("button", { name: "2 paths" });
    expect(button.getAttribute("aria-expanded")).toBe("false");
    expect(screen.getByTestId("composed-paths").textContent).toBe("");
    fireEvent.click(button);
    expect(button.getAttribute("aria-expanded")).toBe("true");
    expect(document.getElementById(button.getAttribute("aria-controls") ?? "")?.textContent).toMatch(/^\/agents\/\{id\}literaltest.*\/api\/agents\/\{id\}literal$/);
    unmount();
    // Only a test mounts it whole, production below an unknown prefix.
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: "/agents/{id}", resolution: "literal", scope: "test" }], unresolved_prefix_paths: [{ template: "/agents/{id}", prefix_reason: "route_prefix_unresolved" }] };
    render(<EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab="callers" />);
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("…/agents/{id}");
    expect(screen.getByTestId("prefix-unknown-badge")).toBeTruthy();
    // Open is remembered, and the path with the unknown prefix says why.
    expect(screen.getByRole("button", { name: "2 paths" }).getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("composed-paths").textContent).toContain('…/agents/{id}The code puts a path in front of this route that Graphvein can\'t read, for example one from configuration. "…" stands for it.');
  });

  it("speaks of several paths as several", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const path = (template: string) => ({ template, resolution: "literal", assumptions: ["RO-V2"] });
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [path("/a"), path("/v2/a")] };
    view(d, vi.fn(), "callers");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("Both paths assume that the routers registered before them let the request through.");
  });

  it("folds one composed path that is the title into the facts line (T073)", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const path = (d.endpoint.attributes.paths as { template: string }[] | undefined)?.[0]?.template ?? "/x";
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: path, resolution: "literal", assumptions: ["GR-V5"] }] };
    view(d, vi.fn(), "callers");
    expect(screen.queryByTestId("composed-paths")).toBeNull();
    const facts = screen.getByTestId("route-facts");
    expect(screen.getByTestId("route-facts-text").textContent).toMatch(/^HTTP · .+ · 1 composed path, same as above ·$/);
    expect(facts.textContent).toContain("literal");
    expect(facts.textContent).not.toContain("GR-V5");
    expect(facts.querySelector('[data-marker="assumption"]')).not.toBeNull();
    // An assumed path is not shown as a fact; what it rests on is below.
    expect(facts.textContent).not.toContain("from the route registration");
    expect(facts.textContent).not.toMatch(/fact/i);
    expect(screen.getByTestId("path-inferred").textContent).toBe("Inferred path");
    expect(screen.getByTestId("path-inferred").getAttribute("title")).toBe("Graphvein read this route from the code. Its path also depends on what is listed below.");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("This path rests on 1 assumption · Show");
    // So is one with an unknown prefix.
    document.body.innerHTML = "";
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: path, resolution: "unresolved", assumptions: ["NX-V4"] }] };
    view(d, vi.fn(), "callers");
    expect(screen.getByTestId("path-inferred").textContent).toBe("Inferred path");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("This path assumes that no unread Next.js setting changes pageExtensions.");
    // Two paths keep their list.
    document.body.innerHTML = "";
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: path, resolution: "literal", assumptions: ["GR-V5"] }, { template: `/v2${path}`, resolution: "literal" }] };
    view(d, vi.fn(), "callers");
    expect(screen.getByRole("button", { name: "2 paths" })).toBeTruthy();
    expect(screen.queryByTestId("composed-path-same")).toBeNull();
    // One of them is a fact: the route is one too.
    expect(screen.queryByTestId("path-inferred")).toBeNull();
    expect(screen.getByTestId("route-facts").textContent).toContain("from the route registration");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("1 of 2 paths rests on 1 assumption · Show");
  });

  it("shows a path's assumptions short, their own texts whole in the tooltips, and never a fact badge", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const texts = {
      "SM-V1": "no profile or environment variable changes the path prefix set in shop/src/main/resources/application.yml",
      "SM-V7": "the app doesn't run with the profile mysql; if it did, application-mysql.yml would put /db in front of every path",
      "SM-V8": "the configuration server used in shop/src/main/resources/bootstrap.yml doesn't add a path prefix",
      "SM-V9": "the settings loaded from file:/config/, which aren't in the repository, don't add a path prefix",
    };
    d.endpoint.attributes = { ...d.endpoint.attributes, paths: [{ template: "/shop/orders", resolution: "literal", assumptions: Object.keys(texts), assumption_texts: texts }] };
    view(d, vi.fn(), "callers");
    expect(screen.getByTestId("route-facts").textContent).not.toMatch(/fact/i);
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("This path rests on 4 assumptions · Show");
    fireEvent.click(screen.getAllByTestId("assumptions-toggle")[0] as HTMLElement);
    const items = screen.getAllByTestId("assumption-item");
    expect(items.map((i) => i.textContent)).toEqual([
      "No profile or environment variable changes the path prefix set in the application's configuration file.",
      "The app doesn't run with a profile that would put another prefix in front of every path.",
      "The configuration server the app uses doesn't add a path prefix.",
      "The settings the app loads from outside the repository don't add a path prefix.",
    ]);
    expect(items.map((i) => i.getAttribute("title")?.toLowerCase())).toEqual(Object.values(texts).map((t) => `${t}.`.toLowerCase()));
  });

  it("says an assumption every caller carries once above the table (T073)", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const first = d.callers[0];
    if (first === undefined) throw new Error("fixture changed");
    const reason = { code: "path_assumed", text: "Assumption: the wrapper passes the request on unchanged", detail: "GR-V5" };
    const other = { code: "origin_assumed", text: "Assumption: the origin is the app's own", detail: null };
    d.callers = [
      { ...first, reasons: [reason, other] },
      { ...first, node: { ...first.node, identity: `${first.node.identity}-2` }, reasons: [{ ...reason }] },
    ];
    view(d, vi.fn(), "callers");
    const text = () => screen.getByTestId("assumption-line").textContent;
    expect(text()).toBe("Both callers rest on 2 assumptions · Show");
    // Never under the rows: each has its marker with its own sentences.
    expect(document.querySelectorAll("li[data-reason]")).toHaveLength(0);
    const marks = [...document.querySelectorAll('tr [data-marker="assumption"]')].map((e) => e.getAttribute("aria-label"));
    expect(marks).toEqual([
      "Assumes that the wrapper function around this route passes requests on with their path unchanged,\nand that the origin is the app's own.",
      "Assumes that the wrapper function around this route passes requests on with their path unchanged.",
    ]);
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    expect(screen.getAllByTestId("assumption-item").map((i) => i.textContent)).toEqual([
      "The wrapper function around this route passes requests on with their path unchanged.",
      "The origin is the app's own. (1 of 2 callers)",
    ]);
  });

  it("says the callers' assumptions as the answer states them, with their places", () => {
    const d = structuredClone(detailGolden("api-endpoint-route"));
    const first = d.callers[0];
    if (first === undefined) throw new Error("fixture changed");
    d.caller_assumptions = [
      { id: "AX-V1", rule: "AX-V1", text: "the code at src/a.ts:3 and src/b.ts:4, which Graphvein could not follow, does not change the address of requests made with axios", short: "2 places Graphvein couldn't follow don't change where axios sends requests", places: ["src/a.ts:3", "src/b.ts:4"] },
      { id: "BU-V1", rule: "BU-V1", text: "the path in <base href> of the page that loads src/api.ts:7 is the path the server mounts the app's API under", short: "the server serves the API under the path in the page's <base href>", places: ["src/api.ts:7"] },
    ];
    d.callers = [
      { ...first, reasons: [], assumes: ["AX-V1", "BU-V1"] },
      { ...first, node: { ...first.node, identity: `${first.node.identity}-2` }, reasons: [] },
    ];
    view(d, vi.fn(), "callers");
    expect(screen.getByTestId("assumption-line").textContent).toBe("1 of 2 callers rests on 2 assumptions · Show");
    expect(document.querySelectorAll('tr [data-marker="assumption"]')).toHaveLength(1);
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    const items = screen.getAllByTestId("assumption-item");
    expect(items.map((i) => i.textContent)).toEqual([
      "2 places Graphvein couldn't follow don't change where axios sends requests.",
      "The server serves the API under the path in the page's <base href> (src/api.ts:7).",
    ]);
    fireEvent.click(screen.getByTestId("places-button"));
    expect(items[0]?.textContent).toContain("src/a.ts:3, src/b.ts:4");
  });

  it("shows a Next.js route whose basePath is not read as prefix unknown (T033 U6)", async () => {
    const d = detailGolden("unknown-prefix-next-endpoint");
    view(d, vi.fn(), "callers");
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("…/api/search");
    fireEvent.focus(screen.getByTestId("prefix-unknown-badge"));
    expect((await screen.findByRole("tooltip")).textContent).toBe("Graphvein can't read the basePath in the Next.js configuration. \"…\" stands for it.");
  });

  it("shows the state without a linked caller with its two buttons and no dynamic call attached", () => {
    const d = detailGolden("api-endpoint-route-never");
    const openGap = view(d);
    const box = screen.getByTestId("never-called");
    // The golden is production scope: test calls are not callers there.
    expect(box.textContent).toContain(
      "No production client call in fixture is linked to this route (test calls and documentation examples are excluded; turn on Include tests or Include docs examples to see them).",
    );
    expect(screen.getByText("No linked caller in production")).toBeTruthy();
    // The server's verdict (ADR 0114) stands in for the general sentence.
    expect(box.textContent).toContain(d.uncalled?.text ?? "?");
    expect(box.textContent).not.toContain("Unresolved calls may still reach it.");
    expect(box.textContent).toContain("Graphvein does not guess.");
    expect(document.querySelectorAll("tr[data-caller]")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Review 3 dynamic calls" }));
    expect(openGap).toHaveBeenLastCalledWith("dynamic");
    expect(screen.queryByRole("button", { name: /never called|not called/i })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /^All \d+ with no linked caller in production$/ }));
    expect(openGap).toHaveBeenLastCalledWith("never");
  });

  it("keeps the plain wording without a linked caller with Include tests (scope all)", () => {
    const d = detailGolden("api-endpoint-route-never");
    d.scope = "all";
    view(d);
    expect(screen.getByTestId("never-called").textContent).toContain("No client call in fixture is linked to this route.");
    expect(screen.getByText("No linked caller")).toBeTruthy();
    expect(screen.queryByText("No linked caller in production")).toBeNull();
    expect(screen.getByRole("button", { name: /^All \d+ with no linked caller$/ })).toBeTruthy();
  });

  it("marks the facts a precise Go route label does not cover unverified (T023 GR10)", () => {
    const d = detailGolden("api-endpoint-route");
    d.precision = { label: "precise", row: "PL-F10", reason: null, unverified: ["handler", "middleware", "conditional", "scope"] };
    view(d, vi.fn(), "overview");
    // T073: the route header counts them; the facts are in the tooltip
    // (and for a screen reader in the text).
    const tag = screen.getByTestId("detail-precision-unverified");
    expect(tag.textContent).toBe("4 parts unverified: handler, middleware, conditional, scope");
    expect(tag.getAttribute("title")).toMatch(/^Unverified: handler, middleware, conditional, scope\. /);
    expect(screen.getAllByTestId("unverified-handler").length).toBeGreaterThan(0);
  });

  it("marks nothing unverified for a best-effort label", () => {
    view(detailGolden("api-endpoint-route"), vi.fn(), "overview");
    expect(screen.queryByTestId("detail-precision-unverified")).toBeNull();
    expect(screen.queryByTestId("unverified-handler")).toBeNull();
  });

  it("shows a documenting OpenAPI operation", () => {
    view(detailGolden("api-endpoint-route"), vi.fn(), "overview");
    const line = screen.getByTestId("openapi-line");
    expect(line.getAttribute("aria-expanded")).toBe("false");
    expect(line.textContent).toMatch(/^DocumentedlistItems \S+\.(json|ya?ml):\d+$/);
    fireEvent.click(line);
    const o = screen.getByTestId("openapi-state");
    expect(o.textContent).toContain("listItems");
    expect(o.textContent).toContain("Inferred · 0.9");
    expect(o.textContent).toContain("responses 200");
  });

  it("says not in any spec, or no spec indexed", () => {
    view(detailGolden("api-endpoint-route-never"), vi.fn(), "overview");
    expect(screen.getByTestId("openapi-none").textContent).toBe("Not in any indexed spec");
  });

  it("has no OpenAPI line in a repository without a description", () => {
    view(detailGolden("api-statuses-endpoint-route"), vi.fn(), "overview");
    expect(screen.queryByTestId("openapi-section")).toBeNull();
  });

  it("renders a Tauri command with registration, handler and the wrapper footnote", () => {
    const openGap = view(detailGolden("api-endpoint-command"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(screen.getByRole("heading", { name: "t016d_greet" })).toBeTruthy();
    expect(detail.textContent).toContain("Tauri IPC");
    expect(detail.textContent).toContain("registry: app");
    expect(detail.textContent).toContain("generate_handler! entry");
    expect(detail.textContent).toContain("app/src/commands.rs:2");
    expect(detail.textContent).toContain("Fact");
    expect(screen.queryByTestId("openapi-section")).toBeNull();
    // The wrapper footnote is on the Callers tab.
    expect(openGap).not.toHaveBeenCalled();
  });

  it("renders the handler of an Electron channel with its callers in the page (ADR 0155)", () => {
    view(detailGolden("electron-endpoint"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(screen.getByRole("heading", { name: "notes:load" })).toBeTruthy();
    expect(detail.textContent).toContain("Electron IPC");
    expect(detail.textContent).toContain("from ipcMain.handle");
    expect(detail.textContent).toContain("channel registration");
    expect(detail.textContent).toContain("src/main/notes.ts:3");
    expect(detail.textContent).not.toContain("Tauri");
    expect(detail.textContent).not.toContain("generate_handler!");
  });

  it("marks a handler that an object describes as inferred (ADR 0155)", () => {
    view(detailGolden("electron-endpoint-described"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(screen.getByTitle(/^The link assumes that the ipcMain call at src\/service\.ts:16 registers/).textContent).toBe("inferred");
    expect(detail.textContent).toContain("Function written in the registration");
  });

  it("renders a server action with its directive, handler and action uses (T024b)", () => {
    view(detailGolden("api-endpoint-action"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(screen.getByRole("heading", { name: "t016dSave" })).toBeTruthy();
    expect(detail.textContent).toContain("Server actions");
    expect(detail.textContent).toContain("'use server' module");
    expect(detail.textContent).toContain("next/app/actions.ts:5");
    expect(detail.textContent).not.toContain("generate_handler!");
  });

  it("renders a remote procedure with its framework, type and other paths (ADR 0104)", () => {
    view(detailGolden("rpc-endpoint-inline"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(screen.getByRole("heading", { name: "article.all" })).toBeTruthy();
    expect(detail.textContent).toContain("Procedures");
    expect(detail.textContent).toContain("tRPC");
    expect(detail.textContent).toContain("query");
    expect(screen.getByTitle("Also at post.all").textContent).toBe("1 more path");
    expect(detail.textContent).toContain("Function written in the router");
    expect(detail.textContent).not.toContain("generate_handler!");
  });

  it("shows where the handler of an Effect RPC procedure stands and what it rests on (ADR 0137)", () => {
    view(detailGolden("effect-endpoint-inline"), vi.fn(), "overview");
    const detail = screen.getByTestId("endpoint-detail");
    expect(detail.textContent).toContain("Effect RPC");
    expect(detail.textContent).toContain("procedure definition");
    expect(detail.textContent).not.toContain("router");
    expect(detail.textContent).toContain("src/open.ts:14");
    expect(screen.getByTitle(/^The group Jobs in src\/open\.ts is built when the code runs/).textContent).toBe("inferred");
  });

  it("lists a remote procedure's calls and says what their links rest on", () => {
    view(detailGolden("rpc-endpoint-handler"));
    const detail = screen.getByTestId("endpoint-detail");
    expect(detail.textContent).toContain("Posts");
    expect(detail.textContent).toContain("1 of 3 callers rests on 1 assumption");
    fireEvent.click(screen.getAllByRole("button", { name: /^Details of/ })[0] as HTMLElement);
    expect(detail.textContent).toContain("posts.count.useQuery");
  });

  it("lists a server action's uses as callers", () => {
    view(detailGolden("api-endpoint-action"));
    const detail = screen.getByTestId("endpoint-detail");
    expect(detail.textContent).toContain("T016dForm");
    fireEvent.click(screen.getAllByRole("button", { name: /^Details of/ })[0] as HTMLElement);
    expect(detail.textContent).toContain("ACTION t016dSave");
  });

  it("shows the wrapper footnote of a Tauri command on the Callers tab", () => {
    const openGap = view(detailGolden("api-endpoint-command"));
    fireEvent.click(screen.getByRole("button", { name: /See 1 wrapper site/ }));
    expect(openGap).toHaveBeenLastCalledWith("wrapper");
  });

  it("has the tabs Overview, Callers N and Flow, switching with clicks and arrows", () => {
    const d = detailGolden("api-endpoint-route");
    const onTab = vi.fn();
    render(
      <EndpointDetailView
        detail={d}
        summary={all.transports.find((t) => t.transport === d.transport)}
        openGap={vi.fn()}
        tab="callers"
        onTab={onTab}
        flow={<div>graph</div>}
        tabAside={<span>controls</span>}
      />,
    );
    const tabs = screen.getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual(["Overview", `Callers${String(d.callers.length)}`, "Flow"]);
    expect(screen.getByRole("tab", { selected: true }).textContent).toContain("Callers");
    expect(screen.getByRole("tabpanel").getAttribute("aria-labelledby")).toBe("endpoint-tab-callers");
    // Flow controls only show on the Flow tab.
    expect(screen.queryByText("controls")).toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: "Flow" }));
    expect(onTab).toHaveBeenLastCalledWith("flow");
    fireEvent.keyDown(screen.getByRole("tab", { selected: true }), { key: "ArrowLeft" });
    expect(onTab).toHaveBeenLastCalledWith("overview");
    fireEvent.keyDown(screen.getByRole("tab", { selected: true }), { key: "End" });
    expect(onTab).toHaveBeenLastCalledWith("flow");
  });

  it("keeps the route header and tabs sticky while the peek is open, outside the Flow tab only", () => {
    const d = detailGolden("api-endpoint-route");
    const view = (tab: DetailTab, peek: string | null) => (
      <EndpointDetailView detail={d} summary={undefined} openGap={vi.fn()} tab={tab} onTab={vi.fn()} peek={peek} onPeek={vi.fn()} flow={<div>graph</div>} tabAside={null} />
    );
    const { rerender } = render(view("callers", null));
    const head = () => document.querySelector("[data-detail-head]");
    // Closed: the wrapper adds no box, the header scrolls as before.
    expect(head()?.className).toBe("contents");
    expect(head()?.contains(screen.getByRole("tablist"))).toBe(true);
    expect(head()?.querySelector("h2")).not.toBeNull();
    rerender(view("callers", "x"));
    expect(head()?.className).toContain("sticky");
    expect(head()?.className).toContain("top-0");
    expect(head()?.className).toContain("bg-card");
    rerender(view("overview", "x"));
    expect(head()?.className).toContain("sticky");
    // The Flow tab keeps its own sticky tab row, which needs the wrapper
    // to add no box.
    rerender(view("flow", "x"));
    expect(head()?.className).toBe("contents");
    expect(screen.getByRole("tablist").parentElement?.className).toContain("sticky");
  });

  it("renders the Flow content and its controls on the Flow tab only", () => {
    const d = detailGolden("api-endpoint-route");
    render(
      <EndpointDetailView
        detail={d}
        summary={undefined}
        openGap={vi.fn()}
        tab="flow"
        onTab={vi.fn()}
        flow={<div>graph</div>}
        tabAside={<span>controls</span>}
      />,
    );
    expect(screen.getByText("graph")).toBeTruthy();
    expect(screen.getByText("controls")).toBeTruthy();
    expect(document.querySelectorAll("tr[data-caller]")).toHaveLength(0);
    expect(screen.queryByText("Handler")).toBeNull();
  });

  it("notes changed and missing files of the endpoint and handler", () => {
    const d = detailGolden("api-endpoint-route");
    d.endpoint.file_state = "changed";
    if (d.handler.node !== null) d.handler.node.file_state = "changed";
    view(d);
    const notes = screen.getByTestId("stale-note");
    // Endpoint and handler share server/app.ts: one note.
    expect(notes.children).toHaveLength(1);
    expect(notes.textContent).toContain("server/app.ts changed since the last index");
    expect(notes.textContent).toContain("run graphvein index");
  });

  it("has no stale note when files are unchanged", () => {
    view(detailGolden("api-endpoint-route"));
    expect(screen.queryByTestId("stale-note")).toBeNull();
  });
});
