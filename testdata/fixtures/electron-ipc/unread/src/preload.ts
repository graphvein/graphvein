import { contextBridge, ipcRenderer } from "electron";

contextBridge.exposeInMainWorld("api", {
  pick: () => ipcRenderer.invoke("files:pick"),
  zoom: () => ipcRenderer.invoke("view:zoom", 2),
  title: () => ipcRenderer.invoke("page:title"),
  other: () => ipcRenderer.invoke("files:other"),
  session: (id: number) => ipcRenderer.send(`session:${id}`),
  closed: () => ipcRenderer.send("session:closed"),
});

// What the page can call is made when the code runs.
contextBridge.exposeInMainWorld("remote", new Proxy({}, { get: (_target, name) => () => ipcRenderer.invoke(String(name)) }));
