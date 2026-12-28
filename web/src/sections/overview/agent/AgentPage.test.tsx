// The page the user's own agent wrote: every state with its exact text, the
// references and their code, the keyboard, and that a text of a hostile
// repository stays text.
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { overviewPagePath, parseOverviewPage, type OverviewPageFetcher, type OverviewPageParams } from "@/api/overviewPage";
import type { SourceClient, SourceParams } from "@/api/source";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { StatusView } from "@/hooks/useStatus";
import { OVERVIEW_VIEW_KEY } from "@/lib/overviewView";
import { listStatements } from "@/sections/overview/agent/Statements";
import { withoutCode } from "@/sections/overview/agent/References";
import { OverviewSection } from "@/sections/overview/OverviewSection";
import { fakeClient } from "@/test/apiFixtures";
import { fakeArchClient } from "@/test/architectureFixtures";
import { goldenStatus } from "@/test/fixtures";
import { summaryGolden } from "@/test/schemaFixtures";
import golden from "../../../../../internal/server/testdata/overview-page.golden.json";

const agentContent = vi.hoisted(() => ({ shown: true }));
vi.mock("@/hooks/useAgentContent", () => ({ useAgentContent: () => agentContent.shown }));

type Raw = Record<string, unknown>;
type RawSection = (typeof golden.sections)[number];

const INDEX = { finished_at: "2026-12-27T10:00:00Z", indexer: { name: "graphvein", version: "extractors-72" }, contract_version: 1 };
const INSTRUCTION = 'Write the overview page of this repository for Graphvein.\n1. Run: "graphvein" task show overview "/home/ana/shop"\n';
/** WRITTEN is the server's golden answer with the fields it leaves out. */
const WRITTEN: Raw = { ...golden, repository: "shop", index: INDEX, instruction: INSTRUCTION, written: { at: "2026-12-27T10:09:40Z", agent: "Codex", model: null } };
const NONE: Raw = { ...WRITTEN, state: "none", written: null, sections: [], documents: [], total: 0, characters: 9412 };

/** withStatement replaces the first statement of the golden answer. */
function withStatement(over: Raw): RawSection[] {
  const [first, ...rest] = golden.sections;
  if (first === undefined) throw new Error("fixture changed");
  return [{ ...first, statements: [{ ...first.statements[0], ...over }] } as RawSection, ...rest];
}

/** server answers with the current page; asked holds every request. */
function server(page: () => Raw) {
  const asked: OverviewPageParams[] = [];
  const fetcher: OverviewPageFetcher = (p) => {
    asked.push(p);
    return Promise.resolve()
      .then(page)
      .then((answer) => parseOverviewPage(p.package === true ? { ...answer, package: 'TASK overview of "shop"\n| <img src=x onerror=alert(1)>' } : answer));
  };
  return { asked, fetcher };
}

function status(): StatusView {
  return { kind: "ok", status: goldenStatus("fresh") };
}

function setup(page: Raw | (() => Raw), hash = "#/overview?view=agent") {
  window.location.hash = hash;
  const { asked, fetcher } = server(typeof page === "function" ? page : () => page);
  const sources: SourceParams[] = [];
  const source: SourceClient = {
    source: (p) => {
      sources.push(p);
      return new Promise(() => undefined);
    },
  };
  const view = (s: StatusView, f: OverviewPageFetcher = fetcher) => (
    <TooltipProvider>
      <OverviewSection
        status={s}
        summary={{ state: { kind: "ok", data: summaryGolden("fixture") }, retry: () => undefined }}
        client={fakeClient()}
        architectureClient={fakeArchClient("components")}
        unreadFetcher={() => new Promise(() => undefined)}
        pageFetcher={f}
        sourceClient={source}
      />
    </TooltipProvider>
  );
  const r = render(view(status()));
  return {
    asked,
    sources,
    poll: () => {
      r.rerender(view(status()));
    },
  };
}

