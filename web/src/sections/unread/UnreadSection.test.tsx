import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { parseProject } from "@/api/project";
import type { Preview, QuestionsAnswer, QuestionsClient } from "@/api/questions";
import { parseServices } from "@/api/services";
import type { Cause, UnreadFetcher, UnreadPage } from "@/api/unread";
import { UnreadSection } from "@/sections/unread/UnreadSection";
import { ProjectProvider } from "@/shell/project";
import { goldenStatus } from "@/test/fixtures";
import { projectBody } from "@/test/projectFixtures";
import { craftedSummary } from "@/test/schemaFixtures";
import { cause, causeItem, question, questionCause, questionsAnswer, unreadPage } from "@/test/unreadFixtures";
import golden from "../../../../internal/server/testdata/services.golden.json";

const OK = { kind: "ok" as const, status: goldenStatus("fresh") };
const paths = cause("route_paths", "3 routes show only part of their path", [causeItem({ code: "r.Route(base)", file: "server/api.go", line: 15, mount: question().key, right: "3 routes" })], { more: [causeItem({ method: "GET", code: "…/rules", full: "Written in the code: /rules", file: "routes.go", line: 253, route: "route:routes.go#GET%20%2Frules" })] });
const calls = cause("client_calls", "2 client calls have an unknown address", [causeItem({ code: "url", file: "a.ts", line: 3 })]);
const formats = cause("formats", "4 files are in formats Graphvein doesn't read", [causeItem({ text: ".md", right: "4 files" })], { also: true });

function fetcher(p: UnreadPage): UnreadFetcher {
  return () => Promise.resolve({ kind: "page", page: p });
}

function show(causes: Cause[], questions: QuestionsAnswer = questionsAnswer([]), client?: QuestionsClient) {
  const asked = vi.fn(() => Promise.resolve(questions));
  const view = render(<UnreadSection status={OK} fetcher={fetcher(unreadPage(causes))} questionsFetcher={asked} {...(client === undefined ? {} : { client })} />);
  return { ...view, asked };
}

const rows = () => screen.getAllByTestId("unread-cause").map((b) => b.dataset.cause);
const detail = () => screen.getByTestId("unread-detail");

beforeEach(() => {
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.history.replaceState(null, "", "#/unread");
});

