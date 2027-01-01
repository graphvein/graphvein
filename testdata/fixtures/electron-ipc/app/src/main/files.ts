import type { IpcMain } from "electron";

// The caller gives ipcMain under another name.
export function registerFiles(ipc: IpcMain) {
  ipc.handle("files:list", () => ["a", "b"]);
  const { handle } = { handle: ipc.handle.bind(ipc) };
  handle("files:stat", () => 1);
}
