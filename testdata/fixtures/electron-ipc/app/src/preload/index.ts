import { contextBridge, ipcRenderer } from "electron";
import { electronAPI } from "@electron-toolkit/preload";
import { CHANNELS, Channel, FILE_CLOSE, FILE_OPEN } from "../shared/channels";
import { tableApi } from "./table";

const send = (channel: string, ...args: unknown[]) => ipcRenderer.send(channel, ...args);

const desktop = {
  load: (id: string) => ipcRenderer.invoke(CHANNELS.load, id),
  save: async (text: string) => {
    const size = await ipcRenderer.invoke(CHANNELS.save, text);
    return size as number;
  },
  close() {
    send("notes:closed");
  },
  version: () => ipcRenderer.sendSync("app:version"),
  theme: () => ipcRenderer.invoke(Channel.Theme),
  open: () => new Promise((resolve) => resolve(ipcRenderer.invoke(FILE_OPEN))),
  closeFile: () => ipcRenderer.invoke(FILE_CLOSE),
  // Any channel the page names.
  invoke: (channel: string, ...args: unknown[]) => ipcRenderer.invoke(channel, ...args),
  // Two channels: a call of the page is linked to neither.
  both: () => {
    ipcRenderer.send("clipboard:copy");
    ipcRenderer.send("clipboard:paste");
  },
  // The message goes out later, from a function inside.
  later: () => {
    setTimeout(() => ipcRenderer.send("app:ready"), 10);
  },
  onReady: (run: (version: string) => void) => {
    const listener = (_event: unknown, version: string) => run(version);
    ipcRenderer.on("updates:ready", listener);
    return () => ipcRenderer.removeListener("updates:ready", listener);
  },
  platform: () => process.platform,
  table: tableApi,
};

ipcRenderer.on("updates:progress", showProgress);
ipcRenderer.once("updates:answer", () => {});

function showProgress(_event: unknown, value: number) {
  console.log(value);
}

contextBridge.exposeInMainWorld("desktop", desktop);
contextBridge.exposeInMainWorld("electron", electronAPI);

export type Desktop = typeof desktop;

// Messages the preload script sends itself.
export const callReady = () => ipcRenderer.send("app:ready");
export const callFirstRun = () => ipcRenderer.invoke("app:first-run");
export const callShell = () => ipcRenderer.invoke("app:shell");
export const callOneWay = () => ipcRenderer.send("app:one-way");
export const callWrongWay = () => ipcRenderer.invoke("app:one-way");
export const callMissing = () => ipcRenderer.invoke("app:missing");
export const callFilesList = () => ipcRenderer.invoke("files:list");
export const callFilesStat = () => ipcRenderer.invoke("files:stat");
export const callTray = () => ipcRenderer.invoke("tray:show");
export const callTitle = () => ipcRenderer.invoke("window:title");
export const callTrusted = () => ipcRenderer.invoke("trusted:read", "1");
export const callPing = () => ipcRenderer.postMessage("trusted:ping", null);
export const callAsk = () => ipcRenderer.send("updates:ask");
export const callCopy = () => ipcRenderer.send("clipboard:copy");
export const callRestore = () => ipcRenderer.invoke("window:restore");
export const callEither = (copy: boolean) => ipcRenderer.invoke(copy ? "files:list" : "files:nothing");
export const callTestOnly = () => ipcRenderer.invoke("test:only");
export const callHost = () => ipcRenderer.sendToHost("app:ready");
