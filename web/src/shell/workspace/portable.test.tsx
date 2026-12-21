// Portable mode (T129; ADR 0093 revision 1): the welcome card's line for
// a portable copy and its kept height (WS-59), and Settings' "Graphvein's
// data folder" row with the switch preview (WS-60).
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { StoreClient } from "@/api/store";
import type { Workspace } from "@/api/workspace";
import { StorageSection } from "@/sections/settings/StorageSection";
import { FirstRunCard } from "@/shell/workspace/AddFolder";
import { firstRunWords } from "@/shell/workspace/StorePlace";
import { WorkspaceProvider, type WorkspaceState } from "@/shell/workspace/WorkspaceRoot";
import { fakeStoreClient, fakeWorkspaceClient, rawEntry, refusedStore, storeSettings, workspaceDoc } from "@/test/workspaceFixtures";

const DATA = "/opt/graphvein-0.5.0/graphvein-data";

function stateOf(ws: Workspace, storeClient: StoreClient): WorkspaceState {
  return {
    workspace: ws,
    entry: ws.entries[0] ?? null,
    unknownLink: null,
    dismissUnknown: vi.fn(),
    switchTo: vi.fn(),
    refresh: vi.fn(),
    watch: vi.fn(),
    client: fakeWorkspaceClient(ws),
    storeClient,
    addRequest: null,
    openAdd: vi.fn(),
    closeAdd: vi.fn(),
  };
}

const portableSettings = () =>
  storeSettings({
    data_folder: { path: DATA, portable: true, portable_path: DATA, volume: "E:", switchable: true, reason: null, error: null },
    default_dir: { path: `${DATA}/stores`, source: "portable", env: "GRAPHVEIN_STORE_DIR", editable: true, reason: null, error: null },
  });

beforeEach(() => {
  window.history.replaceState(null, "", "/#/settings");
});

describe("welcome card (WS-59)", () => {
  it("words the store line for a portable copy and keeps its height while the server answers", async () => {
    expect(firstRunWords(portableSettings())).toEqual({ text: "Portable copy: settings and indexes are kept beside the program, in", path: DATA });
    // A folder chosen for new indexes keeps today's words.
    const chosen = storeSettings({ data_folder: portableSettings().data_folder, default_dir: { path: "/big", source: "stores_file", env: "GRAPHVEIN_STORE_DIR", editable: true, reason: null, error: null } });
    expect(firstRunWords(chosen)?.text).toBe("Indexes are kept in the folder chosen in Settings, not in your repositories:");

    let answer: (s: ReturnType<typeof storeSettings>) => void = () => undefined;
    const slow = { ...fakeStoreClient(portableSettings()), get: () => new Promise<ReturnType<typeof storeSettings>>((resolve) => { answer = resolve; }) };
    render(
      <WorkspaceProvider value={stateOf(workspaceDoc([]), slow)}>
        <FirstRunCard />
      </WorkspaceProvider>,
    );
    const placeholder = screen.getByTestId("first-run-store-placeholder");
    expect(placeholder.getAttribute("aria-hidden")).toBe("true");
    expect(placeholder.className).toContain("invisible");
    expect(screen.queryByTestId("first-run-store")).toBeNull();
    answer(portableSettings());
    const line = await screen.findByTestId("first-run-store");
    expect(line.textContent).toBe(`Portable copy: settings and indexes are kept beside the program, in ${DATA}. Change in Settings`);
    // The reserved line stays under the shorter real one, hidden.
    expect(screen.getByTestId("first-run-store-placeholder").className).toContain("invisible");
  });
});

