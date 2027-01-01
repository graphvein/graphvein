import { type BrowserWindow, ipcMain } from "electron";
import { CHANNELS } from "../shared/channels";

function broadcast(window: BrowserWindow, channel: string, value: unknown) {
  if (!window.isDestroyed()) window.webContents.send(channel, value);
}

export function pushUpdates(window: BrowserWindow) {
  window.webContents.once("did-finish-load", () => {
    window.webContents.send("updates:ready", "1.2.0");
    broadcast(window, "updates:progress", 10);
    broadcast(window, "updates:nobody", 0);
  });
}

ipcMain.on("updates:ask", (event) => {
  event.reply("updates:answer", CHANNELS.load);
});