describe("UnreadSection", () => {
  it("lists the causes on the left and opens the first one with its questions", async () => {
    show([paths, calls, formats], questionsAnswer([question()]));
    await screen.findByTestId("help-question");
    expect(rows()).toEqual(["route_paths", "client_calls", "formats"]);
    expect(within(screen.getByTestId("unread-also")).getByText(/formats Graphvein/)).toBeTruthy();
    const first = screen.getAllByTestId("unread-cause")[0];
    expect(first?.getAttribute("aria-current")).toBe("true");
    expect(first?.textContent).toBe("3 routes show only part of their pathSomething may be missing. 1 answer fixes this");
    // The place the question asks about is not listed a second time.
    expect(within(detail()).queryByTestId("unread-item")).toBeNull();
  });

  it("chooses a cause by click and by the arrow keys, and keeps it in the address", async () => {
    show([paths, calls, formats]);
    await screen.findByTestId("unread-detail");
    const [a, b] = screen.getAllByTestId("unread-cause");
    if (a === undefined || b === undefined) throw new Error("no rows");
    fireEvent.click(b);
    expect(detail().dataset.cause).toBe("client_calls");
    expect(window.location.hash).toBe("#/unread?cause=client_calls");
    b.focus();
    fireEvent.keyDown(b, { key: "ArrowUp" });
    expect(document.activeElement).toBe(a);
    expect(detail().dataset.cause).toBe("route_paths");
  });

  it("shows everything behind a row on the switch: codes, links and a filter for long lists", async () => {
    show([cause("route_paths", "30 routes", [], { more: Array.from({ length: 30 }, (_, i) => causeItem({ code: `…/r${String(i)}`, file: "routes.go", line: i + 1, route: "route:routes.go#x" })) })]);
    fireEvent.click(await screen.findByTestId("unread-show-all"));
    expect(window.location.hash).toContain("all=1");
    expect(within(detail()).getByText("stored_code")).toBeTruthy();
    expect(screen.getAllByTestId("unread-item")).toHaveLength(30);
    expect(within(screen.getAllByTestId("unread-item")[0] as HTMLElement).getByRole("link").getAttribute("href")).toContain("sel=route");
    fireEvent.change(screen.getByTestId("unread-filter"), { target: { value: "r29" } });
    expect(screen.getAllByTestId("unread-item")).toHaveLength(1);
    fireEvent.change(screen.getByTestId("unread-filter"), { target: { value: "nothing" } });
    expect(detail().textContent).toContain("Nothing in this list matches the filter.");
  });

  it("links a missing part of paths to the Explorer and a route to the API section", async () => {
    show([paths]);
    expect((await screen.findByTestId("enter-missing-part-link")).getAttribute("href")).toContain("#/explorer");
    fireEvent.click(screen.getByTestId("unread-show-all"));
    const link = screen.getByRole("link", { name: "…/rules" });
    expect(link.getAttribute("title")).toBe("Written in the code: /rules");
  });

  it("says that nothing is missing in one sentence", async () => {
    show([]);
    await waitFor(() => {
      expect(screen.getByTestId("unread-lead").textContent).toBe("Nothing is missing in routes, client calls, requests or responses.");
    });
    expect(screen.queryByTestId("unread-cause")).toBeNull();
  });

  it("lists the model sources of the schema summary as a cause", async () => {
    const schema = craftedSummary({ repository: "app", refused_sources: [{ tool: "gorm", file: "go.mod", code: "schema_model_not_proven", message: "go.mod: GORM module example.com/app is not read: no gorm.Open site is read" }] });
    render(<UnreadSection status={{ kind: "loading" }} fetcher={fetcher(unreadPage([]))} schema={schema} />);
    expect((await screen.findByTestId("unread-item")).textContent).toContain("go.modGORM models: GORM module example.com/app is not read");
    expect(rows()).toEqual(["schema_models"]);
  });
});

describe("a list with one view", () => {
  it("has no switch, and shows the codes and Copy this list at once", async () => {
    const short = { ...cause("left_out_folders", "1 folder was left out because of its name", [causeItem({ code: "app/dist", text: "A long reason.", mark: "name", include: "!/app/dist/" })]), all: null };
    show([short]);
    await screen.findByTestId("unread-item");
    expect(screen.queryByTestId("unread-show-all")).toBeNull();
    expect(screen.queryByTestId("unread-show-first")).toBeNull();
    expect(within(detail()).getByText("name")).toBeTruthy();
    expect(screen.getByTestId("unread-copy-list")).toBeTruthy();
    // Without the button that writes it, the line itself is shown.
    expect(detail().textContent).toContain("Line for .graphveinignore: !/app/dist/");
  });
});

describe("the code of a place", () => {
  it("opens below the list from the row's icon, and closing it gives the focus back", async () => {
    const rows = [causeItem({ code: "get(url)", file: "a.ts", line: 3, source: "file:a.ts#a.ts" }), causeItem({ code: "x.vue", file: "x.vue" })];
    show([{ ...cause("source_in_part", "2 files", rows), all: null }]);
    const buttons = await screen.findAllByTestId("peek-button");
    expect(buttons.map((b) => (b as HTMLButtonElement).disabled)).toEqual([false, true]);
    expect(buttons[1]?.title).toBe("This file is not in the index: open it in your editor");
    buttons[0]?.focus();
    fireEvent.click(buttons[0] as HTMLElement);
    const panel = screen.getByTestId("code-peek");
    expect(panel.getAttribute("data-node")).toBe("file:a.ts#a.ts");
    expect(buttons[0]?.getAttribute("aria-pressed")).toBe("true");
    fireEvent.keyDown(panel, { key: "Escape" });
    expect(screen.queryByTestId("code-peek")).toBeNull();
    expect(document.activeElement).toBe(buttons[0]);
  });
});

