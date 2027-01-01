import { ipcMain } from "electron";

// The default value counts: the call gives nothing.
export function registerWindow(ipc: Pick<typeof ipcMain, "handle"> = ipcMain) {
  ipc.handle("window:title", () => "Notes");
}

// Nothing calls this function, so it registers nothing.
export function neverCalled(channel: string) {
  ipcMain.handle(channel, () => null);
}

// An object of the project with a function of the same name is not ipcMain.
const bus = { handle(_name: string, _run: () => void) {} };
bus.handle("bus:handle", () => {});
