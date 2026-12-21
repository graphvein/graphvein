import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { Kind, Preview, Question, QuestionsAnswer, QuestionsClient } from "@/api/questions";
import { HELP_PANEL_KEY, HelpPanel, gainWords, partWords, summaryLine } from "@/sections/unread/HelpPanel";

function question(over: Partial<Question> = {}): Question {
  return {
    kind: "route_prefix",
    key: "mount:server/api.go#API%20r.Route%28base%29",
    question: "What prefix does `r.Route(base,…)` (server/api.go:15) add in front of its 3 routes?",
    evidence: [{ file: "server/api.go", line: 15, text: "r.Route(base,func(...){...})" }],
    records: 3,
    answer: { form: "path", hint: "Type the path the code adds in front of these routes.", example: "/api", result: "POST /api/hrm/items", more: "A path starting with / and without a trailing /.", other: true },
    presets: [{ id: "calls:/api", value: "/api", label: "/api · 3 calls link with this prefix", source: "calls", environment: null, count: 3, evidence: [{ file: "web/calls.ts", line: 2, text: "GET" }], gain: 4 }],
    hidden: [],
    gain: { unit: "reads_more", total: 7, method: "route_prefix.preview_of_first_preset", parts: { routes_placed: 3, links_changed: 4 } },
    declared: null,
    depends_on: [],
    notes: [],
    suggested: null,
    ...over,
  };
}

function answer(items: Question[]): QuestionsAnswer {
  return {
    repository: "fixture",
    available: true,
    reason: null,
    config_error: null,
    kinds: [{ id: "route_prefix", label: "Route prefix", file: "graphvein.yaml", key: "routes.prefixes", applies: "next_index_run", preview: "exact", assumption: "user_declared_route_prefix", unit: "reads_more", wired: true, count: items.length }],
    gain: { reads_more: items.reduce((n, q) => n + q.gain.total, 0), left_out: 0 },
    questions: { total: items.length, truncated: false, items },
    environments: { files: [], rows: [], use: "production" },
    settings: null,
  };
}

const preview: Preview = {
  kind: "route_prefix",
  key: "mount:server/api.go#API%20r.Route%28base%29",
  value: "/api",
  source: "preset",
  in_index: true,
  note: null,
  refused: null,
  file: "graphvein.yaml",
  base_hash: "absent",
  text: "version: 1\n",
  diff: "+routes:",
  class: "exact",
  summary: { links_changed: 4, routes_placed: 3 },
  items: { total: 1, items: [{ change: "changed", record: "c", name: "GET /api/hrm/items", file: "web/calls.ts", line: 2, before: { status: "linked", confidence: 0.6 }, after: { status: "linked", confidence: 0.9, assumes: ["user_declared_route_prefix"] } }] },
  checks: ["the key exists in the latest index"],
  not_checked: ["what the program does at run time is not checked"],
};

function client(over: Partial<QuestionsClient> = {}): QuestionsClient {
  return { preview: vi.fn(() => Promise.resolve(preview)), confirm: vi.fn(() => Promise.resolve({ reindex_needed: true })), ...over };
}

beforeEach(() => {
  window.localStorage.clear();
});