describe("Graphvein's data folder (WS-60)", () => {
  const WS = workspaceDoc([rawEntry({ id: "miniflux~1", name: "miniflux", current: true, state: "open" })], "miniflux~1");

  it("shows the per-user folder and previews making the copy portable, then sends the check's confirm value", async () => {
    const client = fakeStoreClient(storeSettings());
    const state = stateOf(WS, client);
    render(
      <WorkspaceProvider value={state}>
        <StorageSection entryId="miniflux~1" />
      </WorkspaceProvider>,
    );
    const row = await screen.findByTestId("storage-data-folder");
    expect(row.textContent).toContain("Graphvein's data folder");
    expect(screen.getByTestId("storage-data-folder-path").textContent).toBe("/home/dev/.local/share/graphvein");
    expect(row.textContent).toContain("per-user");
    expect(screen.queryByTestId("storage-data-folder-relative")).toBeNull();
    fireEvent.click(screen.getByTestId("storage-portable-switch"));
    const dialog = await screen.findByTestId("storage-portable-dialog");
    await within(dialog).findByTestId("storage-portable-preview");
    expect(client.calls).toContain(`checkPortable true ${WS.token}`);
    expect(within(dialog).getByTestId("storage-portable-to").textContent).toBe(DATA);
    expect(within(dialog).getByTestId("storage-portable-moves").textContent).toContain("1 index in the default folder");
    expect(within(dialog).getByTestId("storage-portable-stays").textContent).toContain("/mnt/indexes/big-repo-1a2b3c4d");
    expect(within(dialog).getByTestId("storage-portable-relative").textContent).toContain("2 folders");
    expect(within(dialog).getByTestId("storage-portable-browser").textContent).toContain("Appearance");
    expect(within(dialog).getByTestId("storage-portable-space").textContent).toBe("The destination has 18.2 GB free; 48.2 MB is needed.");
    expect(dialog.textContent).toContain("Other Graphvein windows and commands must be closed first.");
    const confirm = within(dialog).getByTestId("storage-portable-confirm");
    expect(confirm.textContent).toBe("Move 1 index and make portable");
    fireEvent.click(confirm);
    await within(dialog).findByTestId("storage-portable-done");
    expect(client.calls).toContain(`switchPortable true PORT ${WS.token}`);
  });

  it("shows a portable copy with its relative-path note, and a refused switch with the server's reason", async () => {
    const client = fakeStoreClient(portableSettings(), { checkPortable: () => Promise.resolve(refusedStore("per_user_exists", "/home/dev/.config/graphvein/workspace.yaml exists already")) });
    render(
      <WorkspaceProvider value={stateOf(WS, client)}>
        <StorageSection entryId="miniflux~1" />
      </WorkspaceProvider>,
    );
    const row = await screen.findByTestId("storage-data-folder");
    expect(row.textContent).toContain("portable");
    expect(screen.getByTestId("storage-data-folder-relative").textContent).toBe("Paths on drive E: are stored relative to this folder, so the copy keeps working when the drive gets another letter.");
    const button = screen.getByTestId("storage-portable-switch");
    expect(button.textContent).toBe("Stop using portable mode…");
    fireEvent.click(button);
    const dialog = await screen.findByTestId("storage-portable-dialog");
    const refused = await within(dialog).findByTestId("storage-refused");
    expect(refused.getAttribute("data-code")).toBe("per_user_exists");
    expect(within(dialog).getByTestId<HTMLButtonElement>("storage-portable-confirm").disabled).toBe(true);
  });

  it("disables the switch with the server's reason when it cannot be checked here", async () => {
    const env = storeSettings({ data_folder: { path: "/home/dev/.local/share/graphvein", portable: false, portable_path: DATA, volume: null, switchable: false, reason: "GRAPHVEIN_STORE_DIR is set in the environment of graphvein serve", error: null } });
    render(
      <WorkspaceProvider value={stateOf(WS, fakeStoreClient(env))}>
        <StorageSection entryId="miniflux~1" />
      </WorkspaceProvider>,
    );
    await screen.findByTestId("storage-data-folder");
    expect(screen.getByTestId<HTMLButtonElement>("storage-portable-switch").disabled).toBe(true);
    await waitFor(() => {
      expect(screen.getByTestId("storage-portable-reason").textContent).toContain("GRAPHVEIN_STORE_DIR");
    });
  });
});
