import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { callNoun, electronChannel, endpointNoun, ipcLabel } from "@/api/categories";
import { NeverCalled } from "@/sections/api/NeverCalled";
import { filterWords } from "@/sections/api/EndpointList";
import { TransportBadge } from "@/sections/api/parts";
import { ghostRows } from "@/sections/architecture/layers/parts";
import { groupLabel } from "@/sections/changes/words";
import { callChips, ipcCommands } from "@/sections/architecture/countWords";

const COUNTS = { files: 1, test_files: 0, manifests: 1, routes: 0, client_calls: 0, ipc_commands: 31, ipc_calls: 50, rpc_procedures: 0, rpc_calls: 0, wrapper_calls: 0, client_wrapper_calls: 0, ipc_wrapper_calls: 0, tables: 0 };

describe("the words of an Electron app (ADR 0155)", () => {
  it("speaks of channels and messages, beside Tauri of commands and channels", () => {
    expect([endpointNoun("tauri_ipc", 1, ["electron"]), endpointNoun("tauri_ipc", 31, ["electron"])]).toEqual(["channel", "channels"]);
    expect([callNoun("tauri_ipc", 1, ["electron"]), callNoun("tauri_ipc", 50, ["electron"])]).toEqual(["message", "messages"]);
    expect(endpointNoun("tauri_ipc", 34, ["electron", "tauri"])).toBe("commands and channels");
    expect([endpointNoun("tauri_ipc", 2, ["tauri"]), callNoun("tauri_ipc", 2, ["tauri"])]).toEqual(["commands", "invoke sites"]);
    expect(filterWords(["tauri_ipc"], [], ["electron"])).toBe("Filter channels");
    expect(filterWords(["tauri_ipc"], [], ["electron", "tauri"])).toBe("Filter channels and commands");
  });

  it("names the badge by its framework", () => {
    expect(render(<TransportBadge transport="tauri_ipc" frameworks={["electron"]} />).container.textContent).toBe("Electron IPC");
  });

  it("names the counts of a part of the map", () => {
    expect(ipcCommands({ ...COUNTS, ipc_framework: "electron" })).toBe("31 channels");
    expect(ipcCommands(COUNTS)).toBe("31 IPC commands");
    expect(callChips({ ...COUNTS, ipc_framework: "electron" }).map((c) => c.text)).toEqual(["50 messages"]);
  });

  it("says nothing of external clients for a channel without a message", () => {
    const { container } = render(
      <NeverCalled transport="tauri_ipc" framework="electron" repository="goose" scope="all" root={null} dynamicCount={0} neverCount={1} onReviewDynamic={() => undefined} onAllNever={() => undefined} />,
    );
    expect(container.textContent).toContain("No message in goose is linked to this channel.");
    expect(container.textContent).not.toContain("external clients");
  });
});

describe("the words of the map and of Changes", () => {
  it("names messages without a link by their reason", () => {
    const ghost = { component: "desktop", family: "tauri_ipc", row: "CE2", total: 3, by_status: { ambiguous: 1, unmatched: 2 } };
    expect(ghostRows([ghost], true).map((r) => r.text)).toEqual(["that fit several handlers", "for which no handler was found"]);
    expect(ghostRows([ghost]).map((r) => r.text)).toEqual(["that fit several routes", "without a matching route"]);
  });

  it("labels chips and groups by the framework", () => {
    expect([ipcLabel("endpoints", ["electron"]), ipcLabel("calls", ["electron"]), ipcLabel("calls", ["electron", "tauri"]), ipcLabel("calls", ["tauri"])]).toEqual(["IPC channels", "IPC messages", "IPC", "IPC calls"]);
    expect([groupLabel("ipc", "electron"), groupLabel("ipc", "mixed"), groupLabel("ipc")]).toEqual(["IPC channels and messages", "IPC", "IPC commands"]);
    expect(electronChannel("ipc_command:src/main.ts#start.HANDLE%20save")).toBe(true);
    expect(electronChannel("ipc_command:src/main.rs#main.COMMAND%20ON%20x")).toBe(false);
  });
});
