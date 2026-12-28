import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { DecisionsClient, ListParams } from "@/api/decisions";
import type { Preview, QuestionsClient } from "@/api/questions";
import { DecisionsClientContext, NamedInDecisions } from "@/components/NamedInDecisions";
import type { StatusView } from "@/hooks/useStatus";
import { DecisionsSection } from "@/sections/decisions/DecisionsSection";
import { LEFT_KEY } from "@/sections/decisions/FolderQuestion";
import { fakeDecisionsClient, rawId, SHOP, type Made } from "@/test/decisionFixtures";
import { goldenStatus } from "@/test/fixtures";

const OK: StatusView = { kind: "ok", status: goldenStatus("fresh") };

function page(client: DecisionsClient = fakeDecisionsClient(), questions?: QuestionsClient) {
  return render(<DecisionsSection status={OK} client={client} questions={questions} />);
}

const rows = () => screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"));

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, "", "#/decisions");
});

describe("DecisionsSection", () => {
  it("opens with the first look: number, how they stand, newest, proposed, code named by most", async () => {
    page();
    const look = await screen.findByTestId("first-look");
    expect(look.textContent).toContain("4records in docs/adr");
    const newest = within(look).getByRole("region", { name: "Newest" });
    expect(within(newest).getAllByRole("button").map((b) => b.textContent)).toEqual(["0004Send mail through a provider5 Mar 2026", "0002Send mail from a queue1 Feb 2026", "0001Keep orders in Postgres10 Jan 2026"]);
    expect(within(within(look).getByRole("region", { name: "Proposed" })).getAllByRole("button")).toHaveLength(1);
    // Code that one record names is not "named by most records".
    const named = await screen.findByTestId("most-named");
    expect(named.textContent).toContain("services/orders/store.go");
    expect(named.textContent).toContain("3 records");
    expect(named.textContent).not.toContain("once.go");
  });

  it("shows each status as the file writes it, and groups only agreed ones", async () => {
    page();
    await screen.findByTestId("first-look");
    expect(rows()).toEqual(["0004 Send mail through a provider, Proposed", "0003 Cache prices, Accepted, for the first release only", "0002 Send mail from a queue, Replaced, Accepted", "0001 Keep orders in Postgres, Accepted"]);
    const filters = within(screen.getByRole("group", { name: "Status" })).getAllByRole("button");
    expect(filters.map((b) => b.textContent)).toEqual(["All 4", "Accepted 1", "Proposed 1", "Replaced 1", "Other wording 1"]);
    fireEvent.click(screen.getByRole("button", { name: "Replaced 1" }));
    expect(rows()).toEqual(["0002 Send mail from a queue, Replaced, Accepted"]);
    expect(window.location.hash).toBe("#/decisions?status=replaced");
    expect(screen.getByTestId("decision-row").textContent).toContain("Replaced by 0004 Send mail through a provider");
  });

  it("says a status most records share once, in the header", async () => {
    const more: Made[] = [5, 6, 7, 8].map((n) => ({ path: `docs/adr/000${String(n)}-more.md`, title: `More ${String(n)}`, status: "Accepted (reviewed)", group: "accepted" }));
    page(fakeDecisionsClient([...SHOP, ...more]));
    await screen.findByTestId("first-look");
    expect(screen.getAllByTestId("row-status").map((s) => s.textContent)).toEqual(["5 Mar 2026·Proposed", "Accepted, for the first release only", "1 Feb 2026·Replaced by 0004 Send mail through a provider", "10 Jan 2026"]);
    // A search in the statuses shows the words it found.
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "reviewed" } });
    expect(screen.getAllByTestId("row-status").map((s) => s.textContent)).toEqual(Array.from({ length: 4 }, () => "Accepted (reviewed)"));
  });

  it("says in one closed line which files of a record folder are not listed", async () => {
    const left = [
      { path: "docs/adr/README.md", reason: "index" },
      { path: "docs/adr/template.md", reason: "template" },
      ...[1, 2, 3, 4, 5, 6, 7].map((n) => ({ path: `docs/adr/notes-${String(n)}.md`, reason: "document" })),
      { path: "docs/adr/0009-old.rst", reason: "other_format" },
    ];
    const asked: (ListParams | string)[] = [];
    const { unmount } = page(fakeDecisionsClient(SHOP, { leftOut: left }, asked));
    const line = await screen.findByTestId("left-out-line");
    expect(line.textContent).toBe("1 file in docs/adr was not read, 9 are not decision records");
    expect(line.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByTestId("left-out-list")).toBeNull();
    fireEvent.click(line);
    const list = screen.getByTestId("left-out-list");
    // What may be a record first, then what a status would make one.
    expect(within(list).getAllByTestId("left-out-cause").map((c) => c.textContent)).toEqual([
      "1 has a format Graphvein does not read. It reads Markdown and AsciiDoc.",
      "7 state no status. A file with a status is listed as a decision.",
      "1 is a template for new records.",
      "1 is an overview of a folder.",
    ]);
    expect(list.textContent).toContain("docs/adr/notes-5.md");
    expect(list.textContent).not.toContain("docs/adr/notes-6.md");
    fireEvent.click(within(list).getByRole("button", { name: "Show all 7" }));
    expect(list.textContent).toContain("docs/adr/notes-7.md");
    // The choice is remembered in this browser.
    unmount();
    page(fakeDecisionsClient(SHOP, { leftOut: left.slice(0, 1) }));
    expect((await screen.findByTestId("left-out-line")).textContent).toBe("1 file in docs/adr is not a decision record");
    expect(screen.getByTestId("left-out-line").getAttribute("aria-expanded")).toBe("true");
  });

  it("has no such line and asks for nothing when every file is listed", async () => {
    const asked: (ListParams | string)[] = [];
    page(fakeDecisionsClient(SHOP, {}, asked));
    await screen.findByTestId("most-named");
    expect(screen.queryByTestId("left-out-line")).toBeNull();
    expect(asked).not.toContain("left_out");
  });

  it("names the files left out where no record was found", async () => {
    page(fakeDecisionsClient([], { leftOut: [{ path: "docs/adr/0001-a.rst", reason: "other_format" }, { path: "rfcs/0001-b.rst", reason: "other_format" }] }));
    expect((await screen.findByTestId("left-out-line")).textContent).toBe("2 files in folders for decision records were not read");
  });

  it("searches titles and statuses", async () => {
    page();
    await screen.findByTestId("first-look");
    const box = screen.getByRole("searchbox");
    fireEvent.change(box, { target: { value: "first release" } });
    expect(rows()).toEqual(["0003 Cache prices, Accepted, for the first release only"]);
    fireEvent.change(box, { target: { value: "nothing like it" } });
    expect(screen.queryAllByRole("option")).toHaveLength(0);
    expect(screen.getByText("No record matches.")).toBeTruthy();
  });

  it("opens a record from the keyboard and closes it with Esc", async () => {
    page();
    await screen.findByTestId("first-look");
    fireEvent.keyDown(document.body, { key: "/" });
    expect(document.activeElement).toBe(screen.getByRole("searchbox"));
    fireEvent.keyDown(screen.getByRole("searchbox"), { key: "ArrowDown" });
    const list = screen.getByRole("listbox", { name: "Decision records" });
    expect(document.activeElement).toBe(list);
    fireEvent.keyDown(list, { key: "End" });
    expect(window.location.hash).toContain("0001-keep-orders.md");
    expect(await screen.findByTestId("record")).toBeTruthy();
    fireEvent.keyDown(list, { key: "Escape" });
    expect(await screen.findByTestId("first-look")).toBeTruthy();
  });

  it("shows a record's text without HTML, pictures or outside links", async () => {
    window.history.replaceState(null, "", "#/decisions?sel=docs/adr/0001-keep-orders.md");
    page();
    const text = await screen.findByTestId("record-text");
    // Title, status and date stand above it already.
    expect(text.textContent.startsWith("Context")).toBe(true);
    expect(text.textContent).toContain('<script>alert("x")</script>');
    expect(text.textContent).toContain("the manual (https://example.com/manual)");
    expect(screen.getByTestId("record-image").textContent).toBe("[Picture: Diagram] (https://example.com/tracker.png)");
    expect(text.querySelectorAll("img, script, iframe, a")).toHaveLength(0);
    // Links inside the repository open in the app.
    const links = within(text).getAllByTestId("record-link");
    expect(links.map((l) => l.textContent)).toEqual(["store.go", "the queue"]);
    fireEvent.click(links[1] ?? text);
    expect(window.location.hash).toContain("0002-queue.md");
    expect(await screen.findByTestId("record-refs")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "0004 Send mail through a provider" }));
    expect(window.location.hash).toContain("0004-provider.md");
  });

  it("names the code in one closed line, each assumption and reason once", async () => {
    window.history.replaceState(null, "", "#/decisions?sel=docs/adr/0001-keep-orders.md");
    const { unmount } = page();
    const code = await screen.findByTestId("code-named");
    const line = within(code).getByTestId("code-line");
    expect(line.textContent).toBe("Names 4 files, 1 route ·services/orders/store.goand 4 more· 1 not found");
    expect(within(code).queryAllByTestId("named-code")).toHaveLength(0);
    fireEvent.click(line);
    expect(within(code).getAllByTestId("named-code")).toHaveLength(5);
    expect(within(code).getByRole("link", { name: "GET /orders" }).getAttribute("href")).toContain("#/api?");
    expect(within(code).getByTestId("shared-assumption").textContent).toBe("1 of 5 is inferred: The record means this repository's route with that address, not another system's.");
    expect(within(code).getAllByRole("img", { name: /^Inferred\. The record means/ })).toHaveLength(1);
    expect(within(code).getByTestId("names-not-found").textContent).toBe("1 name not found in this repositoryNo file at this path. It may be planned, generated or an example.services/orders/old.go");
    // The choice is remembered in this browser.
    unmount();
    page();
    expect((await screen.findByTestId("code-line")).getAttribute("aria-expanded")).toBe("true");
  });

  it("says when the file is not the indexed one", async () => {
    window.history.replaceState(null, "", "#/decisions?sel=docs/adr/0001-keep-orders.md");
    page(fakeDecisionsClient(SHOP, { detail: { text: { state: "missing", text: "" } } }));
    expect((await screen.findByTestId("record-note")).textContent).toBe("This file no longer exists.");
    expect(screen.queryByTestId("record-text")).toBeNull();
  });

  it("groups several folders, which close and open", async () => {
    page(fakeDecisionsClient([...SHOP, { path: "docs/rfcs/0001-search.md", title: "Search", group: "not_read" }]));
    await screen.findByTestId("first-look");
    const folder = () => screen.getAllByTestId("decision-folder").filter((b) => b.textContent.startsWith("docs/adr"));
    expect(rows()).toHaveLength(5);
    fireEvent.click(folder()[0] ?? document.body);
    expect(rows()).toEqual(["0001 Search, Status not read"]);
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "ArrowRight" });
    expect(rows()).toHaveLength(5);
  });

  it("says that there are none, or that it is not known", async () => {
    const { unmount } = page(fakeDecisionsClient([]));
    expect((await screen.findByTestId("no-records")).textContent).toContain("No decision records found. Graphvein looks for records in folders such as docs/adr, docs/decisions and docs/rfcs.");
    unmount();
    page(fakeDecisionsClient([], { list: { known: false, reason: "before_pass", ide: null } }));
    const text = (await screen.findByTestId("no-records")).textContent;
    expect(text).not.toContain("No decision records found");
    expect(text).toContain("Re-index to see them.");
  });
});

