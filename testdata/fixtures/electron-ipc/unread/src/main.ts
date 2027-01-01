import { app, BrowserWindow, ipcMain } from "electron";
import path from "node:path";
import { install } from "./methods";
import { container } from "./container";
import { provide } from "./service";

provide(container);
install(container);

// The channel is made when the program runs.
ipcMain.on(`session:${process.pid}`, () => {});

app.whenReady().then(() => {
  const window = new BrowserWindow({ webPreferences: { preload: path.join(__dirname, "preload.js") } });
  // This handler answers one page.
  window.webContents.ipc.handle("page:title", () => "title");
  // This listener gets every message of the page.
  window.webContents.on("ipc-message", (_event, channel) => console.log(channel));
  window.webContents.send(process.env.CHANNEL ?? "", 1);
});