let written: string[] = [];
function clipboard(works: boolean): void {
  written = [];
  Object.defineProperty(window.navigator, "clipboard", {
    configurable: true,
    value: {
      writeText: (t: string) => {
        written.push(t);
        return works ? Promise.resolve() : Promise.reject(new Error("denied"));
      },
    },
  });
}

beforeEach(() => {
  agentContent.shown = true;
});
afterEach(() => {
  window.localStorage.clear();
  window.location.hash = "";
  vi.unstubAllGlobals();
  Reflect.deleteProperty(window.navigator, "clipboard");
});

const number = (name: RegExp | string = /references? for: /) => screen.getAllByRole("button", { name })[0] as HTMLButtonElement;

describe("the answer of the server", () => {
  it("is read from the golden file, with kinds, states and sections this UI does not know", () => {
    const page = parseOverviewPage(WRITTEN);
    expect(page.sections.map((s) => s.heading)).toEqual(["What it does", "Where to start reading"]);
    expect(page.sections[1]?.statements[0]?.refs[1]).toMatchObject({ kind: "document", node: null, document: 0 });
    expect(page.documents[0]).toMatchObject({ file: "docs/orders.md", first_line: 8 });
    const odd = parseOverviewPage({ ...WRITTEN, state: "later", sections: [{ id: "later", heading: "", statements: [{ text: "x", state: "later", reason: null, refs: [{ kind: "later_kind", name: "n", node: null, file: null, line: null, facts: [], ide: null, document: null, state: "current", reason: null }] }] }] });
    expect(odd.sections[0]?.statements[0]?.refs[0]?.kind).toBe("later_kind");
    expect(() => parseOverviewPage({ ...WRITTEN, documents: [{ file: "a", first_line: 1, lines: [1] }] })).toThrow("not a string");
  });

  it("is asked for without ever naming a file", () => {
    expect(overviewPagePath({})).toBe("/api/v0/pages/overview");
    expect(overviewPagePath({ previous: true, package: true, onlyState: true, editor: "zed" })).toBe("/api/v0/pages/overview?version=previous&package=true&only=state&editor=zed");
  });

  it("keeps the key of a statement that moves, and tells the same text apart", () => {
    const page = parseOverviewPage({ ...WRITTEN, sections: [{ id: "parts", heading: "Parts", statements: [golden.sections[0]?.statements[0], golden.sections[0]?.statements[0]] }] });
    const keys = listStatements(page).flat().map((x) => x.key);
    expect(new Set(keys).size).toBe(2);
  });
});

