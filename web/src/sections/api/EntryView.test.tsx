// The API page's CLI and MCP tools tabs and "Shares code with" (T104,
// rows EF-100..EF-126 of docs/contract/claims/entry-points.md, "API page
// rows"; TestEntryServerRows checks that every row is named here). The
// data are the Go server's goldens of the synthetic tiered and shared
// records (internal/server/testdata), so the tests parse what the server
// sends.
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import cliAll from "../../../../internal/server/testdata/api-endpoints-cli-tier-all.golden.json";
import cliMixed from "../../../../internal/server/testdata/api-endpoints-cli-mixed.golden.json";
import mcpFacts from "../../../../internal/server/testdata/api-endpoints-mcp.golden.json";
import mcpInferred from "../../../../internal/server/testdata/api-endpoints-mcp-tier-inferred.golden.json";
import cliInferredDetail from "../../../../internal/server/testdata/api-endpoint-cli-inferred.golden.json";
import mcpRefinedDetail from "../../../../internal/server/testdata/api-endpoint-mcp-refined.golden.json";
import sharesInferred from "../../../../internal/server/testdata/api-endpoint-shares-inferred.golden.json";
import sharesRoute from "../../../../internal/server/testdata/api-endpoint-shares-route.golden.json";
import { parseEndpointDetail, parseEndpoints, type EndpointParams, type EntrySummary } from "@/api/endpoints";
import { parseEntryDetail, type EntryClient } from "@/api/entryPoints";
import { EntryDetailView, EntryView, NO_FACT_TIER_NOTE, partNote } from "@/sections/api/EntryView";
import { ENTRY_LAYOUT_KEY } from "@/sections/api/entryParts";
import { apiHash, DEFAULT_PARAMS, parseApiParams } from "@/sections/api/params";
import { SharesCodeSection } from "@/sections/api/SharesCode";
import { Toolbar } from "@/sections/api/Toolbar";
import { EndpointList } from "@/sections/api/EndpointList";
import { ApiSection } from "@/sections/api/ApiSection";
import { endpointsGolden, fakeClient } from "@/test/apiFixtures";
import { goldenStatus } from "@/test/fixtures";

function summaryOf(golden: unknown): { s: EntrySummary; assumptions: ReturnType<typeof parseEndpoints>["assumptions"]; premise: ReturnType<typeof parseEndpoints>["premise"] } {
  const r = parseEndpoints(structuredClone(golden));
  const s = r.entry_transports[0];
  if (s === undefined) throw new Error("no entry transport in the golden");
  return { s, assumptions: r.assumptions, premise: r.premise };
}

// A mixed repository whose Rust code no family read (as before the Rust
// family merged, ADR 0103 Revision 6): the fields the summary carries
// while a language of the repository is not read (row EF-36). With every
// family's language read the goldens carry none, so the tests of the
// partial presentation add them.
function withPartial(golden: unknown): unknown {
  const g = structuredClone(golden) as { transports: Record<string, unknown>[] };
  const t = g.transports[0];
  if (t === undefined) throw new Error("no transport in the golden");
  t.languages_read = ["go", "python", "typescript"];
  t.languages_not_read = ["rust"];
  t.partial = "CLI commands are read in Go and Python and TypeScript and JavaScript code only: this repository's Rust code is not read for them, so the list may be incomplete";
  return g;
}

const noClient: EntryClient = { entry: () => new Promise(() => undefined) };

function renderView(golden: unknown, sub: "facts" | "inferred" = "facts", onSub = vi.fn(), client: EntryClient = noClient, selected: string | null = null) {
  const { s, assumptions, premise } = summaryOf(golden);
  return render(
    <EntryView summary={s} assumptions={assumptions} premise={premise} scope="production" root={null} sub={sub} onSub={onSub} selected={selected} onSelect={vi.fn()} reload={0} client={client} />,
  );
}

afterEach(() => {
  window.localStorage.clear();
});

/** marker is a row's marker icon of one kind (T117 A'), or null. */
function marker(row: Element, kind: string): Element | null {
  return row.querySelector(`[data-marker="${kind}"]`);
}

