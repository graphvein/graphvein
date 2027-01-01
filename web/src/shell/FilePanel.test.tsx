import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { PAGE_LINES, parseSource, type SourcePageFetcher } from "@/api/source";
import { FilePanel, columns, pagesFor, type PanelTarget } from "@/shell/FilePanel";
import { sourceBody } from "@/test/sourceFixtures";

const mark = { q: "retry", regexp: false, caseSensitive: false };
const target: PanelTarget = { repository: "app", id: "file:a.ts#a.ts", file: "src/a.ts", line: 900, mark, found: true };

/** serve answers pages of a file whose given lines hold "retry". */
function serve(total: number, hits: readonly number[], state = "exact") {
  return vi.fn<SourcePageFetcher>((p) => {
    const lines = Array.from({ length: Math.min(PAGE_LINES, total - p.from + 1) }, (_, i) => (hits.includes(p.from + i) ? "  retry();" : `line ${String(p.from + i)}`));
    const body = sourceBody({ first_line: p.from, lines, line_count: total, state }) as { source: Record<string, unknown> };
    body.source.marks = hits.filter((h) => h >= p.from && h < p.from + lines.length).map((line) => ({ line, ranges: [[2, 7]] }));
    return Promise.resolve(parseSource(body));
  });
}

function show(t: PanelTarget | null, fetcher: SourcePageFetcher) {
  return <FilePanel target={t} title="t" actions={null} empty="Select a row to see its file." onClose={() => undefined} fetcher={fetcher} />;
}

describe("FilePanel", () => {
  it("knows the pages of a range and the width of a text", () => {
    expect(pagesFor(1, 400)).toEqual([1]);
    expect(pagesFor(390, 410)).toEqual([1, 401]);
    expect([columns("a\tb"), columns("日本"), columns("")]).toEqual([5, 4, 0]);
  });

  it("goes to the line of a long file, marks its matches and keeps the pages it read", async () => {
    const fetcher = serve(5000, [900, 903]);
    const { rerender } = render(show(target, fetcher));
    await waitFor(() => {
      expect(screen.getAllByTestId("panel-mark").map((m) => m.textContent)).toEqual(["retry", "retry"]);
    });
    expect(fetcher.mock.calls.map(([p]) => p.from)).toContain(801);
    expect(fetcher.mock.calls[0]?.[0]).toMatchObject({ id: "file:a.ts#a.ts", repository: "app", mark });
    const box = screen.getByTestId("panel-lines");
    expect(box.scrollTop).toBeGreaterThan(890 * 21);
    expect(box.querySelector('[data-on="true"]')?.getAttribute("data-line")).toBe("900");
    // Only the lines in view are drawn.
    expect(box.querySelectorAll("[data-line]").length).toBeLessThan(80);
    const asked = fetcher.mock.calls.length;
    rerender(show({ ...target, line: 903 }, fetcher));
    await waitFor(() => {
      expect(box.querySelector('[data-on="true"]')?.getAttribute("data-line")).toBe("903");
    });
    expect(fetcher.mock.calls.length).toBe(asked);
    // Scrolling asks for the page that comes into view.
    box.scrollTop = 3000 * 21;
    fireEvent.scroll(box);
    await waitFor(() => {
      expect(box.querySelector('[data-line="3001"]')?.textContent).toContain("line 3001");
    });
    expect(fetcher.mock.calls.map(([p]) => p.from)).toContain(2801);
  });

  it("points at no line when the file is another one", async () => {
    const { rerender } = render(show(target, serve(5000, [12])));
    expect((await screen.findByTestId("panel-note")).textContent).toBe("This file changed after the search.");
    expect(screen.getByTestId("panel-lines").querySelector('[data-on="true"]')).toBeNull();
    rerender(show({ ...target, id: "function:a.ts#f", found: false }, serve(5000, [], "changed")));
    await waitFor(() => {
      expect(screen.getByTestId("panel-note").textContent).toBe("This file changed since the index. The line may have moved.");
    });
  });

  it("says in its head that Graphvein hides passwords, when a line has one", async () => {
    render(show({ ...target, line: 1, mark: null, found: false }, () => Promise.resolve(parseSource(sourceBody({ hidden: true })))));
    expect((await screen.findByTestId("panel-hidden")).getAttribute("aria-label")).toBe("Graphvein hides passwords and tokens");
  });

  it("says why it shows no file", async () => {
    const { rerender } = render(show(null, serve(1, [])));
    expect(screen.getByTestId("panel-message").textContent).toBe("Select a row to see its file.");
    rerender(show(target, () => Promise.resolve(parseSource(sourceBody({ state: "missing", lines: [], line_count: null })))));
    await waitFor(() => {
      expect(screen.getByTestId("panel-message").textContent).toBe("src/a.ts is not there any more.");
    });
    rerender(show({ ...target, id: "file:b.ts#b.ts" }, () => Promise.reject(new ApiError("http", "not_found: no node", 404, "not_found"))));
    await waitFor(() => {
      expect(screen.getByTestId("panel-message").textContent).toBe("This entry is not in the index any more. Search again.");
    });
  });
});
