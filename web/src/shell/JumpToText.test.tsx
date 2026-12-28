import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { SearchAnswer, SearchFetcher } from "@/api/search";
import { SEARCH_KINDS } from "@/api/search";
import type { TextAnswer, TextFetcher } from "@/api/searchText";
import { parseSource, type SourcePageFetcher } from "@/api/source";
import { editorNav, resetEditorLinks } from "@/components/EditorLink";
import { EditorProvider } from "@/hooks/useEditor";
import { JumpToDialog } from "@/shell/JumpTo";
import { PANEL_KEY } from "@/shell/jumpModel";
import { ideFetcher, ideInfo } from "@/test/ideFixtures";
import { sourceBody } from "@/test/sourceFixtures";
import { functionPlace, textAnswer, textFile, textMatch } from "@/test/textFixtures";

function names(q: string, found: boolean): SearchAnswer {
  const totals = Object.fromEntries(SEARCH_KINDS.map((k) => [k, k === "symbol" && found ? 1 : 0]));
  const member = { repository: "app", checkout: true, ide: { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "builtin" }, searched: { indexed: true, files: 12, files_not_read: 0, scanner_gaps: 0 }, totals };
  const item = { kind: "symbol" as const, repository: "app", id: "function:src/a.ts#retryAll", label: "retryAll", tier: "prefix", match_key: "name", file: "src/a.ts", line: 3, ide: null, method: null, path: null, prefix_unknown: null, test: null, node_kind: "function", qualified_name: "retryAll", source: null, language: null, number: null };
  return { project: null, query: q, kinds: [...SEARCH_KINDS], members: [member], totals, groups: found ? [{ kind: "symbol", available: true, unavailable: [], total: 1, best_tier: "prefix", truncated: false, items: [item] }] : [] };
}

const found = textAnswer([textFile("src/a.ts", [textMatch(3, "retry one", "retry", functionPlace("retryAll")), textMatch(9, "retry two", "retry")]), textFile("src/b.ts", [textMatch(1, "retry three", "retry")])]);

function setup(over: { names?: SearchFetcher; text?: TextFetcher; onOpenChange?: (o: boolean) => void } = {}) {
  const text = vi.fn<TextFetcher>(over.text ?? (() => Promise.resolve(found)));
  const page = vi.fn<SourcePageFetcher>(() => Promise.resolve(parseSource(sourceBody())));
  const onOpenChange = vi.fn(over.onOpenChange);
  const view = render(
    <EditorProvider fetcher={ideFetcher(ideInfo())}>
      <JumpToDialog served="app" open onOpenChange={onOpenChange} searchFetcher={over.names ?? ((p) => Promise.resolve(names(p.q, p.q !== "nowhere")))} textFetcher={text} pageFetcher={page} />
    </EditorProvider>,
  );
  const input = screen.getByTestId<HTMLInputElement>("jump-input");
  const type = async (q: string) => {
    fireEvent.change(input, { target: { value: q } });
    await waitFor(() => {
      expect(screen.getByTestId("jump-status").textContent).toMatch(/^(Searched|Text|Results)/);
    });
  };
  const key = (k: string, more: Partial<KeyboardEventInit> = {}) => fireEvent.keyDown(input, { key: k, ...more });
  const selectedLine = () => screen.getAllByTestId("text-row").findIndex((r) => r.getAttribute("aria-selected") === "true");
  return { text, page, onOpenChange, input, type, key, selectedLine, view };
}

afterEach(() => {
  window.localStorage.clear();
  resetEditorLinks();
  vi.restoreAllMocks();
});