describe("CLI and MCP tools tabs", () => {
  it("EF-100: a tab per listed transport with the fact count and +M inferred", () => {
    const { s } = summaryOf(cliAll);
    render(
      <Toolbar transports={[]} entries={[s]} transport="cli" onTransport={vi.fn()} tests={false} onTests={vi.fn()} root={null} onRoot={vi.fn()} roots={[]} finishedAt={null} scope="production" />,
    );
    const tab = screen.getByRole("button", { name: /CLI/ });
    expect(tab.getAttribute("aria-pressed")).toBe("true");
    expect(tab.textContent).toBe("CLI3· 1 with inferred details+2");
    expect(tab.getAttribute("title")).toContain("3 fact (1 with inferred details, shown apart), 2 inferred");
    expect(screen.getByTestId("tab-refined-cli").textContent).toBe("· 1 with inferred details");
    expect(screen.getByTestId("tab-inferred-cli").textContent).toBe("+2");
  });

  it("EF-101: the strip counts facts, names inferred apart and says callers are not modelled", () => {
    renderView(cliAll);
    const strip = screen.getByTestId("strip-cli");
    // The root is the program, not one of its commands (RG2 D1, as the
    // Overview's line and the API's program_count).
    expect(within(strip).getByTestId("strip-count-cli").textContent).toBe("program entry-tool with 2 commands Cobra");
    expect(within(strip).getByTestId("strip-inferred-cli").textContent).toBe("+ 2 inferred (assumptions shown)");
    // One program: its group legend counts the inferred details and the
    // flags, so the strip does not repeat them (T117 A').
    expect(within(strip).queryByTestId("strip-refined-cli")).toBeNull();
    expect(strip.textContent).not.toContain("hidden");
    expect(within(strip).getByTestId("strip-count-cli").getAttribute("title")).toContain("callers not modelled: invoked from outside the repository");
    expect(strip.textContent).not.toMatch(/never called/);
    expect(within(strip).queryByTestId("strip-partial-cli")).toBeNull();
  });

  it("EF-128: the strip states the standing premise once, under the tab header, for fact and inferred records alike", () => {
    renderView(cliAll);
    const strip = screen.getByTestId("strip-cli");
    // One line (T117 A'): the short form and the id; the full sentence in
    // its tooltip and its details.
    const premise = within(strip).getByTestId("strip-premise-cli");
    const summary = premise.querySelector("summary");
    expect(summary?.textContent).toBe("Assumes the program is valid for its runtime (EP-1)");
    expect(summary?.getAttribute("title")).toContain(
      "Assumes the committed program is valid for the runtime that starts it: it parses, its modules resolve and load, and its build and launch options are valid.",
    );
    expect(premise.textContent).toContain("its build and launch options are valid.");
    expect(screen.getAllByText(/Assumes the committed program is valid/)).toHaveLength(1);
    expect(screen.getAllByTestId("entry-row").every((r) => !r.textContent.includes("EP-1"))).toBe(true);
  });

  it("EF-101: a mixed repository's strip says which code its list leaves out (EF-36)", () => {
    renderView(withPartial(cliMixed));
    const partial = within(screen.getByTestId("strip-cli")).getByTestId("strip-partial-cli");
    expect(partial.textContent).toBe(
      "CLI commands are read in Go and Python and TypeScript and JavaScript code only: this repository's Rust code is not read for them, so the list may be incomplete.",
    );
  });

  it("EF-102: Facts by default lists fact rows only; the sub-tab is in the hash", () => {
    const onSub = vi.fn();
    renderView(cliAll, "facts", onSub);
    const rows = screen.getAllByTestId("entry-row");
    expect(rows.map((r) => r.getAttribute("data-tier"))).toEqual(["fact", "fact", "fact"]);
    expect(screen.getByTestId("sub-facts").getAttribute("aria-selected")).toBe("true");
    fireEvent.click(screen.getByTestId("sub-inferred"));
    expect(onSub).toHaveBeenCalledWith("inferred");
    // The legend's "see Inferred" opens the sub-tab too.
    onSub.mockClear();
    fireEvent.click(screen.getByTestId("legend-see-inferred"));
    expect(onSub).toHaveBeenCalledWith("inferred");
    const hash = apiHash({ ...DEFAULT_PARAMS, transport: "cli", sub: "inferred" });
    expect(hash).toBe("#/api?transport=cli&sub=inferred");
    expect(parseApiParams(hash).sub).toBe("inferred");
    expect(apiHash({ ...DEFAULT_PARAMS, transport: "cli" })).toBe("#/api?transport=cli");
  });

  it("EF-102: the sub-tabs carry no note; each group's legend says what its rows hold", () => {
    renderView(cliAll);
    expect(screen.queryByText(/see Inferred\.$/)).toBeNull();
    const legend = within(screen.getAllByTestId("fact-group")[0] as HTMLElement).getByTestId("marker-legend");
    expect(legend.textContent).toContain("more known if an assumption holds · 1");
    expect(legend.textContent).toContain("hidden from --help · 1 of 2");
    cleanup();
    renderView(cliAll, "inferred");
    expect(screen.queryByText("Everything here holds only under the assumptions it names.")).toBeNull();
    expect(screen.getAllByTestId("inferred-group-header")[0]?.textContent).toContain("Holds if");
  });

  it("EF-103: the Inferred sub-tab groups by evidence band, the weakest last, then by assumption", () => {
    renderView(cliAll, "inferred");
    // Developer decision 2026-12-08: each band is its own group.
    const bands = screen.getAllByTestId("evidence-band");
    expect(bands.map((b) => b.getAttribute("data-evidence"))).toEqual(["checked", "limited", "unchecked"]);
    expect(within(bands[0] as HTMLElement).getByTestId("evidence-band-header").textContent).toContain("Checked on real code");
    expect(within(bands[1] as HTMLElement).getByTestId("evidence-band-header").textContent).toContain("Limited evidence");
    expect(within(bands[2] as HTMLElement).getByTestId("evidence-band-header").textContent).toContain("Not yet checked on real code");
    const groups = screen.getAllByTestId("inferred-group");
    expect(groups.map((g) => g.getAttribute("data-assumption"))).toEqual(["EA-5", "EA-3", "EA-2"]);
    const last = groups[2] as HTMLElement;
    expect(last.textContent).toContain("Holds if library version as read");
    expect(within(last).getByTestId("group-assumption-text").textContent).toContain("The library code the program is built with (installed, vendored or replaced) behaves like the release that was read");
    expect(screen.getAllByTestId("entry-row").every((r) => r.getAttribute("data-tier") === "inferred")).toBe(true);
  });

  it("EF-104: the combined list puts the inferred group under the facts and is remembered", () => {
    renderView(cliAll);
    const sw = screen.getByTestId("layout-switch");
    expect(sw.getAttribute("aria-pressed")).toBe("false");
    fireEvent.click(sw);
    expect(window.localStorage.getItem(ENTRY_LAYOUT_KEY)).toBe("combined");
    expect(screen.getByTestId("layout-switch").getAttribute("aria-pressed")).toBe("true");
    const box = screen.getByTestId("entry-rows");
    const header = within(box).getByTestId("inferred-header");
    expect(header.textContent).toContain("Inferred: holds if …");
    const tiers = within(box)
      .getAllByTestId("entry-row")
      .map((r) => r.getAttribute("data-tier"));
    expect(tiers).toEqual(["fact", "fact", "fact", "inferred", "inferred"]);
    expect(screen.queryByTestId("sub-facts")).toBeNull();
  });

  it("EF-105: a command row is a tree row with aliases, flags in words and its handler", () => {
    renderView(cliAll);
    const group = screen.getAllByTestId("fact-group")[0] as HTMLElement;
    expect(group.textContent).toContain("program entry-tool");
    // Three rows, the root and two commands: the header counts 2 (RG2 D1).
    expect(group.textContent).toContain("2 commands");
    const rows = within(group).getAllByTestId("entry-row");
    expect(rows.map((r) => r.style.paddingLeft)).toEqual(["12px", "28px", "44px"]);
    const serve = rows[1] as HTMLElement;
    expect(serve.textContent).toContain("serve");
    expect(serve.textContent).toContain("(s)");
    expect(serve.textContent).toContain("runServe()");
    // Flags are markers (T117 A'): an icon with the full text as its
    // accessible name, in the list's fixed column.
    const api = rows[2] as HTMLElement;
    expect(marker(api, "hidden")?.getAttribute("aria-label")).toContain("Hidden: registered but left out of the program's help");
    expect(marker(api, "conditional")?.getAttribute("aria-label")).toContain("Conditional");
    // A row without a marker the list uses keeps an empty slot.
    expect(serve.querySelector('[data-marker-gap="hidden"]')).not.toBeNull();
    expect(within(serve).getAllByTestId("marker-slots")[0]?.children.length).toBe(within(api).getAllByTestId("marker-slots")[0]?.children.length);
  });

  it("EF-106: a tool row is grouped by server file with its title and stored hints", () => {
    renderView(mcpFacts);
    const group = screen.getAllByTestId("fact-group")[0] as HTMLElement;
    expect(group.textContent).toContain("server file py/entry_py/server.py");
    const rows = within(group).getAllByTestId("entry-row");
    expect(rows[0]?.textContent).toContain("search");
    expect(rows[0]?.textContent).toContain("Search");
    expect(marker(rows[0] as HTMLElement, "read_only")?.getAttribute("aria-label")).toContain("Read-only hint");
    expect(marker(rows[1] as HTMLElement, "destructive")?.getAttribute("aria-label")).toContain("Destructive hint");
    expect(marker(rows[1] as HTMLElement, "runtime_changed")?.getAttribute("aria-label")).toContain("Changed at run time");
  });

  it("EF-107: an inferred row has one assumption chip with the texts in its tooltip", () => {
    renderView(cliAll, "inferred");
    const exportRow = screen.getAllByTestId("entry-row").find((r) => r.textContent.includes("entry-tool export")) as HTMLElement;
    const exportMark = marker(exportRow, "assumption");
    expect(exportMark?.getAttribute("aria-label")).toContain("EA-6: Nothing outside the repository changes the program's arguments");
    expect(exportMark?.getAttribute("aria-label")).toMatch(/^Holds only if:/);
    expect(exportRow.getAttribute("data-tier")).toBe("inferred");
    const mcp = summaryOf(mcpInferred);
    expect(mcp.s.endpoints.map((r) => r.tier)).toEqual(["inferred", "inferred"]);
    // Row EF-18: an inferred answer's refinement row is read as the
    // details of its fact record.
    expect(mcp.s.endpoints.map((r) => r.refines !== null)).toEqual([false, true]);
    expect(mcp.s.endpoints[1]?.refinement?.adds).toEqual({ handler: "function", handler_identity: "function:py/entry_py/server.py#search" });
  });

  it("EF-127: a fact row with inferred details keeps its fact text and shows a marker", () => {
    renderView(cliAll);
    const api = screen.getAllByTestId("entry-row").find((r) => r.getAttribute("data-entry")?.endsWith("CLI%20serve%20api")) as HTMLElement;
    expect(api.getAttribute("data-tier")).toBe("fact");
    // The fact parts as the fact tier states them: still conditional.
    expect(marker(api, "conditional")).not.toBeNull();
    expect(marker(api, "refined")?.getAttribute("aria-label")).toContain("always registered");
    expect(marker(api, "assumption")).toBeNull();
    expect(screen.queryByTestId("refinement-row")).toBeNull();
  });

  it("EF-127: each band of the Inferred sub-tab has the details of fact records apart from the inferred-only records", () => {
    renderView(cliAll, "inferred");
    const parts = screen.getAllByTestId("inferred-part");
    expect(parts.map((p) => p.getAttribute("data-part"))).toEqual(["refined", "only", "only"]);
    expect(within(parts[0] as HTMLElement).getByTestId("inferred-part-header").textContent).toContain("Inferred details of fact records");
    expect(within(parts[1] as HTMLElement).getByTestId("inferred-part-header").textContent).toContain("Inferred only");
    const refined = within(parts[0] as HTMLElement).getByTestId("refinement-row");
    expect(refined.textContent).toContain("entry-tool serve api");
    expect(within(refined).getByTestId("refinement-words").textContent).toBe("always registered");
    expect(marker(refined, "assumption")?.getAttribute("aria-label")).toContain("EA-5");
  });

  it("EF-127: the inferred-only note of a language without a fact tier says how its records are shown", () => {
    // TypeScript, JavaScript and Python have no fact tier (developer
    // decision 2026-12-10): their records are not ones the fact tier left
    // out.
    for (const framework of ["commander", "typer"]) {
      const ts = structuredClone(cliAll) as { transports: { endpoints: { framework: string | null }[] }[] };
      for (const e of ts.transports[0]?.endpoints ?? []) e.framework = framework;
      renderView(ts, "inferred");
      const only = screen.getAllByTestId("inferred-part").filter((p) => p.getAttribute("data-part") === "only");
      expect(only.length).toBeGreaterThan(0);
      for (const p of only) {
        const note = within(p).getByTestId("inferred-part-header").textContent;
        expect(note).toContain(NO_FACT_TIER_NOTE);
        expect(note).not.toContain("does not claim these at all");
      }
      cleanup();
    }
    // Go records keep the fact tier's note.
    renderView(cliAll, "inferred");
    for (const p of screen.getAllByTestId("inferred-part").filter((x) => x.getAttribute("data-part") === "only")) {
      expect(within(p).getByTestId("inferred-part-header").textContent).toContain("Each of these holds only under its assumptions.");
    }
  });

  it("EF-127: a part mixing both kinds of inferred-only records gives both notes", () => {
    const { s } = summaryOf(cliAll);
    const rows = s.endpoints.filter((r) => r.tier !== "fact" && r.refines === null);
    const items = rows.map((r, i) => ({ row: i === 0 && r.transport === "cli" ? { ...r, framework: "yargs" } : r, ref: null }));
    expect(partNote("only", items)).toBe(`Each of these holds only under its assumptions. ${NO_FACT_TIER_NOTE}`);
    expect(partNote("only", items.slice(0, 1))).toBe(NO_FACT_TIER_NOTE);
    expect(partNote("only", items.slice(1))).toBe("Each of these holds only under its assumptions.");
  });

  it("EF-127: the combined list shows a fact row's inferred details beneath it", () => {
    window.localStorage.setItem(ENTRY_LAYOUT_KEY, "combined");
    renderView(cliAll);
    const box = screen.getByTestId("entry-rows");
    const order = [...box.querySelectorAll("[data-testid='entry-row'],[data-testid='refinement-row']")].map((e) => e.getAttribute("data-testid"));
    expect(order).toEqual(["entry-row", "entry-row", "entry-row", "refinement-row", "entry-row", "entry-row"]);
    expect(within(box).getByTestId("refinement-row").textContent).toContain("↳ inferred");
  });

  it("EF-127: the detail of a fact record with inferred details shows the fact parts, then the Inferred box", () => {
    const d = parseEntryDetail(structuredClone(mcpRefinedDetail));
    expect(d.tier).toBe("fact");
    render(<EntryDetailView d={d} depth={null} raised={false} />);
    expect(screen.queryByTestId("inferred-badge")).toBeNull();
    expect(screen.queryByTestId("tier-box")).toBeNull();
    const box = screen.getByTestId("refinement-box");
    expect(within(box).getByTestId("refinement-adds").textContent).toBe("Adds: handler search()");
    expect(within(box).getByTestId("inferred-handler-link").textContent).toBe("search()");
    expect(within(box).getByTestId("refinement-assumption-text").textContent).toContain("The committed program starts");
    expect(within(box).getByTestId("refinement-evidence").textContent).toBe("Evidence: limited evidence: checked on 13 claims · confidence 0.9");
    // The fact part is the fact record's: its handler is not proven.
    expect(screen.getByText("named but not proven")).toBeTruthy();
  });

  it("EF-110: the detail of an inferred record states its tier and assumptions first", () => {
    const d = parseEntryDetail(structuredClone(cliInferredDetail));
    render(<EntryDetailView d={d} depth={null} raised={false} />);
    expect(screen.getByTestId("inferred-badge").textContent).toBe("inferred");
    const box = screen.getByTestId("tier-box");
    expect(box.textContent).toContain("Inferred: holds only if");
    expect(within(box).getByTestId("assumption-text").textContent).toBe("The committed program starts: its own startup code and the library's checks at startup run without error.");
    expect(box.textContent).toContain("Not part of the fact list or its counts.");
    // Row EF-17: the evidence band in words.
    expect(within(box).getByTestId("evidence-detail").textContent).toBe("Evidence: limited evidence: checked on 6 claims");
    const detail = screen.getByTestId("entry-detail");
    expect(detail.textContent.indexOf("Inferred: holds only if")).toBeLessThan(detail.textContent.indexOf("Program"));
  });

  it("keeps the place and its buttons together on one line that does not wrap", () => {
    const d = parseEntryDetail(structuredClone(cliInferredDetail));
    render(<EntryDetailView d={d} depth={null} raised={false} />);
    const place = screen.getByTestId("entry-place");
    expect(place.className).not.toContain("flex-wrap");
    expect(within(place).getByTestId("path-tail").textContent).toBe(`${d.endpoint.file}:${String(d.endpoint.span?.start_line)}`);
    expect(place.querySelector("button")).not.toBeNull();
    // The title of the place names the whole path.
    expect(place.querySelector("[title]")?.getAttribute("title")).toBe(d.endpoint.file);
  });

  it("EF-111: the detail's facts, the handler as may be handled by, callers not modelled", () => {
    const d = parseEntryDetail(structuredClone(cliInferredDetail));
    render(<EntryDetailView d={d} depth={null} raised={false} />);
    const detail = screen.getByTestId("entry-detail");
    expect(detail.textContent).toContain("Programentry-tool");
    expect(detail.textContent).toContain("Pathserve debug");
    expect(screen.getByTestId("handler-link").textContent).toBe("runServe()");
    expect(detail.textContent).toContain("may be handled by");
    expect(screen.getByTestId("entry-callers").textContent).toContain("not modelled");
  });
});

