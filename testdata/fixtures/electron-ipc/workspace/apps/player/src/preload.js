const electron = require("electron");

electron.contextBridge.exposeInMainWorld("player", {
  name: () => electron.ipcRenderer.invoke("app:name"),
  play: () => electron.ipcRenderer.invoke("player:play"),
});
