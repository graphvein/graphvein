// The Overview (T064): every part reads an answer another section already
// requests, says "none found in the indexed files" only where the answer
// proves it, and the label question is asked here.
import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { parseNotRead } from "@/api/architecture";
import { TRANSPORT_LABEL } from "@/api/categories";
import { parseEndpoints, type EndpointsResponse } from "@/api/endpoints";
import type { SchemaSummary } from "@/api/schema";
import type { SecurityClient } from "@/api/security";
import type { Cause, UnreadFetcher } from "@/api/unread";
import type { RequestResult } from "@/hooks/useApiRequest";
import { LabelProvider } from "@/hooks/useLabels";
import type { StatusView } from "@/hooks/useStatus";
import { DEFAULT_SHOW, buildMap } from "@/sections/architecture/model";
import { ENTRY_CALLERS, InterfacesCard, OverviewSection, callsNote, callsTitle, cardLines, componentChips, entryLine, hiddenRootLines, linksIntoLibraries } from "@/sections/overview/OverviewSection";
import { endpointsGolden, fakeClient } from "@/test/apiFixtures";
import { archGolden, bandAnswer, fakeArchClient } from "@/test/architectureFixtures";
import { goldenStatus } from "@/test/fixtures";
import { cause, unreadPage } from "@/test/unreadFixtures";
import { craftedSummary, summaryGolden } from "@/test/schemaFixtures";
import { fakeSecurityClient, securityFixture } from "@/test/securityFixtures";
import notReadGolden from "../../../../internal/server/testdata/architecture-frameworks-not-read.golden.json";
import cliTiers from "../../../../internal/server/testdata/api-endpoints-cli-tier-all.golden.json";

afterEach(() => {
  window.localStorage.clear();
});

const OK: StatusView = { kind: "ok", status: goldenStatus("fresh") };

function ok<T>(data: T): RequestResult<T> {
  return { state: { kind: "ok", data }, retry: () => undefined };
}

function unread(causes: Cause[], asked: unknown[] = []): UnreadFetcher {
  return (p) => {
    asked.push(p);
    return Promise.resolve({ kind: "page", page: unreadPage(causes) });
  };
}

const CAUSES: Cause[] = [cause("route_paths", "100 routes show only part of their path", []), cause("formats", "444 files are in formats Graphvein doesn't read", [], { also: true })];

function emptyEndpoints(): EndpointsResponse {
  const r = endpointsGolden("api-endpoints-production");
  for (const t of r.transports) {
    t.endpoint_count = 0;
    t.calls = { ...t.calls, total: 0, by_status: {} };
    t.endpoints = [];
    t.roots = [];
  }
  return r;
}

function page(opts: { summary?: SchemaSummary; client?: Parameters<typeof OverviewSection>[0]["client"]; asked?: unknown[]; labels?: string | null; status?: StatusView } = {}) {
  return render(
    <LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: opts.labels ?? null, error: null })}>
      <OverviewSection
        status={opts.status ?? OK}
        summary={ok(opts.summary ?? summaryGolden("fixture"))}
        client={opts.client ?? fakeClient()}
        architectureClient={fakeArchClient("components")}
        unreadFetcher={unread(CAUSES, opts.asked)}
      />
    </LabelProvider>,
  );
}