describe("Shares code with", () => {
  const route = parseEndpointDetail(structuredClone(sharesRoute));
  const depth = { depth: 6, source: "default" as const, saved: true, choose: vi.fn() };
  const openLine = () => {
    fireEvent.click(screen.getByTestId("shares-line"));
  };

  it("is one closed line with the count and the first entry; the choice is kept", () => {
    const { unmount } = render(<SharesCodeSection shares={route.shares_code} self="route" depth={depth} raised={false} />);
    const line = screen.getByTestId("shares-line");
    expect(line.getAttribute("aria-expanded")).toBe("false");
    expect(line.textContent).toBe("Shares code with 3 entry pointsfirst: docs-tool docs find");
    expect(screen.queryByTestId("share-entry")).toBeNull();
    openLine();
    expect(screen.getAllByTestId("share-entry")).toHaveLength(3);
    unmount();
    render(<SharesCodeSection shares={route.shares_code} self="route" depth={depth} raised={false} />);
    expect(screen.getByTestId("shares-line").getAttribute("aria-expanded")).toBe("true");
  });

  it("EF-120: each entry with its kind, name, first shared function and steps", () => {
    render(<SharesCodeSection shares={route.shares_code} self="route" depth={depth} raised={false} />);
    openLine();
    const entries = screen.getAllByTestId("share-entry");
    expect(entries.map((e) => e.getAttribute("data-entry"))).toEqual([
      "cli_command:main.go#CLI%20docs%20find",
      "cli_command:main.go#CLI%20docs%20search",
      "mcp_tool:main.go#TOOL%20search_docs",
    ]);
    // Names as the CLI and MCP tabs show them, never "CLI …" / "TOOL …".
    expect(route.shares_code?.entries.map((e) => e.name)).toEqual(["docs-tool docs find", "docs-tool docs search", "search_docs"]);
    for (const e of entries) expect(e.textContent).not.toMatch(/\b(CLI docs|TOOL )/);
    const tool = entries[2] as HTMLElement;
    expect(tool.textContent).toContain("MCP tool");
    expect(marker(tool, "shares")?.getAttribute("aria-label")).toContain("every step is a stored fact");
    // The second line, unless every entry has the same one (then the
    // legend says it once and the rows carry the info marker).
    const line = tool.textContent.includes("first shared function") ? tool.textContent : (marker(tool, "shared_detail")?.getAttribute("aria-label") ?? "");
    expect(line).toContain("first shared function search()");
    expect(line).toContain("2 steps from this route, 2 steps from it");
  });

  it("EF-121: an inferred entry is dashed, italic, may share and carries its chip; fact entries are neither", () => {
    render(<SharesCodeSection shares={route.shares_code} self="route" depth={depth} raised={false} />);
    openLine();
    const [inferred, ...facts] = screen.getAllByTestId("share-entry");
    expect(inferred?.getAttribute("data-tier")).toBe("inferred");
    expect(inferred?.className).toContain("border-dashed");
    expect(marker(inferred as HTMLElement, "may_share")?.getAttribute("aria-label")).toMatch(/^may share: inferred/);
    expect(inferred?.querySelector(".italic")?.textContent).toBe("docs-tool docs find");
    expect(marker(inferred as HTMLElement, "assumption")?.getAttribute("aria-label")).toContain("EA-3");
    for (const f of facts) {
      expect(f.className).not.toContain("border-dashed");
      expect(f.querySelector(".italic")).toBeNull();
      expect(marker(f, "assumption")).toBeNull();
    }
    expect(screen.queryByTestId("shares-self-inferred")).toBeNull();
  });

  it("EF-121: from an inferred command, its assumptions are stated once and no fact entry carries them", () => {
    const d = parseEntryDetail(structuredClone(sharesInferred));
    expect(d.shares_code?.entries.every((e) => e.tier === "inferred")).toBe(true);
    render(<SharesCodeSection shares={d.shares_code} self="command" selfAssumptions={d.assumptions} depth={depth} raised={false} />);
    openLine();
    expect(screen.getByTestId("shares-self-inferred").textContent).toBe(
      "This command is inferred, so each entry below may share code with it: holds if startup checks pass EA-3",
    );
    const entries = screen.getAllByTestId("share-entry");
    expect(entries.map((e) => e.getAttribute("data-entry-tier"))).toEqual(["fact", "fact", "fact"]);
    for (const e of entries) {
      expect(marker(e, "may_share")).not.toBeNull();
      expect(e.className).not.toContain("border-dashed");
      expect(e.querySelector(".italic")).toBeNull();
      expect(marker(e, "assumption")).toBeNull();
    }
    expect(entries[0]?.textContent).toContain("ANY /docs/search");
  });

  it("EF-122: no entry is never 'shares no code'", () => {
    const empty = { depth: 1, capped: false, note: "", entries: [] };
    render(<SharesCodeSection shares={empty} self="tool" depth={depth} raised={false} />);
    expect(screen.getByTestId("shares-none").textContent).toBe("No shared code found");
    expect(marker(screen.getByTestId("shares-section"), "unknown")?.getAttribute("aria-label")).toBe(
      "Graphvein found no other entry point within 1 call. It doesn't follow calls it could not link, so there may be some.",
    );
  });

  it("EF-123: the footer names the depth, its source and where to change it; Show more raises it", () => {
    const onMore = vi.fn();
    const { rerender } = render(<SharesCodeSection shares={route.shares_code} self="route" depth={depth} raised={false} onMore={onMore} />);
    openLine();
    const footer = screen.getByTestId("shares-footer");
    expect(footer.textContent).toContain("They run code that this route runs too, within 6 calls.");
    const note = () => marker(screen.getByTestId("shares-footer"), "unknown")?.getAttribute("aria-label");
    expect(note()).toContain("Graphvein doesn't follow calls it could not link, so there may be more.");
    expect(note()).toContain("Depth 6 of 10 (the built-in default); change it in Settings › Chain depth");
    fireEvent.click(screen.getByTestId("shares-more"));
    expect(onMore).toHaveBeenCalled();
    rerender(<SharesCodeSection shares={{ ...(route.shares_code ?? { capped: false, note: "", entries: [] }), depth: 10 }} self="route" depth={depth} raised onMore={onMore} />);
    expect(note()).toContain("Depth 10 of 10 (raised for this view)");
    expect(screen.queryByTestId("shares-more")).toBeNull();
  });

  it("EF-124: the detail is asked with the applied chain depth", async () => {
    const asked: EndpointParams[] = [];
    const client: EntryClient = {
      entry: (p) => {
        asked.push(p);
        return Promise.resolve(parseEntryDetail(structuredClone(cliInferredDetail)));
      },
    };
    const { s } = summaryOf(cliAll);
    const id = s.endpoints.find((r) => r.tier === "inferred" && r.transport === "cli" && r.path.join(" ") === "serve debug")?.id ?? "";
    await act(async () => {
      renderView(cliAll, "inferred", vi.fn(), client, id);
      await Promise.resolve();
    });
    expect(asked[0]?.depth).toBe(6);
    expect(await screen.findByTestId("entry-detail")).toBeTruthy();
  });
});

