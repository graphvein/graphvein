import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { HelpersClient, Preview, Question, QuestionsAnswer, QuestionsClient } from "@/api/questions";
import { gainWords, partWords } from "@/sections/unread/Questions";
import { UnreadSection } from "@/sections/unread/UnreadSection";
import { goldenStatus } from "@/test/fixtures";
import { cause, causeItem, question, questionsAnswer, unreadPage } from "@/test/unreadFixtures";

/** answer puts the questions into one cause; HelpPanel shows the page with
 * them. */
function answer(items: Question[], over: Partial<QuestionsAnswer> = {}): QuestionsAnswer {
  return questionsAnswer(items, items.some((q) => q.kind === "client_wrapper") || over.helpers === true ? "client_calls" : "route_paths", over);
}

function HelpPanel({ fetcher, client: c, helpers }: { fetcher: () => Promise<QuestionsAnswer>; client: QuestionsClient; helpers?: HelpersClient }) {
  const calls = cause("client_calls", "2 client calls have an unknown address", [causeItem({ code: "url", file: "a.ts", line: 3 })]);
  return <UnreadSection status={{ kind: "ok", status: goldenStatus("fresh") }} fetcher={() => Promise.resolve({ kind: "page", page: unreadPage(helpers === undefined ? [] : [calls]) })} questionsFetcher={fetcher} client={c} {...(helpers === undefined ? {} : { helpers })} />;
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
  checks: ["the code this question asks about is in the latest index"],
  not_checked: ["how the program behaves when it runs"], next: "",
};

function client(over: Partial<QuestionsClient> = {}): QuestionsClient {
  return { preview: vi.fn(() => Promise.resolve(preview)), confirm: vi.fn(() => Promise.resolve({ reindex_needed: true })), ...over };
}

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, "", "#/unread");
});