describe("OverviewSection", () => {
  it("names the repository, its index time and extractor from the status", async () => {
    page();
    expect((await screen.findByTestId("overview-title")).textContent).toBe(goldenStatus("fresh").repository);
    expect(screen.getByTestId("overview-run").textContent).toContain(goldenStatus("fresh").extractor.current);
    // No file total or language line: no endpoint serves them (T061 Q1).
    expect(screen.getByTestId("overview-page").textContent).not.toMatch(/\d files ·.*indexed/);
  });

  it("lists the components on the default map, the libraries in its band and the hidden ones", async () => {
    page();
    const parts = await screen.findByTestId("overview-parts");
    await within(parts).findAllByTestId("overview-component");
    // Nine components are drawn as cards (seven libraries in the band, three hidden).
    expect(within(parts).getAllByTestId("overview-component")).toHaveLength(9);
    expect(parts.textContent).toContain("9 components on the map · 7 workspace libraries in the band · 3 links");
    expect(within(parts).getByTestId("overview-libraries").textContent).toContain("in the band below the cards");
    expect(within(parts).getByTestId("overview-libraries").textContent).toContain("7 packages");
    expect(within(parts).getByTestId("overview-libraries").textContent).toContain("2 edges in");
    // Libraries are on by default (T067): the note never says the map draws no line.
    const note = within(parts).getByTestId("overview-libraries-note").textContent;
    expect(note).toContain("2 in-process edges end in the workspace libraries (2 from web). The map draws them as lines into the libraries band below the cards. Libraries band");
    expect(note).not.toContain("no line");
    expect(note).not.toContain("folded");
    expect(within(parts).getByRole("link", { name: "Libraries band" }).getAttribute("href")).toBe("#/architecture");
    expect(parts.innerHTML).not.toContain("show=libraries");
    expect(within(parts).getByTestId("overview-hidden").textContent).toBe("Hidden on the map: tests 1 component · docs 1 component · configured 1 component");
  });

  it("lists only the lines between two cards, and a map whose lines all end in the band points to the band", async () => {
    const r = bandAnswer("pdfcraft");
    const band = buildMap(r, DEFAULT_SHOW, null).edges.filter((e) => e.band !== undefined);
    expect(band.length).toBeGreaterThan(0);
    expect(cardLines(r).every((e) => e.band === undefined)).toBe(true);
    // Every line of this answer ends in the band: no card-to-card line.
    const noCardLines = { ...r, links: r.links.filter((l) => band.some((e) => e.links.includes(l))) };
    expect(cardLines(noCardLines)).toEqual([]);
    render(
      <LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: null, error: null })}>
        <OverviewSection status={OK} summary={ok(summaryGolden("fixture"))} client={fakeClient()} architectureClient={{ ...fakeArchClient("components"), overview: () => Promise.resolve(noCardLines) }} unreadFetcher={unread(CAUSES)} />
      </LabelProvider>,
    );
    const note = await screen.findByTestId("overview-libraries-note");
    expect(note.textContent).not.toContain("no line");
    expect(screen.queryByTestId("overview-links")).toBeNull();
    const start = screen.getByTestId("overview-start");
    expect(within(start).getByRole("link", { name: "How the components use the libraries" }).getAttribute("href")).toBe("#/architecture");
    expect(start.textContent).toContain("the map's libraries band");
  });

  it("leads to Security with the first entry of its list, and has no line without its facts", async () => {
    const line = async (client: SecurityClient) => {
      const view = render(<OverviewSection status={OK} summary={ok(summaryGolden("fixture"))} client={fakeClient()} architectureClient={fakeArchClient("components")} unreadFetcher={unread(CAUSES)} securityClient={client} />);
      await screen.findByTestId("overview-transport-http");
      const el = screen.queryByTestId("overview-security");
      const out = el === null ? null : [el.textContent, el.querySelector("a")?.getAttribute("href")];
      view.unmount();
      return out;
    };
    expect(await line(fakeSecurityClient())).toEqual(["Security: 2 routes write to a table, and no login check was seen", "#/security"]);
    const with_ = (change: (o: Record<string, unknown>) => void) => fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture(change)) });
    expect(await line(with_((o) => { o.first = []; }))).toEqual(["Security: see what was read", "#/security"]);
    expect(await line(with_((o) => { o.known = false; }))).toBeNull();
    expect(await line(fakeSecurityClient([], { overview: () => Promise.reject(new Error("gone")) }))).toBeNull();
  });

  it("gives each transport its numbers and the empty ones one 'none found' line", async () => {
    page();
    const card = await screen.findByTestId("overview-transport-http");
    expect(card.textContent).toContain("9HTTP routes · express");
    expect(card.textContent).toContain("18client calls");
    expect(card.textContent).toContain("9linked to a route (50 %)");
    expect(card.textContent).toContain("5routes with no linked caller in production");
    expect(screen.getByTestId("overview-none-found").textContent).toBe("");
  });

  it("names the empty transports in the API page's words, where none found holds", async () => {
    const r = endpointsGolden("api-endpoints-production");
    const http = r.transports.find((t) => t.transport === "http");
    const rest = emptyEndpoints().transports.filter((t) => t.transport !== "http");
    if (http === undefined) throw new Error("no http transport");
    r.transports = [http, ...rest];
    page({ client: { ...fakeClient(), endpoints: () => Promise.resolve(r) } });
    const none = await screen.findByTestId("overview-none-found");
    expect(none.textContent).toMatch(/: none found in the indexed production files$/);
    expect(none.textContent).toContain("Tauri IPC");
  });

  it("says once that no interface was found in the indexed files, never 'in this repository'", async () => {
    page({ client: { ...fakeClient(), endpoints: () => Promise.resolve(emptyEndpoints()) } });
    const none = await screen.findByTestId("overview-no-interfaces");
    // The API page's sentence (T065), without its Include tests hint.
    expect(none.textContent).toBe("No HTTP routes or client calls, Tauri IPC commands or invoke sites or server actions or action uses found in the indexed production files.");
    expect(screen.getByTestId("overview-interfaces").textContent).not.toContain("in this repository");
  });

  it("says what found none does not mean, and a tool found but not read is 'not read yet'", async () => {
    page({ summary: craftedSummary({ found: "none", sets: 0, model_groups: 0, sources_read: ["migrations", "models"], unread_tools: [{ tool: "alembic", path: "migrations", marker: "alembic.ini", files: 119 }] }) });
    const data = await screen.findByTestId("overview-data");
    expect(data.textContent).toContain("No migration set or model table that Graphvein reads was found in the indexed files. This does not mean there is no database.");
    expect(within(data).getByTestId("overview-unread-tools").textContent).toBe("Alembic migrations (119 files): found, not read yet");
    expect(within(data).queryByTestId("overview-refused")).toBeNull();
  });

  it("names a model source found and refused 'found, not read' with its reason, as the Schema page does (T070)", async () => {
    page({
      summary: craftedSummary({
        found: "none",
        sets: 0,
        model_groups: 0,
        sources_read: ["migrations", "models"],
        unread_tools: [],
        refused_sources: [{ tool: "gorm", file: "go.mod", code: "schema_model_not_proven", message: "go.mod: GORM module example.com/app is not read: model/main.go:148: dialector not read" }],
      }),
    });
    const data = await screen.findByTestId("overview-data");
    expect(data.textContent).toContain("Graphvein found GORM models but did not read them.");
    expect(data.textContent).not.toContain("No migration set");
    expect(within(data).getByTestId("overview-refused").textContent).toBe("GORM models go.mod: found, not read (GORM module example.com/app is not read: model/main.go:148: dialector not read)");
  });

  it("says the counts are incomplete when the run has files it could not parse (T074)", async () => {
    const status = goldenStatus("fresh");
    status.index.parse_failed = 39;
    page({ status: { kind: "ok", status } });
    const notice = await screen.findByTestId("parse-failed-notice");
    expect(notice.textContent).toBe("Counts are incomplete: 39 files could not be parsed, so what they contain is missing. See Couldn't read");
    expect(within(notice).getByRole("link").getAttribute("href")).toBe("#/unread");
  });

  it("shows no parse notice for a run that parsed every file", async () => {
    page();
    await screen.findByTestId("overview-title");
    expect(screen.queryByTestId("parse-failed-notice")).toBeNull();
  });

  it("shows the rows of the couldn't-read page in its words, each a link to its row", async () => {
    const asked: unknown[] = [];
    page({ asked });
    const card = await screen.findByTestId("overview-unread");
    const row = await within(card).findByRole("link", { name: "100 routes show only part of their path" });
    expect(row.getAttribute("href")).toBe("#/unread?cause=route_paths");
    expect(within(card).getByRole("heading").textContent).toBe("What Graphvein couldn't read");
    expect(within(card).getByText("444 files are in formats Graphvein doesn't read")).toBeTruthy();
    expect(asked).toEqual([{ scope: "production", limit: 1 }]);
  });

  it("names at most five causes, those of 'Also not read' last, and links to the others", async () => {
    const seven = [cause("formats", "444 files are in formats Graphvein doesn't read", [], { also: true }), ...["a", "b", "c", "d", "e", "f"].map((id) => cause(id, `cause ${id}`, []))];
    render(<OverviewSection status={OK} summary={ok(summaryGolden("fixture"))} client={fakeClient()} architectureClient={fakeArchClient("components")} unreadFetcher={unread(seven)} />);
    const card = await screen.findByTestId("overview-unread");
    const more = await within(card).findByRole("link", { name: "and 2 more" });
    expect(more.getAttribute("href")).toBe("#/unread");
    expect(within(card).getAllByRole("listitem").map((x) => x.textContent)).toEqual(["cause a", "cause b", "cause c", "cause d", "cause e"]);
  });

  it("says in one sentence that nothing is missing", async () => {
    render(<OverviewSection status={OK} summary={ok(summaryGolden("fixture"))} client={fakeClient()} architectureClient={fakeArchClient("components")} unreadFetcher={unread([])} />);
    expect(await screen.findByText("Nothing is missing in routes, client calls, requests or responses.")).toBeTruthy();
  });

  it("asks the label question here until it is answered; a repository default hides it", async () => {
    const first = page();
    expect(await screen.findByTestId("labels-banner")).toBeTruthy();
    first.unmount();
    page({ labels: "technical" });
    await screen.findByTestId("overview-parts");
    expect(screen.queryByTestId("labels-banner")).toBeNull();
  });
});