describe("HelpPanel", () => {
  it("opens on first visit when there are questions and remembers a collapse", async () => {
    const { unmount } = render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question()]))} client={client()} />);
    const toggle = await screen.findByTestId("help-toggle");
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("help-summary").textContent).toContain("1 question · answers add or change up to 7 links and records");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(window.localStorage.getItem(HELP_PANEL_KEY)).toBe("closed");
    unmount();
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question()]))} client={client()} />);
    expect((await screen.findByTestId("help-toggle")).getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByTestId("help-question")).toBeNull();
  });

  it("is one muted collapsed line with nothing to ask", async () => {
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([]))} client={client()} />);
    const toggle = await screen.findByTestId("help-toggle");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.textContent).toContain("Nothing to ask: every unknown here needs code Graphvein cannot read yet");
  });

  it("lists the top 5 and shows all on request", async () => {
    const many = Array.from({ length: 7 }, (_, i) => question({ key: `k${String(i)}` }));
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer(many))} client={client()} />);
    await screen.findByTestId("help-toggle");
    expect(screen.getAllByTestId("help-question")).toHaveLength(5);
    fireEvent.click(screen.getByTestId("help-show-all"));
    expect(screen.getAllByTestId("help-question")).toHaveLength(7);
  });

  it("answers with a preset: nothing pre-selected, preview, confirm", async () => {
    const c = client();
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question()]))} client={c} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    const steps = screen.getByTestId("help-steps");
    const radios = within(steps).getAllByRole("radio");
    expect(radios.every((r) => !(r as HTMLInputElement).checked)).toBe(true);
    expect(within(steps).getByTestId<HTMLButtonElement>("help-preview").disabled).toBe(true);
    const first = radios[0];
    if (first === undefined) throw new Error("no preset");
    fireEvent.click(first);
    fireEvent.click(within(steps).getByTestId("help-preview"));
    await screen.findByTestId("help-preview-view");
    expect(screen.getByTestId("help-steps").getAttribute("data-step")).toBe("preview");
    expect(within(screen.getByTestId("help-preview-view")).getByRole("img", { name: /Declared by you/ })).toBeTruthy();
    fireEvent.click(screen.getByTestId("help-confirm"));
    await screen.findByTestId("help-done");
    expect(c.confirm).toHaveBeenCalledWith(preview);
  });

  it("names a suggested target as routes are shown, with a link to the route", async () => {
    const route = "route:webserver/router/router.go#ANY%20%2Fplugins%2F%2A";
    const q = question({ kind: "unplaced_outbound", key: "base", suggested: { route, method: "ANY", path: "/plugins/*", file: "webserver/router/router.go", line: 42, text: "ANY /plugins/*  webserver/router/router.go:42" } });
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([q]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    const line = screen.getByTestId("help-suggested");
    expect(line.textContent).toContain("ANY /plugins/*");
    expect(line.textContent).toContain("webserver/router/router.go:42");
    expect(line.textContent).not.toContain("%2F");
    const link = within(line).getByRole("link");
    expect(link.textContent).toBe("ANY /plugins/*");
    const href = link.getAttribute("href") ?? "";
    expect(new URLSearchParams(href.slice(href.indexOf("?") + 1)).get("sel")).toBe(route);
  });

  it("checks an Other value against the index and shows the example", async () => {
    const typed: Preview = { ...preview, value: "/v9", source: "other", in_index: false, note: "not found in the index" };
    const c = client({ preview: vi.fn(() => Promise.resolve(typed)) });
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question()]))} client={c} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    // One plain sentence, then an example from this repository and what
    // it gives; the technical rule is behind "more".
    expect(screen.getByTestId("help-other-hint").textContent).toBe("Type the path the code adds in front of these routes.");
    expect(screen.getByTestId("help-other-example").textContent).toContain("For example /api → POST /api/hrm/items");
    expect(screen.getByTestId("help-other-example").textContent).not.toContain("trailing");
    expect(screen.getByTestId("help-more").getAttribute("aria-label")).toContain("without a trailing /");
    expect(screen.getByTestId<HTMLInputElement>("help-other-input").placeholder).toBe("/api");
    // The question's quoted parts are code.
    expect(screen.getByTestId("help-question").querySelector("code")?.textContent).toBe("r.Route(base,…)");
    fireEvent.change(screen.getByTestId("help-other-input"), { target: { value: "/v9" } });
    await waitFor(() => {
      expect(screen.getByTestId("help-other-check").textContent).toContain("Not found in the index");
    });
  });

  it("shows declared questions labelled declared by you", async () => {
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question({ declared: { value: "/api", line: 4, used: true, reason: null } })]))} client={client()} />);
    const toggle = await screen.findByTestId("help-toggle");
    // Every question answered: collapsed by default, its line says so.
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.textContent).toContain("every question is answered");
    fireEvent.click(toggle);
    // "declared by you" is the shared marker: an icon in the row's slot,
    // its words in the legend with the count.
    const row = await screen.findByTestId("help-question");
    expect(within(row).getByRole("img", { name: /^Declared by you \(graphvein.yaml line 4: \/api\)/ })).toBeTruthy();
    expect(screen.getByTestId("marker-legend").textContent).toContain("declared by you · 1");
    expect(screen.queryByTestId("help-answer")).toBeNull();
  });

  it("words gains per unit and never adds units", () => {
    expect(gainWords(question())).toBe("places 3 routes, makes 4 links exact");
    // Outside service: the words of the first preset's preview parts.
    const outside = (parts: Record<string, number>) => gainWords(question({ kind: "unplaced_outbound", gain: { unit: "reads_more", total: 2, method: "unplaced.preview_of_first_preset", parts } }));
    expect(outside({ calls_external: 2 })).toBe("marks 2 calls as going to an external service");
    expect(outside({ calls_external: 1 })).toBe("marks 1 call as going to an external service");
    expect(outside({ calls_examples: 2, links_added: 1 })).toBe("reads 2 calls as documentation examples, 1 link");
    expect(outside({ calls_declared: 3, links_added: 2 })).toBe("places 3 calls on the project's service, 2 links");
    expect(outside({ requests_followed: 3 })).toBe("reads 3 requests as sent");
    expect(outside({ call_sites: 4 })).toBe("follows the URL at up to 4 call sites");
    const a = answer([question()]);
    a.gain.left_out = 900;
    expect(summaryLine(a)).toBe("1 question · answers add or change up to 7 links and records · leaving out folders removes 900 records");
  });

  it("offers change answer and remove declaration on an answered question", async () => {
    const removal: Preview = { ...preview, source: "remove", value: "/api", text: "", summary: { links_changed: 4 } };
    const c = client({ preview: vi.fn(() => Promise.resolve(removal)) });
    const answered = question({ declared: { value: "/api", line: 4, used: true, reason: null } });
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question({ key: "open" }), answered]))} client={c} />);
    await screen.findByTestId("help-toggle");
    expect(screen.getByTestId("help-answered").textContent).toContain("Answered: /api");
    expect(screen.getByTestId("help-change")).toBeTruthy();
    fireEvent.click(screen.getByTestId("help-remove"));
    await screen.findByTestId("help-preview-view");
    expect(c.preview).toHaveBeenCalledWith({ kind: "route_prefix", key: answered.key, action: "remove" }, expect.anything());
    expect(screen.getByTestId("help-confirm").textContent).toBe("Remove from graphvein.yaml");
    fireEvent.click(screen.getByTestId("help-confirm"));
    expect((await screen.findByTestId("help-done")).textContent).toContain("the question is open again");
  });

  it("shows a declaration not used with its reason, always visible", async () => {
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question({ declared: { value: "/api", line: 4, used: false, reason: "the hop changed" } })]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-toggle"));
    expect((await screen.findByTestId("help-answered")).textContent).toContain("not used: the hop changed");
    expect(within(screen.getByTestId("help-question")).getByRole("img", { name: /^Declared by you, not used: the hop changed/ })).toBeTruthy();
  });

  it("words a declaration that placed nothing as declared but not placed, with its reason", async () => {
    const reason = "declared but not placed: no single service of the project is known to listen on that port";
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question({ declared: { value: "http://localhost:4999", line: 6, used: false, reason } })]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-toggle"));
    const text = (await screen.findByTestId("help-answered")).textContent;
    expect(text).toContain(reason);
    expect(text).not.toContain("not used");
    expect(within(screen.getByTestId("help-question")).getByRole("img", { name: /^Declared by you, declared but not placed: no single service/ })).toBeTruthy();
  });

  it("names the kinds with icons and plain words with counts", async () => {
    render(<HelpPanel run="r" fetcher={() => Promise.resolve(answer([question()]))} client={client()} />);
    expect((await screen.findByTestId("help-kind-count")).textContent).toBe("route prefix · 1");
    const chip = within(screen.getByTestId("help-question")).getByTestId("help-kind-chip");
    expect(chip.textContent).toBe("Route prefix");
    expect(chip.title).toMatch(/^Route prefix:/);
  });

  it("draws each row's kind chip in the colour, icon and word of its filter chip", async () => {
    const env = question({ kind: "env_base", key: "env:API_URL", question: "Where does API_URL point?" });
    const a = answer([question(), env]);
    const route = a.kinds[0] as Kind;
    render(<HelpPanel run="r" fetcher={() => Promise.resolve({ ...a, kinds: [route, { ...route, id: "env_base", label: "Environment base" }] })} client={client()} />);
    const rows = await screen.findAllByTestId("help-question");
    const filters = screen.getAllByTestId("help-filter");
    expect(filters.map((f) => f.textContent)).toEqual(["All 2", "Route prefix 1", "Environment base 1"]);
    for (const [i, word] of [[0, "Route prefix"], [1, "Environment base"]] as const) {
      const chip = within(rows[i] as HTMLElement).getByTestId("help-kind-chip").firstElementChild as HTMLElement;
      expect(chip.textContent).toBe(word);
      const filter = filters[i + 1] as HTMLElement;
      for (const c of chip.className.split(" ").filter((c) => /^(dark:)?(bg|border|text)-(violet|teal|sky|slate|rose)-/.test(c))) expect(filter.className, c).toContain(c);
    }
  });

  it("words a base question's gain from its first preset's preview (one question per base)", () => {
    const merged = question({ kind: "env_base", gain: { unit: "reads_more", total: 1, method: "unplaced.preview_of_first_preset", parts: { calls_external: 1 } } });
    expect(gainWords(merged)).toBe("marks 1 call as going to an external service");
    const env = question({ kind: "env_base", gain: { unit: "reads_more", total: 0, method: "env_base", parts: { calls: 2 } } });
    expect(gainWords(env)).toBe("2 calls build on it");
  });

  it("words a count of one in the singular", () => {
    expect(partWords("calls_added", 1)).toBe("call added");
    expect(partWords("calls_added", 2)).toBe("calls added");
    expect(partWords("links_changed", 0)).toBe("links changed");
  });
});
