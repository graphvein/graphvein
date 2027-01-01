import type { IpcMain } from "electron";

export class Tray {
  constructor(private readonly ipc: IpcMain) {}

  register() {
    this.ipc.handle("tray:show", () => this.show());
  }

  private show() {
    return "shown";
  }
}