describe("overview helpers", () => {
  it("linksIntoLibraries counts the links into folded libraries per source", () => {
    const r = archGolden("components");
    const into = linksIntoLibraries(r);
    expect(into.reduce((a, b) => a + b.count, 0)).toBe(r.libraries.links_in);
  });

  it("hiddenRootLines names the calls of a root whose component the map hides", () => {
    const t = endpointsGolden("api-endpoints-production").transports[0];
    if (t === undefined) throw new Error("no transport");
    t.roots = [{ root: "docs-site", manifest: null, total: 409, by_status: {}, repository_by_status: null }];
    expect(hiddenRootLines(t, archGolden("components"))).toEqual(["409 client calls from docs-site/, hidden on the map (docs)"]);
    expect(hiddenRootLines(t, null)).toEqual([]);
  });

  it("names the client calls through wrappers in both cards, so the parts add up to the total (T096 B)", () => {
    // owncast's numbers: 148 + 11 in ./ and 33 + 3 in web/ are the API
    // page's 195 client calls, 14 of them under Wrapper.
    const r = archGolden("components");
    const [server, web] = r.components;
    if (server === undefined || web === undefined) throw new Error("no components");
    server.counts = { ...server.counts, client_calls: 148, client_wrapper_calls: 11, wrapper_calls: 11 };
    web.counts = { ...web.counts, client_calls: 0, client_wrapper_calls: 3, wrapper_calls: 3 };
    const texts = (c: typeof server) => componentChips(c).map((x) => x.text);
    expect(texts(server)).toContain("148 client calls");
    expect(texts(server)).toContain("11 more through wrappers");
    expect(componentChips(server).find((x) => x.text === "11 more through wrappers")?.title).toContain("159 client calls in all");
    expect(texts(web)).toContain("3 client calls through wrappers");
    // IPC calls are not a Parts row's chip, wrapped or not.
    web.counts = { ...web.counts, ipc_calls: 2, ipc_wrapper_calls: 1 };
    expect(texts(web).some((x) => x.includes("IPC call"))).toBe(false);
    const t = endpointsGolden("api-endpoints-production").transports[0];
    if (t === undefined) throw new Error("no transport");
    t.calls = { ...t.calls, total: 195, by_status: { generated: 146, linked: 25, dynamic: 7, unmatched: 2, ambiguous: 1, wrapper: 14 } };
    expect(callsNote(t)).toBe("14 through wrappers");
    expect(callsTitle(t)).toContain("181 client calls and 14 inside a recognized wrapper");
    t.calls = { ...t.calls, by_status: { linked: 195 } };
    expect(callsNote(t)).toBeNull();
    expect(callsTitle(t)).toBeUndefined();
  });

  it("names the frameworks found, not read: routes and RPC in Interfaces, ORM in Data (T084)", async () => {
    const declared = { ...archGolden("components"), frameworks_not_read: parseNotRead(structuredClone(notReadGolden.production), "fnr") };
    render(
      <LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: null, error: null })}>
        <OverviewSection status={OK} summary={ok(summaryGolden("fixture"))} client={{ ...fakeClient(), endpoints: () => Promise.resolve(emptyEndpoints()) }} architectureClient={{ ...fakeArchClient("components"), overview: () => Promise.resolve(declared) }} unreadFetcher={unread(CAUSES)} />
      </LabelProvider>,
    );
    const interfaces = await screen.findByTestId("overview-interfaces");
    const lines = await within(interfaces).findByTestId("not-read-frameworks");
    expect(lines.textContent).toContain("Hono found in 2 manifests, not read");
    expect(lines.textContent).not.toContain("Mongoose");
    expect(within(lines).getByText("Hono found in 2 manifests, not read").getAttribute("title")).toContain("api/package.json, web/package.json");
    const data = within(screen.getByTestId("overview-data")).getByTestId("not-read-frameworks");
    expect(data.textContent).toBe(
      "Doctrine ORM found in 1 manifest, not readHibernate found in 1 manifest, not readMongoose found in 1 manifest, not readMyBatis found in 1 manifest, not readPeewee found in 1 manifest, not readSpring Data JPA found in 1 manifest, not read",
    );
  });

  it("shows no framework line for a repository that declares none (T084)", async () => {
    page();
    await screen.findByTestId("overview-transport-http");
    expect(screen.queryByTestId("not-read-frameworks")).toBeNull();
  });
});