function toolbar(entries: EntrySummary[], transports = endpointsGolden("api-endpoints-production").transports, transport: "all" | "cli" | "mcp" = "all") {
  return render(
    <Toolbar transports={transports} entries={entries} transport={transport} onTransport={vi.fn()} tests={false} onTests={vi.fn()} root={null} onRoot={vi.fn()} roots={[]} finishedAt={null} scope="production" />,
  );
}

/** emptied is a summary with no record left, or only its inferred ones. */
function emptied(s: EntrySummary, keepInferred = false): EntrySummary {
  const endpoints = keepInferred ? s.endpoints.filter((r) => r.tier !== "fact") : [];
  return { ...s, endpoints, endpoint_count: endpoints.length, fact_count: 0, inferred_count: endpoints.length };
}

describe("All tab and empty CLI and MCP tabs", () => {
  it("EF-125: All counts the call endpoints and the CLI and MCP facts, the inferred as +M", () => {
    const { s } = summaryOf(cliAll);
    const mcp = summaryOf(mcpFacts).s;
    const calls = endpointsGolden("api-endpoints-production").transports;
    const n = calls.reduce((k, t) => k + t.endpoint_count, 0);
    toolbar([s, mcp], calls);
    const all = screen.getByRole("button", { name: /^All/ });
    expect(all.textContent).toBe(`All${String(n + 3 + mcp.fact_count)}+2`);
    expect(screen.getByTestId("tab-inferred-all").textContent).toBe("+2");
    expect(all.getAttribute("title")).toContain("2 inferred");
  });

  it("EF-125: with no route the All count is the commands', never 0", () => {
    const { s } = summaryOf(cliAll);
    toolbar([s], []);
    expect(screen.getByRole("button", { name: /^All/ }).textContent).toBe("All3+2");
    // Nothing found while code is not read: no bare 0 on All.
    const mixed = emptied(summaryOf(withPartial(cliMixed)).s);
    cleanup();
    toolbar([mixed], []);
    const all = screen.getByRole("button", { name: /^All/ });
    expect(all.textContent).toBe("All");
    expect(all.getAttribute("title")).toContain("is not read for them");
  });

  it("EF-125: the All list shows the CLI and MCP fact rows after the call transports, never the inferred ones", () => {
    const { s } = summaryOf(cliAll);
    const mcp = summaryOf(mcpFacts).s;
    const http = endpointsGolden("api-endpoints-production").transports.filter((t) => t.transport === "http");
    render(<EndpointList transports={http} entries={[s, mcp]} repository="entry" scope="production" query="" onQuery={vi.fn()} selected={null} onSelect={vi.fn()} />);
    const rows = screen.getAllByTestId("all-entry-row");
    expect(rows).toHaveLength(3 + mcp.fact_count);
    expect(rows.map((r) => r.getAttribute("title")).slice(0, 3)).toEqual(s.endpoints.filter((r) => r.tier === "fact").map((r) => (r.transport === "cli" ? [r.program ?? "", ...r.path].filter((x) => x !== "").join(" ") || r.name : r.name)));
    const head = screen.getAllByTestId("entry-group-cli")[0] as HTMLElement;
    expect(head.textContent).toContain("3 commands");
    expect(head.textContent).toContain("callers not modelled");
    expect(within(head).getByTestId("entry-group-inferred-cli").textContent).toBe("+2 inferred on the CLI tab");
    expect(screen.getAllByRole("option").map((o) => o.getAttribute("aria-label")).filter((l) => l?.startsWith("CLI ")).every((l) => l?.endsWith("callers not modelled"))).toBe(true);
    // The calls come first.
    const options = screen.getAllByRole("option");
    expect(options[0]?.getAttribute("aria-label")).toMatch(/^HTTP /);
  });

  it("EF-125: a CLI command selected on All shows its detail there", async () => {
    const { s } = summaryOf(cliAll);
    const raw = parseEndpoints(structuredClone(cliAll));
    const id = s.endpoints.find((r) => r.tier === "inferred" && r.transport === "cli" && r.path.join(" ") === "serve debug")?.id ?? "";
    const base = fakeClient();
    const client = {
      ...base,
      endpoints: async (p: Parameters<typeof base.endpoints>[0], o: Parameters<typeof base.endpoints>[1]) => {
        const r = await base.endpoints(p, o);
        return { ...r, entry_transports: raw.entry_transports, assumptions: raw.assumptions };
      },
    };
    const entryClient: EntryClient = { entry: () => Promise.resolve(parseEntryDetail(structuredClone(cliInferredDetail))) };
    window.history.replaceState(null, "", `#/api?sel=${encodeURIComponent(id)}`);
    render(<ApiSection status={{ kind: "ok", status: goldenStatus("fresh") }} client={client} entryClient={entryClient} />);
    expect(await screen.findByTestId("entry-detail")).toBeTruthy();
    expect(screen.getAllByTestId("all-entry-row")).toHaveLength(3);
    window.history.replaceState(null, "", "#/api");
  });

  it("EF-126: a tab with no fact record says where it looked, never a bare 0", () => {
    const mixed = emptied(summaryOf(withPartial(cliMixed)).s);
    toolbar([mixed], [], "cli");
    const tab = screen.getByRole("button", { name: /^CLI/ });
    expect(tab.textContent).toBe("CLInone in Go, Python and TypeScript/JavaScript");
    expect(tab.getAttribute("data-none-found")).toBe("true");
    expect(tab.getAttribute("title")).toBe('No CLI command found in Go, Python and TypeScript/JavaScript code; Rust code is not read for them, so this is not "none".');
    cleanup();
    // Every language with a family read: "none found".
    const full = emptied(summaryOf(mcpFacts).s);
    expect(full.partial).toBeNull();
    toolbar([full], [], "mcp");
    const mcpTab = screen.getByRole("button", { name: /^MCP tools/ });
    expect(mcpTab.textContent).toBe("MCP toolsnone found");
    expect(mcpTab.getAttribute("title")).toContain("No MCP tool found in the code read");
    cleanup();
    // Inferred records but no fact: "no fact", with the +M.
    const onlyInferred = emptied(summaryOf(cliAll).s, true);
    toolbar([onlyInferred], [], "cli");
    const inf = screen.getByRole("button", { name: /^CLI/ });
    expect(inf.textContent).toBe("CLInone certain+2");
    expect(inf.getAttribute("data-none-found")).toBeNull();
    cleanup();
    // TypeScript has no fact tier (developer decision 2026-12-10): a
    // TypeScript repository beside Python has inferred records only, "no
    // fact in TypeScript/JavaScript" with the +M, not dashed.
    const ts = {
      ...emptied(summaryOf(cliAll).s, true),
      partial: "Only TypeScript/JavaScript code is read for CLI commands.",
      languages_read: ["typescript"],
      languages_not_read: ["python"],
    };
    toolbar([ts], [], "cli");
    const tsTab = screen.getByRole("button", { name: /^CLI/ });
    expect(tsTab.textContent).toBe("CLInone certain in TypeScript/JavaScript+2");
    expect(tsTab.getAttribute("data-none-found")).toBeNull();
    expect(tsTab.getAttribute("title")).toContain("No CLI command found in TypeScript/JavaScript code (2 inferred, holding only under named assumptions)");
  });

  it("EF-129: commands found and not read are never \"none found\"", () => {
    const text = "Found, not read: click (59 commands in llm/cli.py). These commands are not listed.";
    const s = { ...emptied(summaryOf(mcpFacts).s), not_read: { names: ["click"], text, cause: "source_in_part" } };
    toolbar([s], [], "mcp");
    const tab = screen.getByRole("button", { name: /^MCP tools/ });
    expect(tab.textContent).toBe("MCP toolsnot read");
    expect(tab.getAttribute("data-none-found")).toBeNull();
    expect(tab.getAttribute("title")).toBe(text);
    cleanup();
    render(<EntryView summary={s} assumptions={[]} scope="production" root={null} sub="facts" onSub={vi.fn()} selected={null} onSelect={vi.fn()} reload={0} client={noClient} />);
    expect(screen.getByTestId("strip-not-read-mcp").textContent).toBe(`${text} Show the files`);
    expect(screen.getByRole("link", { name: "Show the files" }).getAttribute("href")).toBe("#/unread?cause=source_in_part&all=1");
    // Said once in the view: no second line in the strip or the list.
    expect(screen.queryByTestId("strip-count-mcp")).toBeNull();
    expect(screen.queryByTestId("no-facts")).toBeNull();
  });

  it("FN-S13: a transport with nothing listed and a library not read is \"not read\"", () => {
    const not_read = { names: ["Hono"], text: "Found, not read: Hono (1 file). Its routes are not listed.", cause: "libraries_not_read" };
    const none = endpointsGolden("api-endpoints-production").transports.map((x) => ({ ...x, endpoint_count: 0, endpoints: [], calls: { ...x.calls, total: 0 }, roots: [] }));
    toolbar([], none.map((x) => (x.transport === "http" ? { ...x, not_read } : x)));
    const http = screen.getByRole("button", { name: /^HTTP/ });
    expect(http.textContent).toBe("HTTPnot read");
    expect(http.getAttribute("title")).toBe(not_read.text);
    expect(http.getAttribute("data-none-found")).toBeNull();
    expect(screen.getByRole("button", { name: /^Tauri IPC/ }).textContent).toBe("Tauri IPCnone found");
  });

  it("EF-126: the strip of a partial tab with no fact record names the language read", () => {
    const mixed = emptied(summaryOf(withPartial(cliMixed)).s);
    render(<EntryView summary={mixed} assumptions={[]} scope="production" root={null} sub="facts" onSub={vi.fn()} selected={null} onSelect={vi.fn()} reload={0} client={noClient} />);
    const count = screen.getByTestId("strip-count-cli");
    expect(count.textContent).toBe("Command-line commands: none in Go, Python and TypeScript/JavaScript");
    expect(count.getAttribute("title")).toContain("is not read for them");
  });
});
