import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import type { IndexRun, IndexRunClient } from "@/api/indexRun";
import type { StatusFetcher } from "@/hooks/useStatus";
import { AppShell } from "@/shell/AppShell";
import { fakeClient } from "@/test/apiFixtures";
import { goldenStatus } from "@/test/fixtures";
import { runDoc } from "@/test/indexRunFixtures";
import { fakeSchemaClient, summaryGolden } from "@/test/schemaFixtures";

const text = "this index was made by an earlier version of Graphvein; re-index it to use it (Re-index in the app, or graphvein index)";

describe("an index of an earlier version", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(document, "visibilityState", "get").mockImplementation(() => "visible");
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("is named in place of every view and re-indexed from there, with its stages", async () => {
    window.location.hash = "#/api";
    let upgraded = false;
    const fetcher: StatusFetcher = () => (upgraded ? Promise.resolve(goldenStatus("fresh")) : Promise.reject(new ApiError("http", `older_store: ${text}`, 409, "older_store")));
    let next: IndexRun = runDoc("free");
    const start = vi.fn(() => {
      next = runDoc("held_here", { id: "J1", phase: "parsing", progress: { done: 10, total: 20, unit: "files" } });
      return Promise.resolve(next);
    });
    const runClient: IndexRunClient = { fetch: () => Promise.resolve(next), start };
    const summary = vi.fn(() => (upgraded ? Promise.resolve(summaryGolden("fixture")) : Promise.reject(new ApiError("http", `older_store: ${text}`, 409, "older_store"))));
    render(<AppShell fetcher={fetcher} client={fakeClient()} runClient={runClient} schemaClient={{ ...fakeSchemaClient({ summary: summaryGolden("fixture") }), summary }} />);
    const settle = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));
    await settle();
    const page = screen.getByTestId("older-index");
    expect(page.textContent).toContain("Made by an earlier version of Graphvein");
    expect(screen.queryByTestId("server-banner")).toBeNull();
    expect(screen.getByTestId("freshness-badge").textContent).toBe("Re-index required");
    // Both buttons work: the page's and the top bar's.
    expect(screen.getByTestId("reindex-slot").getAttribute("data-slot-kind")).toBe("idle");
    const button = page.querySelector("button");
    if (button === null) throw new Error("no button");
    fireEvent.click(button);
    await settle();
    expect(start).toHaveBeenCalledOnce();
    expect(page.textContent).toContain("Parsing");
    expect(page.textContent).toContain("10 / 20 files");
    upgraded = true;
    next = runDoc("free", { id: "J1", state: "committed", ended_at: "2026-11-03T15:01:00Z", phase: null, run: { id: "R2", finished_at: "2026-11-03T15:01:00Z" } });
    await settle(1000);
    await settle();
    expect(screen.queryByTestId("older-index")).toBeNull();
    // What was refused before is asked for again.
    expect(await summary.mock.results.at(-1)?.value).toEqual(summaryGolden("fixture"));
  });
});