describe("answers", () => {
  const preview: Preview = { kind: "route_prefix", key: question().key, value: "/api", source: "preset", in_index: true, note: null, refused: null, file: "graphvein.yaml", base_hash: "x", text: "version: 1\n", diff: "+routes:", class: "exact", summary: {}, items: { total: 0, items: [] }, checks: [], not_checked: [], next: "" };
  const client = (p: Partial<Preview> = {}): QuestionsClient => ({ preview: vi.fn(() => Promise.resolve({ ...preview, ...p })), confirm: vi.fn(() => Promise.resolve({ reindex_needed: true })) });

  it("keeps what was written in view until its box is closed, then reads the lists again", async () => {
    const { asked } = show([paths], questionsAnswer([question()]), client());
    fireEvent.click(await screen.findByTestId("help-answer"));
    fireEvent.click(within(screen.getByTestId("help-preset")).getByRole("radio"));
    fireEvent.click(screen.getByTestId("help-preview"));
    fireEvent.click(await screen.findByTestId("help-confirm"));
    expect((await screen.findByTestId("help-done")).textContent).toContain("Index again to apply it");
    expect(asked).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByTestId("help-skip"));
    await waitFor(() => {
      expect(asked).toHaveBeenCalledTimes(2);
    });
  });

  it("reads the lists again when another cause is chosen after an answer", async () => {
    const { asked } = show([paths, calls], questionsAnswer([question()]), client());
    fireEvent.click(await screen.findByTestId("help-answer"));
    fireEvent.click(within(screen.getByTestId("help-preset")).getByRole("radio"));
    fireEvent.click(screen.getByTestId("help-preview"));
    fireEvent.click(await screen.findByTestId("help-confirm"));
    await screen.findByTestId("help-done");
    fireEvent.click(screen.getAllByTestId("unread-cause")[1] as HTMLElement);
    await waitFor(() => {
      expect(asked).toHaveBeenCalledTimes(2);
    });
  });

  it("keeps an answer in its cause, declared by you, also when the cause is gone", async () => {
    const q = question({ declared: { value: "/api", line: 4, used: true, reason: null } });
    show([calls], questionsAnswer([q]));
    await screen.findByText("Questions about route_paths");
    expect(rows()).toEqual(["client_calls", "route_paths"]);
    fireEvent.click(screen.getAllByTestId("unread-cause")[1] as HTMLElement);
    const row = screen.getByTestId("help-question");
    expect(within(row).getByRole("img", { name: /^Declared by you/ })).toBeTruthy();
    expect(within(row).getByTestId("help-change").textContent).toBe("Change");
    expect(within(row).getByTestId("help-remove").textContent).toBe("Remove");
  });

  it("puts answers no longer used in a row at the top", async () => {
    show([paths], questionsAnswer([question({ key: "gone", declared: { value: "/api", line: 4, used: false, reason: "no route is behind this place in the code any more" } })]));
    await screen.findAllByText("1 answer is no longer used");
    expect(rows()).toEqual(["unused_answers", "route_paths"]);
    expect(screen.getByTestId("help-answered").textContent).toContain("not used: no route is behind this place in the code any more");
  });

  it("brings a folder in after a preview of its line", async () => {
    const q = question({ kind: "include_folder", key: "app/dist/", question: "Should Graphvein read `app/dist/`?", presets: [{ id: "yes", value: "!/app/dist/", label: "Yes", source: "choice", environment: null, count: 3, evidence: [], gain: null }], answer: { ...question().answer, form: "yes_no", other: false } });
    const c = client({ kind: "include_folder", key: "app/dist/", file: ".graphveinignore", diff: "+!/app/dist/", checks: ["Git tracks 3 source files in this folder"], not_checked: [], next: "The next index run shows more." });
    const folders = cause("left_out_folders", "1 folder with source code was left out because of its name", [causeItem({ code: "app/dist", text: "Graphvein leaves out folders named dist.", right: "3 source files", include: "!/app/dist/" })]);
    show([folders], questionsAnswer([q], "left_out_folders"), c);
    fireEvent.click(await screen.findByTestId("read-folder"));
    expect((await screen.findByTestId("help-diff")).textContent).toBe("+!/app/dist/");
    expect(c.preview).toHaveBeenCalledWith({ kind: "include_folder", key: "app/dist/", preset: "yes" }, expect.anything());
    expect(screen.getByTestId("help-checks").textContent).toBe("Checked: Git tracks 3 source files in this folder. The next index run shows more.");
    fireEvent.click(screen.getByTestId("help-confirm"));
    expect((await screen.findByTestId("help-done")).textContent).toContain("Written to .graphveinignore. Index again to read the folder.");
    // The folder's row is the question: it is not asked a second time.
    expect(screen.queryByTestId("help-question")).toBeNull();
  });

  it("offers a helper with the client calls, only where the repository has functions to list", async () => {
    const first = show([calls], questionsAnswer([], "client_calls", { helpers: true }));
    expect(await screen.findByTestId("help-add")).toBeTruthy();
    first.unmount();
    show([calls], questionsAnswer([]));
    await screen.findByTestId("unread-detail");
    expect(screen.queryByTestId("help-add")).toBeNull();
  });

  it("says when graphvein.yaml changed since the index", async () => {
    show([paths], questionsAnswer([question()], "route_paths", { settings: { state: "changed", changed_keys: ["routes.prefixes"] } }));
    expect((await screen.findByTestId("unread-settings-changed")).textContent).toBe("graphvein.yaml changed since this index (routes.prefixes). Index again to apply your answers.");
  });

  it("shows a question without a cause of its own as a row with its own words", async () => {
    const q = question({ kind: "ignore_folder", key: "assets/", question: "Should Graphvein leave out `assets/`?" });
    const a = questionsAnswer([q], "build_folders");
    a.causes = [questionCause("build_folders", [q], { title: "1 folder looks like build output", help: "Your answer decides" })];
    show([paths], a);
    await screen.findByText("1 folder looks like build output");
    fireEvent.click(screen.getAllByTestId("unread-cause")[1] as HTMLElement);
    expect(screen.getByTestId("help-question").textContent).toContain("Should Graphvein leave out assets/?");
  });
});

