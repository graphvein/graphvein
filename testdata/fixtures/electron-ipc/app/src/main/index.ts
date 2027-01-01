import { app, BrowserWindow, ipcMain, type IpcMainInvokeEvent } from "electron";
import * as Electron from "electron";
import path from "node:path";
import { CHANNELS, Channel, FILE_CLOSE, FILE_OPEN } from "../shared/channels";
import { loadNote, saveNote } from "./notes";
import { registerFiles } from "./files";
import { registerWindow } from "./window";
import { registerAll } from "./register";
import { onTrusted, trusted } from "./trusted";
import { Tray } from "./tray";
import { pushUpdates } from "./updates";

// Functions with a name and functions written in place.
ipcMain.handle(CHANNELS.load, loadNote);
ipcMain.handle("notes:save", async (_event, text: string) => {
  return saveNote(text);
});
Electron.ipcMain.on(CHANNELS.closed, () => note("closed"));
ipcMain.handleOnce("app:first-run", () => true);

// Both listeners of a channel get the message.
ipcMain.on("app:ready", () => note("ready one"));
ipcMain.once("app:ready", () => note("ready two"));

// A synchronous message answers through the event.
ipcMain.on("app:version", (event) => {
  event.returnValue = app.getVersion();
});

ipcMain.handle(Channel.Theme, () => "dark");
ipcMain.handle(FILE_OPEN, () => note("open"));
ipcMain.handle(FILE_CLOSE, () => note("close"));

// The same channel registered on two ways: which one runs is not known.
if (process.platform === "win32") {
  ipcMain.handle("app:shell", () => "cmd");
} else {
  ipcMain.handle("app:shell", () => "sh");
}

// A listener for `send` answers no `invoke`, and the other way round.
ipcMain.on("app:one-way", () => note("one way"));

// The program sends itself a message.
ipcMain.on("app:reload", () => note("reload"));
export function callReload() {
  ipcMain.emit("app:reload");
}

registerFiles(ipcMain);
registerAll({ app, ipc: ipcMain });
registerWindow();
trusted("trusted:read", (_event: IpcMainInvokeEvent, id: string) => id);
onTrusted("trusted:ping", ping);
new Tray(ipcMain).register();

function ping() {
  note("ping");
}

function note(text: string) {
  console.log(text);
}

export let main: BrowserWindow | null = null;

app.whenReady().then(() => {
  main = new BrowserWindow({
    show: false,
    webPreferences: { sandbox: false, preload: path.join(__dirname, "../preload/index.js") },
  });
  void main.loadFile(path.join(__dirname, "../page/index.html"));
  pushUpdates(main);
});