describe("Text in files", () => {
  it("searches on Enter when no name fits, and never while typing", async () => {
    const s = setup();
    await s.type("nowhere");
    expect(screen.getByTestId("jump-search-files").getAttribute("aria-selected")).toBe("true");
    expect(s.text).not.toHaveBeenCalled();
    s.key("Enter");
    await screen.findAllByTestId("text-row");
    expect(s.text.mock.calls.map(([p]) => [p.q, p.scope, p.offset, p.limit])).toEqual([["nowhere", "production", 0, 100]]);
    expect(screen.getByTestId("jump-status").textContent).toBe("Text matches, not facts · 3 lines in 2 files · 12 files searched");
    fireEvent.change(s.input, { target: { value: "nowhere2" } });
    expect(screen.getByTestId("jump-status").textContent).toBe("Results for “nowhere”");
    expect(s.text).toHaveBeenCalledTimes(1);
    s.key("Enter");
    await waitFor(() => {
      expect(s.text).toHaveBeenCalledTimes(2);
    });
  });

  it("does nothing on Enter while the names are still on their way", () => {
    const s = setup({ names: () => new Promise(() => undefined) });
    fireEvent.change(s.input, { target: { value: "retry" } });
    s.key("Enter");
    expect(s.text).not.toHaveBeenCalled();
    s.key("Enter", { shiftKey: true });
    expect(s.text).toHaveBeenCalledTimes(1);
  });

  it("switches both ways with Shift+Enter and keeps both results", async () => {
    const s = setup();
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    s.key("ArrowDown");
    expect(s.selectedLine()).toBe(1);
    expect(screen.getByTestId("side-text").getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByTestId("side-names").textContent).toBe("Routes & symbols1");
    s.key("Enter", { shiftKey: true });
    expect(screen.getAllByTestId("jump-row")).toHaveLength(1);
    expect(screen.getByTestId("side-text").textContent).toBe("Text in files3");
    s.key("Enter", { shiftKey: true });
    expect(s.selectedLine()).toBe(1);
    expect(s.text).toHaveBeenCalledTimes(1);
    // Tab goes from file to file.
    s.key("Tab");
    expect(s.selectedLine()).toBe(2);
    s.key("Tab");
    expect(s.selectedLine()).toBe(0);
  });

  it("shows on F1 what the search did not read and leaves Tab to the rows", async () => {
    const s = setup({ text: () => Promise.resolve({ ...found, long_lines: 5 }) });
    await s.type("retry");
    s.key("F1");
    expect(screen.getByTestId("text-reach-said").textContent).toBe("");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    s.input.focus();
    s.key("F1");
    const said = "5 lines are longer than 4,096 bytes: only the start was searched.";
    expect(screen.getByTestId("text-reach-said").textContent).toBe(said);
    expect((await screen.findByRole("tooltip")).textContent).toBe(said);
    expect(document.activeElement).toBe(s.input);
    // The first Esc closes the note, not the text.
    s.key("Escape");
    expect(screen.getByTestId("text-reach-said").textContent).toBe("");
    expect(screen.getByTestId("side-text").getAttribute("aria-pressed")).toBe("true");
    s.key("F1");
    s.key("Tab");
    expect(screen.getByTestId("text-reach-said").textContent).toBe("");
    expect(s.selectedLine()).toBe(2);
  });

  it("goes back to the names on Esc before it closes", async () => {
    const s = setup();
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    s.key("Escape");
    expect(s.onOpenChange).not.toHaveBeenCalled();
    expect(screen.getAllByTestId("jump-row")).toHaveLength(1);
    s.key("Escape");
    expect(s.onOpenChange).toHaveBeenCalledWith(false);
  });

  it("searches again at once when a chip or an option changes", async () => {
    const s = setup();
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    fireEvent.click(screen.getAllByTestId("text-scope")[1] as HTMLElement);
    fireEvent.click(screen.getByTestId("text-case"));
    fireEvent.click(screen.getByTestId("text-regexp"));
    fireEvent.click(screen.getByTestId("text-folder"));
    const path = screen.getByTestId("text-path");
    fireEvent.change(path, { target: { value: " src " } });
    fireEvent.keyDown(path, { key: "Enter" });
    await waitFor(() => {
      expect(s.text).toHaveBeenCalledTimes(5);
    });
    expect(s.text.mock.calls[4]?.[0]).toMatchObject({ q: "retry", scope: "test", caseSensitive: true, regexp: true, path: "src" });
    // Closing the field drops the folder.
    fireEvent.click(screen.getByTestId("text-folder"));
    await waitFor(() => {
      expect(s.text.mock.calls[5]?.[0].path).toBe("");
    });
  });

  it("aborts the search before a new one, on Esc and when the palette closes", async () => {
    const signals: AbortSignal[] = [];
    const answers: ((a: TextAnswer) => void)[] = [];
    const s = setup({
      text: (_, o) => {
        if (o.signal !== undefined) signals.push(o.signal);
        return new Promise((ok) => answers.push(ok));
      },
    });
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    expect(screen.getByTestId("text-searching").textContent).toBe("Searching in all files for “retry”…");
    fireEvent.click(screen.getByTestId("text-case"));
    expect(signals.map((x) => x.aborted)).toEqual([true, false]);
    // The late answer of the first search is not shown.
    await act(async () => {
      answers[0]?.(found);
      await Promise.resolve();
    });
    expect(screen.queryAllByTestId("text-row")).toHaveLength(0);
    s.key("Escape");
    expect(signals[1]?.aborted).toBe(true);
    s.key("Enter", { shiftKey: true });
    s.view.unmount();
    expect(signals[2]?.aborted).toBe(true);
  });

  it("shows the next lines below those it has", async () => {
    const first = { ...found, total: { lines: 4, files: 3 } };
    const s = setup({ text: (p) => Promise.resolve(p.offset === 0 ? first : textAnswer([textFile("src/c.ts", [textMatch(7, "retry four", "retry")])], { offset: 3, total: first.total })) });
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    expect((await screen.findByTestId("text-more")).textContent).toBe("Show the next 1 of 4 lines");
    for (let i = 0; i < 9; i++) s.key("ArrowDown");
    s.key("Enter");
    await waitFor(() => {
      expect(screen.getAllByTestId("text-row")).toHaveLength(4);
    });
    expect(s.text.mock.calls[1]?.[0].offset).toBe(3);
    expect(s.selectedLine()).toBe(3);
    expect(screen.queryByTestId("text-more")).toBeNull();
  });

  it("offers the kinds of files that have the text", async () => {
    const none = textAnswer([]);
    const s = setup({ text: (p) => Promise.resolve(p.scope === "production" ? { ...none, by_scope: { ...none.by_scope, generated: { lines: 6, files: 1 } } } : found) });
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    fireEvent.click(await screen.findByText("Show 6 lines in generated files"));
    await screen.findAllByTestId("text-row");
    expect(s.text.mock.calls[1]?.[0].scope).toBe("generated");
  });

  it("marks an answer whose files were not all read in full", async () => {
    const s = setup({ text: (p) => Promise.resolve(p.scope === "test" ? { ...found, long_lines: 5 } : found) });
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    expect(screen.queryByTestId("text-reach")).toBeNull();
    fireEvent.click(screen.getAllByTestId("text-scope")[1] as HTMLElement);
    expect((await screen.findByTestId("text-reach")).getAttribute("aria-label")).toBe("5 lines are longer than 4,096 bytes: only the start was searched.");
  });

  it("says what is wrong with an expression", async () => {
    const s = setup({ text: () => Promise.reject(new Error('bad_request: "(" is not a regular expression Go can read')) });
    await s.type("(");
    s.key("Enter", { shiftKey: true });
    expect((await screen.findByTestId("text-failed")).textContent).toBe('"(" is not a regular expression Go can read.');
  });

  it("asks for the editor once and opens the line in the one picked", async () => {
    const opened: string[] = [];
    vi.spyOn(editorNav, "open").mockImplementation((href) => opened.push(href));
    const zed = textAnswer(found.files.map((f) => ({ ...f, matches: f.matches.map((m) => ({ ...m, ide: m.ide === null ? null : { ...m.ide, link: m.ide.link.replace("vscode:", "zed:") } })) })));
    const s = setup({ text: (p) => Promise.resolve(p.editor === "zed" ? zed : found) });
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    s.key("ArrowDown");
    s.key("Enter");
    fireEvent.click(await screen.findByTestId("editor-chooser-zed"));
    await waitFor(() => {
      expect(opened).toEqual(["zed://file/r/9"]);
    });
    // The palette stays, on the same line, with the keys in the search box.
    expect(s.onOpenChange).not.toHaveBeenCalled();
    expect(s.selectedLine()).toBe(1);
    await waitFor(() => {
      expect(document.activeElement).toBe(s.input);
    });
  });
});