describe("UnreadSection in a project", () => {
  // The project body's members react, express, axum-ddd; react and
  // axum-ddd have files their runs could not parse.
  function project(failed: Record<string, number>) {
    const body = projectBody();
    body.members = (body.members as Record<string, unknown>[]).map((m) => (failed[m.repository as string] === undefined ? m : { ...m, parse_failed: failed[m.repository as string] }));
    return parseProject(body);
  }
  function showProject(failed: Record<string, number>, hash = "#/unread") {
    window.location.hash = hash;
    const get: UnreadFetcher = (p) => (p.member !== undefined && p.member !== "all" ? Promise.resolve({ kind: "page", page: unreadPage([paths], { repository: p.member }) }) : Promise.resolve({ kind: "project", project: "shop", members: [unreadPage([paths, formats], { repository: "react" }), unreadPage([calls], { repository: "express" })] }));
    render(
      <ProjectProvider initial={project(failed)} fetcher={() => Promise.resolve({ kind: "single" })}>
        {() => <UnreadSection status={{ kind: "loading" }} fetcher={get} />}
      </ProjectProvider>,
    );
  }

  it("lists each member's causes under its name and opens one of them", async () => {
    showProject({});
    await screen.findByTestId("unread-detail");
    expect(screen.getAllByTestId("unread-member-part").map((m) => m.dataset.repository)).toEqual(["react", "express"]);
    expect(rows()).toEqual(["route_paths", "formats", "client_calls"]);
    fireEvent.click(screen.getAllByTestId("unread-cause")[2] as HTMLElement);
    expect(window.location.hash).toBe("#/unread?cause=client_calls&in=express");
    expect(detail().dataset.cause).toBe("client_calls");
  });

  it("names every member with files not parsed on the all-members view", async () => {
    showProject({ react: 3, "axum-ddd": 1 });
    expect((await screen.findByTestId("parse-failed-notice")).textContent).toBe("Counts are incomplete: 3 files of react and 1 file of axum-ddd could not be parsed, so what they contain is missing. The files are listed below.");
  });

  it("names only the selected member, and nothing when it parsed every file", async () => {
    showProject({ react: 3, "axum-ddd": 1 }, "#/unread?m=axum-ddd");
    expect((await screen.findByTestId("parse-failed-notice")).textContent).toBe("Counts are incomplete: 1 file of axum-ddd could not be parsed, so what it contains is missing. The files are listed below.");
  });

  it("shows no notice when every member parsed every file", async () => {
    showProject({ react: 3 }, "#/unread?m=express");
    await screen.findByTestId("unread-detail");
    expect(screen.queryByTestId("parse-failed-notice")).toBeNull();
  });
});