const RFCS: Made[] = ["one", "two"].map((n, i) => ({ path: `docs/rfcs/000${String(i + 1)}-${n}.md`, title: n, group: "not_read" }));

const preview = { kind: "decision_folder", key: "docs/rfcs", value: "yes", source: "preset", in_index: true, note: null, refused: null, file: "graphvein.yaml", base_hash: "absent", text: "version: 1\n", diff: "+decisions:", class: "exact", summary: {}, items: { total: 0, items: [] }, checks: [], not_checked: [], next: "" } satisfies Preview;

describe("the question about a folder without any status", () => {
  it("shows what it writes before it writes it", async () => {
    const client = { preview: vi.fn(() => Promise.resolve(preview)), confirm: vi.fn(() => Promise.resolve({ reindex_needed: true })) };
    page(fakeDecisionsClient(RFCS), client);
    const box = await screen.findByTestId("folder-question");
    expect(box.textContent).toContain("None of the 2 records in docs/rfcs states a status. Do records in this folder count as accepted?");
    fireEvent.click(within(box).getByRole("button", { name: "Yes, they do" }));
    const write = await within(box).findByRole("button", { name: "Write it" });
    expect(client.preview).toHaveBeenCalledWith({ kind: "decision_folder", key: "docs/rfcs", preset: "yes" }, {});
    expect(client.confirm).not.toHaveBeenCalled();
    fireEvent.click(write);
    await waitFor(() => {
      expect(box.textContent).toBe("Written to graphvein.yaml. Re-index to see these records as accepted.");
    });
  });

  it("says that nothing was written when the server refuses", async () => {
    const client = { preview: () => Promise.reject(new Error("graphvein.yaml changed")), confirm: vi.fn() };
    page(fakeDecisionsClient(RFCS), client);
    fireEvent.click(await screen.findByRole("button", { name: "Yes, they do" }));
    expect((await screen.findByRole("alert")).textContent).toBe("graphvein.yaml was not changed: graphvein.yaml changed");
  });

  it("does not ask again after Leave as it is", async () => {
    const { unmount } = page(fakeDecisionsClient(RFCS));
    fireEvent.click(await screen.findByRole("button", { name: "Leave as it is" }));
    expect(screen.queryByTestId("folder-question")).toBeNull();
    expect(window.localStorage.getItem(LEFT_KEY)).toContain("docs/rfcs");
    unmount();
    page(fakeDecisionsClient(RFCS));
    await screen.findByTestId("first-look");
    expect(screen.queryByTestId("folder-question")).toBeNull();
  });

  it("names the declaration afterwards", async () => {
    page(fakeDecisionsClient(RFCS.map((r) => ({ ...r, group: "accepted", declared: { folder: "docs/rfcs", line: 9 } }))));
    const line = await screen.findByTestId("declared-folders");
    expect(line.textContent).toContain("2 records in docs/rfcs count as accepted");
    expect(within(line).getByTestId("declared-mark").title).toBe("graphvein.yaml:9: records in docs/rfcs count as accepted");
    expect(rows()[0]).toContain("accepted, declared by you");
  });
});