describe("the side panel", () => {
  it("opens with the right arrow at the end of the text only, follows the row and is remembered", async () => {
    const s = setup();
    await s.type("retry");
    s.key("Enter", { shiftKey: true });
    await screen.findAllByTestId("text-row");
    s.input.setSelectionRange(2, 2);
    s.key("ArrowRight");
    expect(screen.queryByTestId("jump-panel")).toBeNull();
    s.input.setSelectionRange(5, 5);
    s.key("ArrowRight");
    expect(screen.getByTestId("jump-panel").getAttribute("data-file")).toBe("src/a.ts");
    expect(s.page.mock.calls[0]?.[0]).toMatchObject({ id: "file:src/a.ts#src/a.ts", from: 1, repository: "app", mark: { q: "retry" } });
    expect(window.localStorage.getItem(PANEL_KEY)).toBe("open");
    // The place moves from the row into the panel's head.
    expect(screen.queryAllByTestId("text-place")).toHaveLength(0);
    expect(screen.getByTestId("jump-panel").textContent).toContain("retryAll");
    s.key("Tab");
    expect(screen.getByTestId("jump-panel").getAttribute("data-file")).toBe("src/b.ts");
    // The pointer does not change the file on its way to the panel; a click does.
    const rows = screen.getAllByTestId("text-row");
    fireEvent.mouseMove(rows[0] as HTMLElement);
    expect(s.selectedLine()).toBe(2);
    fireEvent.click(rows[0] as HTMLElement);
    expect(s.selectedLine()).toBe(0);
    s.input.setSelectionRange(0, 0);
    s.key("ArrowLeft");
    expect(screen.getByTestId("jump-panel")).toBeTruthy();
    s.input.setSelectionRange(5, 5);
    s.key("ArrowLeft");
    expect(screen.queryByTestId("jump-panel")).toBeNull();
    expect(window.localStorage.getItem(PANEL_KEY)).toBeNull();
  });

  it("shows the file of a symbol, and starts open when it was left open", async () => {
    window.localStorage.setItem(PANEL_KEY, "open");
    const s = setup();
    expect(screen.getByTestId("panel-message").textContent).toBe("Select a row to see its file.");
    await s.type("retry");
    await waitFor(() => {
      expect(screen.getByTestId("jump-panel").getAttribute("data-file")).toBe("src/a.ts");
    });
    expect(s.page.mock.calls[0]?.[0]).toMatchObject({ id: "function:src/a.ts#retryAll", mark: { q: "retry" } });
    expect(screen.getByTestId("panel-toggle").getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByTestId("panel-close"));
    expect(screen.queryByTestId("jump-panel")).toBeNull();
  });
});