describe("Questions", () => {
  it("answers with a preset: nothing pre-selected, preview, confirm", async () => {
    const c = client();
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question()]))} client={c} />);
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
    render(<HelpPanel fetcher={() => Promise.resolve(answer([q]))} client={client()} />);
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
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question()]))} client={c} />);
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
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question({ declared: { value: "/api", line: 4, used: true, reason: null } })]))} client={client()} />);
    // "declared by you" is the shared marker: an icon in the row's slot.
    const row = await screen.findByTestId("help-question");
    expect(within(row).getByRole("img", { name: /^Declared by you \(graphvein.yaml line 4: \/api\)/ })).toBeTruthy();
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
    expect(gainWords(question({ kind: "include_folder", gain: { unit: "files_read", total: 1, method: "include_folder.v1", parts: { files_read: 1 } } }))).toBe("reads 1 source file");
  });

  it("offers change answer and remove declaration on an answered question", async () => {
    const removal: Preview = { ...preview, source: "remove", value: "/api", text: "", summary: { links_changed: 4 } };
    const c = client({ preview: vi.fn(() => Promise.resolve(removal)) });
    const answered = question({ declared: { value: "/api", line: 4, used: true, reason: null } });
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question({ key: "open" }), answered]))} client={c} />);
    expect((await screen.findByTestId("help-answered")).textContent).toContain("Your answer: /api");
    expect(within(screen.getByTestId("unread-answered")).getByText("1 answer, declared by you")).toBeTruthy();
    expect(screen.getByTestId("help-change")).toBeTruthy();
    fireEvent.click(screen.getByTestId("help-remove"));
    await screen.findByTestId("help-preview-view");
    expect(c.preview).toHaveBeenCalledWith({ kind: "route_prefix", key: answered.key, action: "remove" }, expect.anything());
    expect(screen.getByTestId("help-confirm").textContent).toBe("Remove from graphvein.yaml");
    fireEvent.click(screen.getByTestId("help-confirm"));
    expect((await screen.findByTestId("help-done")).textContent).toContain("the question is open again");
  });

  it("shows a declaration not used with its reason, always visible", async () => {
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question({ declared: { value: "/api", line: 4, used: false, reason: "the hop changed" } })]))} client={client()} />);
    expect((await screen.findByTestId("help-answered")).textContent).toContain("not used: the hop changed");
    expect(within(screen.getByTestId("help-question")).getByRole("img", { name: /^Declared by you, not used: the hop changed/ })).toBeTruthy();
  });

  it("words a declaration that placed nothing as not used, with its reason", async () => {
    const reason = "declared but not placed: no single service of the project is known to listen on that port";
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question({ declared: { value: "http://localhost:4999", line: 6, used: false, reason } })]))} client={client()} />);
    const text = (await screen.findByTestId("help-answered")).textContent;
    expect(text).toContain("not used: no single service of the project is known to listen on that port");
    expect(text).not.toContain("declared but not placed");
    expect(within(screen.getByTestId("help-question")).getByRole("img", { name: /^Declared by you, not used: no single service/ })).toBeTruthy();
  });

  it("words a base question's gain from its first preset's preview (one question per base)", () => {
    const merged = question({ kind: "env_base", gain: { unit: "reads_more", total: 1, method: "unplaced.preview_of_first_preset", parts: { calls_external: 1 } } });
    expect(gainWords(merged)).toBe("marks 1 call as going to an external service");
    const env = question({ kind: "env_base", gain: { unit: "reads_more", total: 0, method: "env_base", parts: { calls: 2 } } });
    expect(gainWords(env)).toBe("gives 2 calls their address");
  });

  it("words a count of one in the singular", () => {
    expect(partWords("calls_added", 1)).toBe("call added");
    expect(partWords("calls_added", 2)).toBe("calls added");
    expect(partWords("links_changed", 0)).toBe("links changed");
  });

  const wrapper = () =>
    question({
      kind: "client_wrapper",
      key: "function:web/http.ts#get",
      question: "Does `get` send a request to the path it is given? 2 places call it, for example with `/users`.",
      answer: { form: "argument", hint: "Choose what carries the path, or no.", example: "the property url of argument 1", result: "2 calls of get read as requests", more: "", other: false, prefix: { suggested: "/api/v1", hint: "Enter the text the function puts in front of the path, for example /api/v1. Leave it empty if there is none." } },
      presets: [{ id: "argument:0.url:GET", value: "0.url", label: "Yes: the path is the property url of argument 1; method: always GET", source: "parameter", environment: null, count: 2, evidence: [], gain: null }],
      gain: { unit: "reads_more", total: 2, method: "client_wrapper.v1", parts: { calls_added: 2 } },
    });

  it("shows the places of an answer only where they differ from the question's", async () => {
    const at = { file: "web/http.ts", line: 15, text: "get" };
    const q = wrapper();
    const presets = q.presets.map((p) => ({ ...p, evidence: [at] }));
    const { unmount } = render(<HelpPanel fetcher={() => Promise.resolve(answer([{ ...q, evidence: [at], presets }]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    expect(screen.getByTestId("help-preset").textContent).toBe("Yes: the path is the property url of argument 1; method: always GET");
    unmount();
    render(<HelpPanel fetcher={() => Promise.resolve(answer([{ ...q, evidence: [{ ...at, line: 3 }], presets }]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    expect(screen.getByTestId("help-preset").textContent).toContain("web/http.ts:15");
  });

  it("sends the text in front of the path only when it is given", async () => {
    const c = client();
    render(<HelpPanel fetcher={() => Promise.resolve(answer([wrapper()]))} client={c} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    const input = screen.getByTestId<HTMLInputElement>("help-prefix-input");
    expect(input.value).toBe("");
    fireEvent.click(within(screen.getByTestId("help-preset")).getByRole("radio"));
    fireEvent.click(screen.getByTestId("help-preview"));
    await screen.findByTestId("help-preview-view");
    expect(c.preview).toHaveBeenLastCalledWith({ kind: "client_wrapper", key: "function:web/http.ts#get", preset: "argument:0.url:GET" }, {});
    fireEvent.click(screen.getByText("Back"));
    fireEvent.click(screen.getByTestId("help-prefix-use"));
    expect(screen.getByTestId<HTMLInputElement>("help-prefix-input").value).toBe("/api/v1");
    fireEvent.click(screen.getByTestId("help-preview"));
    await screen.findByTestId("help-preview-view");
    expect(c.preview).toHaveBeenLastCalledWith({ kind: "client_wrapper", key: "function:web/http.ts#get", preset: "argument:0.url:GET", prefix: "/api/v1" }, {});
  });

  it("adds a helper chosen from the repository's functions, also with nothing to ask", async () => {
    const helpers = {
      list: vi.fn((search: string) => Promise.resolve({ total: search === "none" ? 0 : 1, truncated: false, items: search === "none" ? [] : [{ function: "function:web/useQuery.ts#useQuery", name: "useQuery", file: "web/useQuery.ts", line: 3, component: false, callers: 12, example: "/users", declared: false, read: false }] })),
      question: vi.fn(() => Promise.resolve(wrapper())),
    };
    render(<HelpPanel fetcher={() => Promise.resolve(answer([], { helpers: true }))} client={client()} helpers={helpers} />);
    fireEvent.click(await screen.findByTestId("help-add"));
    const item = await screen.findByTestId("help-add-item");
    expect(item.textContent).toBe("useQueryweb/useQuery.ts:312 places call it, for example with /users");
    fireEvent.change(screen.getByTestId("help-add-search"), { target: { value: "none" } });
    expect((await screen.findByTestId("help-add-none")).textContent).toBe('No function matches "none". The list has the exported functions that take a parameter and are called outside tests.');
    fireEvent.change(screen.getByTestId("help-add-search"), { target: { value: "" } });
    fireEvent.click(await screen.findByTestId("help-add-item"));
    await screen.findByTestId("help-add-question");
    expect(helpers.question).toHaveBeenCalledWith("function:web/useQuery.ts#useQuery", {});
    expect(screen.getByTestId("help-steps").getAttribute("data-step")).toBe("answer");
    fireEvent.click(screen.getByTestId("help-skip"));
    await screen.findByTestId("help-add-list");
  });

  it("does not offer a function whose calls are read already", async () => {
    const helpers = {
      list: () => Promise.resolve({ total: 1, truncated: false, items: [{ function: "function:web/api.ts#load", name: "load", file: "web/api.ts", line: 1, component: false, callers: 1, example: "/users", declared: false, read: true }] }),
      question: () => Promise.resolve(wrapper()),
    };
    render(<HelpPanel fetcher={() => Promise.resolve(answer([question()], { helpers: true }))} client={client()} helpers={helpers} />);
    fireEvent.click(await screen.findByTestId("help-add"));
    const item = await screen.findByTestId<HTMLButtonElement>("help-add-item");
    expect(item.disabled).toBe(true);
    expect(item.textContent).toContain("already read, no answer needed");
  });

  it("lists a function that a question asks about only when it is searched", async () => {
    const helper = (name: string) => ({ function: `function:web/http.ts#${name}`, name, file: "web/http.ts", line: 15, component: false, callers: 2, example: "/users", declared: false, read: false });
    const helpers = { list: () => Promise.resolve({ total: 2, truncated: false, items: [helper("get"), helper("load")] }), question: () => Promise.resolve(wrapper()) };
    render(<HelpPanel fetcher={() => Promise.resolve(answer([wrapper()], { helpers: true }))} client={client()} helpers={helpers} />);
    fireEvent.click(await screen.findByTestId("help-add"));
    expect((await screen.findAllByTestId("help-add-item")).map((i) => i.textContent)).toEqual([expect.stringContaining("load")]);
    fireEvent.change(screen.getByTestId("help-add-search"), { target: { value: "http" } });
    await waitFor(() => {
      expect(screen.getAllByTestId("help-add-item")[0]?.textContent).toContain("asked here");
    });
  });

  it("shows the lines a question is about in the opened answer, and says the place once", async () => {
    const q = question({
      evidence: [
        { file: "server/api.go", line: 15, text: "", source: "file:server/api.go#server%2Fapi.go", ide: null },
        { file: "server/b.go", line: 7, text: "", source: "file:server/b.go#server%2Fb.go", ide: null },
      ],
    });
    const source = { source: vi.fn((): Promise<never> => new Promise(() => undefined)) };
    render(<UnreadSection status={{ kind: "ok", status: goldenStatus("fresh") }} fetcher={() => Promise.resolve({ kind: "page", page: unreadPage([]) })} questionsFetcher={() => Promise.resolve(answer([q]))} client={client()} source={source} />);
    const row = await screen.findByTestId("help-question");
    expect(row.textContent).toContain("What prefix does r.Route(base,…) add in front of its 3 routes?");
    expect(screen.getByTestId("help-place").textContent).toContain("server/api.go:15 · server/b.go:7");
    expect(source.source).not.toHaveBeenCalled();
    fireEvent.click(within(row).getByTestId("help-answer"));
    expect(screen.getByTestId("help-code-places").textContent).toContain("1 of 2");
    expect(source.source).toHaveBeenLastCalledWith(expect.objectContaining({ id: "file:server/api.go#server%2Fapi.go", line: 15, context: 3 }), expect.anything());
    fireEvent.click(screen.getByLabelText("Next place"));
    expect(source.source).toHaveBeenLastCalledWith(expect.objectContaining({ line: 7 }), expect.anything());
  });

  it("names a folder's first files instead of code", async () => {
    const q = question({ kind: "ignore_folder", key: "dist/", question: "Should Graphvein leave out `dist/`?", evidence: [{ file: "dist/a.js", line: null, text: "", source: "file:dist/a.js#dist%2Fa.js", ide: null }] });
    render(<HelpPanel fetcher={() => Promise.resolve(answer([q]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    expect(screen.getByTestId("help-folder-files").textContent).toContain("dist/a.js");
    expect(screen.queryByTestId("help-code")).toBeNull();
  });

  it("names no files for a question about one file", async () => {
    const q = question({ kind: "ignore_folder", key: "core/menu.min.js", question: "Should Graphvein leave out `core/menu.min.js`?", evidence: [{ file: "core/menu.min.js", line: null, text: "", source: "file:core/menu.min.js#core%2Fmenu.min.js", ide: null }] });
    render(<HelpPanel fetcher={() => Promise.resolve(answer([q]))} client={client()} />);
    fireEvent.click(await screen.findByTestId("help-answer"));
    expect(screen.queryByTestId("help-folder-files")).toBeNull();
  });
});