// T104 EF rows EF-40 and EF-41 (docs/contract/claims/entry-points.md): the
// CLI and MCP transports of the plumbing fixture's goldens.
describe("Interfaces card: CLI commands and MCP tools (EF-40, EF-41, EF-42)", () => {
  function withEntries(): EndpointsResponse {
    const r = endpointsGolden("api-endpoints-production");
    r.entry_transports = [...endpointsGolden("api-endpoints-cli").entry_transports, ...endpointsGolden("api-endpoints-mcp").entry_transports];
    return r;
  }

  // EF-42: the call transports' lists read transports only; the CLI and
  // MCP rows have their own tabs and join the "All" list as facts
  // (EntryView.test.tsx, EF-100.., EF-125).
  it("parses the CLI and MCP transports apart from the call transports", () => {
    const cli = endpointsGolden("api-endpoints-cli");
    expect(cli.transports).toEqual([]);
    expect(cli.entry_transports.map((t) => t.transport)).toEqual(["cli"]);
    const rows = cli.entry_transports[0]?.endpoints ?? [];
    expect(rows.map((r) => r.name)).toEqual(["CLI", "CLI serve", "CLI serve api"]);
    const mcp = endpointsGolden("api-endpoints-mcp").entry_transports[0];
    expect(mcp?.endpoints[0]).toMatchObject({ transport: "mcp", tool: "search", read_only: true, destructive: null, served_names: ["docs_search"] });
    expect(TRANSPORT_LABEL.cli).toBe("CLI");
    expect(TRANSPORT_LABEL.mcp).toBe("MCP tools");
  });

  it("names the counts and frameworks, and says callers are not modelled", () => {
    const r = withEntries();
    // The root command is the program, not one of its commands (T104
    // review RG, D5).
    expect(r.entry_transports.map(entryLine)).toEqual(["program entry-tool with 2 commands (cobra)", "2 MCP tools (fastmcp, mcp_python)"]);
    render(<InterfacesCard request={ok(r)} arch={null} />);
    expect(screen.getByTestId("overview-entry-cli").textContent).toBe("program entry-tool with 2 commands (cobra)");
    expect(screen.getByTestId("overview-entry-points").textContent).toContain(ENTRY_CALLERS);
    expect(screen.getByTestId("overview-entry-points").textContent).not.toMatch(/never|linked/i);
  });

  it("EF-41: counts fact records only and adds the inferred ones apart", () => {
    const r = parseEndpoints(structuredClone(cliTiers));
    const cli = r.entry_transports[0];
    if (cli === undefined) throw new Error("no CLI summary");
    expect(entryLine(cli)).toBe("program entry-tool with 2 commands (cobra), 1 with inferred details + 2 inferred (assumptions shown)");
    // Several programs are counted; rows without a proven root count as
    // commands.
    const two = { ...cli, fact_count: cli.fact_count + 1, endpoints: [...cli.endpoints, { ...cli.endpoints[0], id: "x", program: "other" } as (typeof cli.endpoints)[number]] };
    expect(entryLine(two)).toBe("2 programs with 2 commands (cobra), 1 with inferred details + 2 inferred (assumptions shown)");
    const noRoot = { ...cli, fact_count: 2, refined_count: 0, endpoints: cli.endpoints.filter((e) => e.transport === "cli" && e.path.length > 0) };
    expect(entryLine(noRoot)).toBe("2 command-line commands (cobra) + 2 inferred (assumptions shown)");
    const onlyInferred = { ...cli, fact_count: 0, endpoints: cli.endpoints.filter((e) => e.tier !== "fact") };
    expect(entryLine(onlyInferred)).toBe("2 inferred command-line commands (assumptions shown)");
    render(<InterfacesCard request={ok({ ...endpointsGolden("api-endpoints-production"), entry_transports: [onlyInferred] })} arch={null} />);
    expect(screen.getByTestId("overview-entry-cli").textContent).toBe("2 inferred command-line commands (assumptions shown)");
    // A program whose only inferred record is its root (a root-only
    // program such as mmdc) is named alone, never "with 0 inferred
    // commands".
    const root = cli.endpoints.find((e) => e.transport === "cli" && e.path.length === 0);
    if (root === undefined) throw new Error("no root row");
    const rootOnly = { ...cli, fact_count: 0, inferred_count: 1, refined_count: 0, endpoints: [{ ...root, tier: "inferred" as const, program: "mmdc" }] };
    expect(entryLine(rootOnly)).toBe("program mmdc (inferred, assumptions shown)");
    // Beside fact records, an inferred root alone is "+ 1 inferred program".
    const besideFacts = { ...noRoot, inferred_count: 1, endpoints: [...noRoot.endpoints.filter((e) => e.tier === "fact"), { ...root, tier: "inferred" as const }] };
    expect(entryLine(besideFacts)).toBe("2 command-line commands (cobra) + 1 inferred program (assumptions shown)");
  });

  it("shows nothing for transports with no command or tool", () => {
    render(<InterfacesCard request={ok(endpointsGolden("api-endpoints-production"))} arch={null} />);
    expect(screen.queryByTestId("overview-entry-points")).toBeNull();
  });
});
