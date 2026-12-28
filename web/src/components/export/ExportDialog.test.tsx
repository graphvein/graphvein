// The one export dialog: the format, the rows, the sheets' first rows, what is
// said before saving, and the guard of the server's answer.

import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { httpExportClient, parseExportPreview, type ExportClient } from "@/api/export";
import { ExportButton } from "@/components/export/ExportButton";
import type { ShownRows } from "@/components/export/ExportDialog";
import { fakeExportClient, previewFixture } from "@/test/exportFixtures";

const SHOWN: ShownRows = { label: "The 2 routes shown", rows: { routes: ["a", "b"] } };

async function open(client: ExportClient, shown: ShownRows | null = SHOWN) {
  render(<ExportButton workbook="routes" title="Export routes" all="All 5 routes" shown={shown} docs client={client} />);
  fireEvent.click(screen.getByRole("button", { name: "Export routes" }));
  const dialog = await screen.findByTestId("export-dialog");
  await within(dialog).findByText("/a");
  return dialog;
}

const made = vi.fn(() => "blob:x");
const saveButton = () => screen.getByTestId<HTMLButtonElement>("export-save");

beforeEach(() => {
  made.mockClear();
  URL.createObjectURL = made;
  URL.revokeObjectURL = vi.fn();
});

describe("the export dialog", () => {
  it("starts with Excel and the rows shown, and asks again for all", async () => {
    const asked: string[] = [];
    const dialog = await open(fakeExportClient(asked));
    expect(within(dialog).getByRole("button", { name: "Excel" }).getAttribute("aria-pressed")).toBe("true");
    expect(within(dialog).getByRole<HTMLInputElement>("radio", { name: "The 2 routes shown" }).checked).toBe(true);
    expect(asked.map((a) => JSON.parse(a) as object)).toEqual([{ workbook: "routes", docs: true, rows: { routes: ["a", "b"] } }]);
    fireEvent.click(within(dialog).getByRole("radio", { name: "All 5 routes" }));
    await waitFor(() => { expect(asked.map((a) => JSON.parse(a) as object)[1]).toEqual({ workbook: "routes", docs: true }); });
  });

  it("shows the first sheet with rows, the count, and each sheet on a click", async () => {
    const dialog = await open(fakeExportClient(), null);
    expect(within(dialog).queryByRole("radio")).toBeNull();
    expect(screen.getByTestId("export-sheets").textContent).toBe("About First 1,234Second 0");
    expect(screen.getAllByTestId("export-row")).toHaveLength(2);
    expect(screen.getByTestId("export-note").textContent).toContain("The first 2 of 1,234 rows.");
    fireEvent.click(within(dialog).getByRole("button", { name: "Second 0" }));
    expect(within(dialog).getByText("No rows.")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "About" }));
    expect(within(dialog).getByText("shop")).toBeTruthy();
  });

  it("saves under the name of the format and says what the file lists", async () => {
    const asked: string[] = [];
    const note = "This file lists where 14 passwords and tokens stand. It does not contain their values.";
    const dialog = await open(fakeExportClient(asked, { note }));
    expect(screen.getByTestId("export-warning").textContent).toBe(note);
    await waitFor(() => { expect(saveButton().disabled).toBe(false); });
    expect(saveButton().textContent).toBe("Save shop-routes.xlsx");
    fireEvent.click(within(dialog).getByRole("button", { name: "CSV" }));
    expect(saveButton().textContent).toBe("Save shop-routes-csv.zip");
    fireEvent.click(saveButton());
    await within(dialog).findByText("Saved");
    expect(made).toHaveBeenCalledTimes(1);
    expect(JSON.parse(asked.at(-1) ?? "")).toEqual({ workbook: "routes", docs: true, rows: { routes: ["a", "b"] }, format: "csv" });
  });

  it("copies the shown sheet as CSV, and no workbook", async () => {
    const asked: string[] = [];
    const write = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", { value: { writeText: write }, configurable: true });
    const dialog = await open(fakeExportClient(asked));
    const copy = within(dialog).getByRole<HTMLButtonElement>("button", { name: "Copy" });
    expect(copy.disabled).toBe(true);
    fireEvent.click(within(dialog).getByRole("button", { name: "CSV" }));
    await waitFor(() => { expect(copy.disabled).toBe(false); });
    fireEvent.click(copy);
    await within(dialog).findByText("Copied");
    expect(write).toHaveBeenCalledWith("path\n/a\n");
    expect(JSON.parse(asked.at(-1) ?? "")).toMatchObject({ format: "csv", sheet: "first" });
  });

  it("says why a file could not be made", async () => {
    const dialog = await open(fakeExportClient([], {}, () => Promise.reject(new Error("the index changed"))));
    await waitFor(() => { expect(saveButton().disabled).toBe(false); });
    fireEvent.click(saveButton());
    expect((await within(dialog).findByRole("alert")).textContent).toBe("the index changed");
  });
});

describe("the export client", () => {
  it("reads a preview and refuses another form", () => {
    expect(parseExportPreview({ api_version: 0, ...previewFixture("routes") })).toEqual(previewFixture("routes"));
    expect(() => parseExportPreview({ ...previewFixture("routes"), sheets: [{ key: "a" }] })).toThrow(/not as expected/);
  });

  it("posts the request for a file", async () => {
    const fetched = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("PK"));
    const file = await httpExportClient.file({ workbook: "tables" }, "xlsx");
    expect(await file.text()).toBe("PK");
    const [path, init] = fetched.mock.calls[0] ?? [];
    expect(path).toBe("/api/v0/export");
    expect(init).toMatchObject({ method: "POST", body: '{"workbook":"tables","format":"xlsx"}' });
    fetched.mockRestore();
  });
});
