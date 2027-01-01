import { ipcMain, ipcRenderer } from "electron";

ipcMain.handle("test:only", () => 1);
test("handler", () => ipcRenderer.invoke("test:only"));