// ADR 0116: the service filter shared with the API list and the Explorer.
describe("UnreadSection by service", () => {
  it("asks for one service's files, keeps it while a cause is chosen, and hides the schema part, which has no service", async () => {
    const asked: (string | undefined)[] = [];
    const get: UnreadFetcher = (p) => {
      asked.push(p.service);
      return Promise.resolve({ kind: "page", page: unreadPage([paths, calls]) });
    };
    const schema = craftedSummary({ refused_sources: [{ tool: "gorm", file: "go.mod", code: "x", message: "m" }] });
    render(<UnreadSection status={OK} fetcher={get} questionsFetcher={() => Promise.resolve(questionsAnswer([]))} schema={schema} services={() => Promise.resolve(parseServices(golden))} />);
    const select = await screen.findByRole("combobox", { name: /^Service/ });
    expect([...select.querySelectorAll("option")].map((o) => o.textContent)).toEqual(["All services", "cart", "jobs", "pay", "user", "Service not known"]);
    fireEvent.change(select, { target: { value: "cart" } });
    await waitFor(() => {
      expect(asked.at(-1)).toBe("cart");
      expect(rows()).toEqual(["route_paths", "client_calls"]);
    });
    fireEvent.click(screen.getAllByTestId("unread-cause")[1] as HTMLElement);
    expect(window.location.hash).toContain("service=cart");
    expect(asked.at(-1)).toBe("cart");
  });

  it("says that a service is gone instead of failing", async () => {
    window.history.replaceState(null, "", "#/unread?service=gone");
    const get: UnreadFetcher = (p) => (p.service === undefined ? Promise.resolve({ kind: "page", page: unreadPage([calls]) }) : Promise.reject(new ApiError("http", "unknown_service: no", 400, "unknown_service")));
    render(<UnreadSection status={OK} fetcher={get} questionsFetcher={() => Promise.resolve(questionsAnswer([]))} services={() => Promise.resolve(parseServices(golden))} />);
    expect((await screen.findByTestId("service-gone")).textContent).toContain("There is no service gone any more.");
    expect(screen.queryByText(/could not be loaded/)).toBeNull();
    fireEvent.click(within(screen.getByTestId("service-gone")).getByRole("button"));
    await screen.findByTestId("unread-detail");
    expect(window.location.hash).not.toContain("service=");
  });

  it("has no select where the routes are not split", async () => {
    show([calls]);
    await screen.findByTestId("unread-detail");
    expect(screen.queryByTestId("service-filter")).toBeNull();
  });
});
