const { ipcMain } = require("electron");

ipcMain.handle("app:name", () => "notes");