describe("the tabs", () => {
  it("start on the facts, ask only whether a page may be shown, and are not there until that is known", async () => {
    const { asked } = setup(WRITTEN, "#/overview");
    expect(screen.queryByRole("tablist")).toBeNull();
    const tab = await screen.findByRole("tab", { name: "Read from the code" });
    expect(tab.getAttribute("aria-selected")).toBe("true");
    expect(screen.getByTestId("overview-parts")).toBeTruthy();
    expect(asked).toEqual([{ onlyState: true }]);
  });

  it("move with the arrow keys, Home and End, and remember the choice in the address and the browser", async () => {
    setup(WRITTEN, "#/overview");
    const code = await screen.findByRole("tab", { name: "Read from the code" });
    fireEvent.keyDown(code, { key: "ArrowRight" });
    const agent = screen.getByRole("tab", { name: "Written by your agent" });
    expect(document.activeElement).toBe(agent);
    expect(agent.tabIndex).toBe(0);
    expect(code.tabIndex).toBe(-1);
    expect(window.location.hash).toBe("#/overview?view=agent");
    expect(window.localStorage.getItem(OVERVIEW_VIEW_KEY)).toBe("agent");
    expect(await screen.findByRole("tabpanel", { name: "Written by your agent" })).toBeTruthy();
    fireEvent.keyDown(agent, { key: "Home" });
    expect(window.location.hash).toBe("#/overview?view=code");
    fireEvent.keyDown(code, { key: "End" });
    expect(agent.getAttribute("aria-selected")).toBe("true");
  });

  it("open the remembered view, and the address wins over it", async () => {
    window.localStorage.setItem(OVERVIEW_VIEW_KEY, "agent");
    setup(WRITTEN, "#/overview?view=code");
    expect((await screen.findByRole("tab", { name: "Read from the code" })).getAttribute("aria-selected")).toBe("true");
  });

  it("work where the browser blocks storage", async () => {
    const blocked = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    const write = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    setup(WRITTEN, "#/overview");
    fireEvent.click(await screen.findByRole("tab", { name: "Written by your agent" }));
    expect(await screen.findByTestId("page-written")).toBeTruthy();
    blocked.mockRestore();
    write.mockRestore();
  });

  it("are absent where graphvein.yaml rules the page out; only a direct link shows the server's sentence", async () => {
    const reason = "graphvein.yaml line 14 rules out text written by a model for this repository (understanding.allow: off).";
    const out: Raw = { ...NONE, allowed: false, reason, instruction: null, characters: null };
    setup(out);
    expect((await screen.findByTestId("overview-ruled-out")).textContent).toBe(reason);
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(screen.queryByTestId("page-none")).toBeNull();
    expect(screen.getByTestId("overview-parts")).toBeTruthy();
  });

  it("say nothing about it without such a link", async () => {
    window.localStorage.setItem(OVERVIEW_VIEW_KEY, "agent");
    setup({ ...NONE, allowed: false, reason: "ruled out" }, "#/overview");
    await waitFor(() => {
      expect(screen.queryByRole("tablist")).toBeNull();
    });
    expect(screen.queryByText("ruled out")).toBeNull();
  });

  it("are absent, and nothing is asked for, where this browser hides what the agent wrote", async () => {
    agentContent.shown = false;
    const { asked } = setup(WRITTEN);
    await screen.findByTestId("overview-parts");
    expect(screen.queryByRole("tablist")).toBeNull();
    expect(asked).toEqual([]);
  });
});

describe("without a page", () => {
  it("says what the page is, what the agent gets, and copies the instruction exactly", async () => {
    clipboard(true);
    const { asked } = setup(NONE);
    const none = await screen.findByTestId("page-none");
    expect(within(none).getByRole("heading").textContent).toBe("An overview in words, written by your own agent");
    expect(none.textContent).toContain("Your agent writes the page and names the code behind every statement. Graphvein checks that this code exists.");
    expect(none.textContent).toContain("Graphvein sends nothing itself. Your agent uses its own model and plan. It gets about 9,400 characters from Graphvein.");
    fireEvent.click(within(none).getByRole("button", { name: "Copy instruction" }));
    expect(await screen.findByText("Copied. Paste it into your agent.")).toBeTruthy();
    expect(written).toEqual([INSTRUCTION]);
    expect(asked.some((p) => p.package === true)).toBe(false);
  });

  it("shows the instruction as text where the browser refuses to copy", async () => {
    clipboard(false);
    setup(NONE);
    fireEvent.click(await screen.findByRole("button", { name: "Copy instruction" }));
    const sheet = await screen.findByRole("dialog", { name: "Instruction for your agent" });
    expect(sheet.textContent).toContain("Your browser did not allow copying. Select the text and copy it.");
    expect(within(sheet).getByTestId("sheet-text").textContent).toBe(INSTRUCTION);
  });

  it("asks for what the agent gets only when it is opened, and shows it as text", async () => {
    const { asked } = setup(NONE);
    fireEvent.click(await screen.findByRole("button", { name: "See what your agent gets" }));
    const text = await screen.findByTestId("sheet-text");
    expect(text.textContent).toContain("<img src=x onerror=alert(1)>");
    expect(text.querySelector("img")).toBeNull();
    expect(asked.filter((p) => p.package === true)).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByTestId("text-sheet")).toBeNull();
  });

  it("says why there is no instruction", async () => {
    setup({ ...NONE, instruction: null, no_instruction: "The files of shop are not on this computer. Your agent needs them to write a page." });
    expect((await screen.findByTestId("page-none")).textContent).toContain("The files of shop are not on this computer. Your agent needs them to write a page.");
    expect(screen.queryByRole("button", { name: "Copy instruction" })).toBeNull();
  });

  it("says that the repository is not indexed, and that a page is kept", async () => {
    setup({ ...WRITTEN, index: null, sections: [], instruction: null });
    expect((await screen.findByTestId("page-not-indexed")).textContent).toBe("This repository is not indexed yet.Written by Codex on 27 Dec 2026. Graphvein shows the page again after the next index run.");
  });

  it("prints the server's sentences about a file that cannot be read and one left aside", async () => {
    const reason = "The page in overview-page.json cannot be read (it has format 2; this version of Graphvein reads format 1). Graphvein leaves the file as it is.";
    const aside = ".graphvein/overview-page.json was left aside: Graphvein shows only pages that were handed in on this computer.";
    const why = "Your agent can write a new page once /home/ana/overview-page.json is moved away.";
    setup({ ...NONE, state: "unreadable", reason, left_aside: aside, instruction: null, no_instruction: why });
    const box = await screen.findByTestId("page-unreadable");
    expect([...box.querySelectorAll("p")].map((p) => p.textContent)).toEqual([reason, why, aside]);
    expect(within(box).queryByRole("button")).toBeNull();
  });

  it("offers the instruction for a damaged file, and a retry when the request fails", async () => {
    setup({ ...NONE, state: "unreadable", reason: "The page in overview-page.json cannot be read (line 12: invalid JSON). Have your agent write it again, or restore the file from a backup." });
    expect(await screen.findByRole("button", { name: "Copy instruction" })).toBeTruthy();
  });

  it("says that the page could not be loaded", async () => {
    let fail = true;
    setup(() => {
      if (fail) throw new ApiError("network", "the server did not answer");
      return WRITTEN;
    });
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("The page could not be loaded: the server did not answer. Retry");
    fail = false;
    fireEvent.click(within(alert).getByRole("button", { name: "Retry" }));
    expect(await screen.findByTestId("page-written")).toBeTruthy();
  });
});

