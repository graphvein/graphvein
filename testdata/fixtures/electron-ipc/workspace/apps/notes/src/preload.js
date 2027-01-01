const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("notes", {
  name: () => ipcRenderer.invoke("app:name"),
  // The other app has the handler.
  play: () => ipcRenderer.invoke("player:play"),
});
