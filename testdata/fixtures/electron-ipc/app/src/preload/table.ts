import { ipcRenderer } from "electron";

export const tableApi = {
  read: () => ipcRenderer.invoke("table:read"),
  write: () => ipcRenderer.invoke("table:write"),
};