describe("a page", () => {
  it("says who wrote it and what Graphvein checked", async () => {
    setup(WRITTEN);
    expect((await screen.findByTestId("page-header")).textContent).toContain("Written by Codex on 27 Dec 2026. Graphvein checked that the code it names exists; it did not check the sentences.");
    expect(screen.queryByTestId("page-changed")).toBeNull();
    expect(screen.queryByRole("button", { name: "Show the earlier page" })).toBeNull();
  });

  it("names your agent where the agent gave no name", async () => {
    setup({ ...WRITTEN, written: { at: "2026-12-27T10:09:40Z", agent: null, model: null } });
    expect((await screen.findByTestId("page-header")).textContent).toContain("Written by your agent on 27 Dec 2026.");
  });

  it("says whose word the model's name is", async () => {
    setup({ ...WRITTEN, written: { at: "2026-12-27T10:09:40Z", agent: "Codex", model: "gpt-5" } });
    fireEvent.focus(await screen.findByText("Codex"));
    expect((await screen.findByRole("tooltip")).textContent).toBe("Model, as Codex named it: gpt-5");
  });

  it("says below the code what Graphvein reads about a reference, with the uses it couldn't read", async () => {
    const facts = ["handled by createOrder", "writes Order (inferred)", "may use tables in other ways: Graphvein couldn't read 1 use"];
    const base = golden.sections[1]?.statements[0]?.refs[0];
    setup({ ...WRITTEN, sections: withStatement({ refs: [{ ...base, facts }] }) });
    await screen.findByTestId("page-written");
    fireEvent.click(number(/^1 reference for: /));
    const panel = screen.getByTestId("references");
    expect(within(panel).getByTestId("reference-facts").textContent).toBe("handled by createOrder · writes Order (inferred) · may use tables in other ways: Graphvein couldn't read 1 use");
    expect(panel.lastElementChild).toBe(within(panel).getByTestId("reference-facts"));
  });

  it("draws the agent's text as characters: no markup, no link, no picture", async () => {
    const text = "<img src=x onerror=alert(1)> [docs](https://evil.example/a) ![p](https://evil.example/p.png) `<b>code</b>` javascript:alert(1)";
    setup({ ...WRITTEN, sections: withStatement({ text }) });
    const statement = (await screen.findAllByTestId("statement"))[0] as HTMLElement;
    expect(statement.querySelector("p")?.textContent).toContain("<img src=x onerror=alert(1)> [docs](https://evil.example/a) ![p](https://evil.example/p.png) <b>code</b> javascript:alert(1)");
    expect(statement.querySelectorAll("a, img, b, script, iframe")).toHaveLength(0);
    expect(statement.querySelector("code")?.textContent).toBe("<b>code</b>");
  });

  it("opens the references beside the statement and asks for the first one's code", async () => {
    const { sources } = setup(WRITTEN);
    await screen.findByTestId("page-written");
    expect(sources).toEqual([]);
    const two = number("2 references for: Read createOrder first.");
    expect(two.textContent).toBe("2");
    fireEvent.click(two);
    const panel = screen.getByRole("complementary", { name: "References" });
    expect(two.getAttribute("aria-expanded")).toBe("true");
    expect(two.getAttribute("aria-controls")).toBe(panel.id);
    expect(within(panel).getByRole("heading").textContent).toBe("2 references");
    expect(within(panel).getAllByTestId("reference").map((r) => r.textContent)).toEqual(["createOrderfunctionservices/orders/src/app.ts:22", "orders.mddocumentdocs/orders.md:8"]);
    await waitFor(() => {
      expect(sources).toEqual([expect.objectContaining({ id: "function:services/orders/src/app.ts#createOrder" })]);
    });
    // A second press closes it.
    fireEvent.click(two);
    expect(screen.queryByTestId("references")).toBeNull();
  });

  it("moves through the references with the arrow keys, shows a document's lines without a request, and closes with Escape", async () => {
    const { sources } = setup({ ...WRITTEN, documents: [{ file: "docs/orders.md", first_line: 8, lines: ["## Orders <script>alert(1)</script>", "", "[x](https://evil.example)"] }] });
    await screen.findByTestId("page-written");
    const two = number("2 references for: Read createOrder first.");
    fireEvent.click(two);
    const [first, second] = within(screen.getByTestId("references")).getAllByRole("button", { name: /createOrder|orders\.md/ });
    await waitFor(() => {
      expect(sources).toHaveLength(1);
    });
    first?.focus();
    fireEvent.keyDown(first as HTMLElement, { key: "ArrowDown" });
    expect(document.activeElement).toBe(second);
    const lines = screen.getByRole("region", { name: "Lines 8 to 10 of docs/orders.md" });
    expect(lines.textContent).toContain("## Orders <script>alert(1)</script>");
    expect(lines.querySelectorAll("a, script")).toHaveLength(0);
    expect(sources).toHaveLength(1);
    fireEvent.keyDown(second as HTMLElement, { key: "Escape" });
    expect(screen.queryByTestId("references")).toBeNull();
    expect(document.activeElement).toBe(two);
  });

  it("opens a single reference with its code at once", async () => {
    const { sources } = setup(WRITTEN);
    await screen.findByTestId("page-written");
    fireEvent.click(number(/^1 reference for: /));
    expect(within(screen.getByTestId("references")).getByRole("heading").textContent).toBe("1 reference");
    await waitFor(() => {
      expect(sources).toHaveLength(1);
    });
  });

  it("says why a reference has no code and asks for none", async () => {
    const base = golden.sections[0]?.statements[0]?.refs[0];
    const gone = { ...base, node: null, ide: null, state: "gone", reason: "chargeCard is no longer in services/billing/card.ts." };
    const { sources } = setup({ ...WRITTEN, changed: 1, reasons: [{ text: gone.reason, statements: 1 }], sections: withStatement({ state: "gone", reason: gone.reason, refs: [gone] }) });
    await screen.findByTestId("page-written");
    fireEvent.click(number(/^1 reference for: /));
    const panel = screen.getByTestId("references");
    expect(within(panel).getByTestId("reference-without-code").textContent).toBe(gone.reason);
    expect(within(panel).queryByTestId("ide-button")).toBeNull();
    expect(sources).toEqual([]);
    const page = parseOverviewPage(WRITTEN);
    const ref = page.sections[1]?.statements[0]?.refs[1];
    if (ref === undefined) throw new Error("fixture changed");
    expect(withoutCode(ref, { ...page.ide, available: false })).toBe("The files of this repository are not on this computer, so the document is not shown.");
    expect(withoutCode({ ...ref, kind: "link" }, page.ide)).toBe("This connection between two parts has no single line of code. Architecture shows the calls behind it.");
    expect(withoutCode({ ...ref, kind: "outside" }, page.ide)).toBe("Graphvein has no single line of code for this outside system.");
  });

  it("opens the references below the statement in a narrow window, and code when a row is chosen", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener: () => undefined, removeEventListener: () => undefined }));
    const { sources } = setup(WRITTEN);
    await screen.findByTestId("page-written");
    fireEvent.click(number("2 references for: Read createOrder first."));
    const box = screen.getByRole("group", { name: "References" });
    expect(box.closest('[data-testid="statement"]')?.textContent).toContain("Read createOrder first.");
    expect(sources).toEqual([]);
    fireEvent.click(within(box).getByRole("button", { name: /createOrder/ }));
    await waitFor(() => {
      expect(sources).toHaveLength(1);
    });
  });

  it("marks a statement whose code changed, and lists each reason once", async () => {
    const reason = "orders-service now has 4 routes; it had 3 when this was written.";
    setup({ ...WRITTEN, changed: 1, total: 2, reasons: [{ text: reason, statements: 1 }], new_since: ["billing", "invoices", "refunds", "stock"], sections: withStatement({ state: "changed", reason }) });
    const line = await screen.findByTestId("page-changed");
    expect(line.textContent).toBe("1 of 2 statements refers to code that has changed since.");
    expect(screen.getAllByRole("img", { name: reason })).toHaveLength(1);
    expect(screen.getByTestId("page-new").textContent).toBe("New since then: billing, invoices, refunds and 1 more");
    fireEvent.click(within(line).getByRole("button"));
    expect((await screen.findByTestId("page-reasons")).textContent).toBe(reason);
  });

  it("shows the earlier page and the current one again", async () => {
    const { asked } = setup({ ...WRITTEN, has_previous: true });
    fireEvent.click(await screen.findByRole("button", { name: "Show the earlier page" }));
    expect(await screen.findByRole("button", { name: "Show the current page" })).toBeTruthy();
    expect(asked.filter((p) => p.previous === true)).toHaveLength(1);
  });

  it("explains a button that cannot copy", async () => {
    clipboard(true);
    setup({ ...WRITTEN, instruction: null, no_instruction: "The files of shop are not on this computer. Your agent needs them to write a page." });
    const again = await screen.findByRole("button", { name: "Write it again" });
    expect(again.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(again);
    expect(written).toEqual([]);
  });

  it("appears without a new index run, and an open statement stays open while it still stands", async () => {
    let page = NONE;
    const { poll } = setup(() => page);
    await screen.findByTestId("page-none");
    page = WRITTEN;
    act(poll);
    await screen.findByTestId("page-written");
    fireEvent.click(number("2 references for: Read createOrder first."));
    page = { ...WRITTEN, sections: [golden.sections[1]] };
    act(poll);
    await waitFor(() => {
      expect(screen.getAllByTestId("statement")).toHaveLength(1);
    });
    expect(screen.getByTestId("references")).toBeTruthy();
    page = { ...WRITTEN, sections: [golden.sections[0]] };
    act(poll);
    await waitFor(() => {
      expect(screen.queryByTestId("references")).toBeNull();
    });
  });
});