describe("NamedInDecisions", () => {
  it("is one closed line that opens to the records", async () => {
    const asked: (ListParams | string)[] = [];
    render(
      <DecisionsClientContext.Provider value={fakeDecisionsClient(SHOP.slice(0, 2), {}, asked)}>
        <NamedInDecisions name={rawId("x")} run="r" />
      </DecisionsClientContext.Provider>,
    );
    const button = await screen.findByRole("button", { name: /^Named in 2 decisions ?Keep orders in Postgres and 1 more$/ });
    expect(asked[0]).toMatchObject({ names: rawId("x") });
    expect(screen.queryAllByRole("link", { name: /Postgres/ })).toHaveLength(0);
    fireEvent.click(button);
    expect(screen.getByRole("link", { name: "Keep orders in Postgres" }).getAttribute("href")).toBe("#/decisions?sel=docs%2Fadr%2F0001-keep-orders.md");
  });

  it("shows nothing when no record names it or the answer fails", async () => {
    const failing: DecisionsClient = { ...fakeDecisionsClient(), list: () => Promise.reject(new Error("404")) };
    for (const client of [fakeDecisionsClient([]), failing]) {
      const { container, unmount } = render(
        <DecisionsClientContext.Provider value={client}>
          <NamedInDecisions name="a.go" run="r" />
        </DecisionsClientContext.Provider>,
      );
      await act(() => Promise.resolve());
      expect(container.textContent).toBe("");
      unmount();
    }
  });
});
