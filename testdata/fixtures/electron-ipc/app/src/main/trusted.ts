import { ipcMain, type IpcMainEvent, type IpcMainInvokeEvent } from "electron";

/** Registers a handler that only the app's own page may call. */
export function trusted<R>(channel: string, listener: (event: IpcMainInvokeEvent, ...args: any[]) => R) {
  ipcMain.handle(channel, (event, ...args) => {
    if (!event.senderFrame) throw new Error("unknown sender");
    return listener(event, ...args);
  });
}

export function onTrusted(channel: string, listener: (event: IpcMainEvent) => void) {
  ipcMain.on(channel, (event) => {
    if (event.senderFrame) listener(event);
  });
}
