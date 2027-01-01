const { ipcMain } = require("electron");

ipcMain.handle("app:name", () => "player");
ipcMain.handle("player:play", play);

function play() {
  return true;
}
