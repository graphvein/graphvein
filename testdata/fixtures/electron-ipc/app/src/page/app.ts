import { desktop } from "./bridge";

export const callLoad = () => window.desktop.load("1");
export async function callSave() {
  const { save } = window.desktop;
  return save("text");
}
export const callClose = () => desktop().close();
export const callVersion = () => window.desktop?.version();
export const callTheme = () => (window as any).desktop.theme();
export const callOpen = () => window.desktop.open();
export const callCloseFile = () => window.desktop.closeFile();
export const callAnyChannel = () => window.desktop.invoke("window:maximize");
export const callTable = () => window.desktop.table.write();
export const callToolkit = () => (window as any).electron.ipcRenderer.invoke("table:read");

export const callBoth = () => window.desktop.both();
export const callLater = () => window.desktop.later();
export const callListen = () => window.desktop.onReady(() => {});
export const callPlatform = () => window.desktop.platform();
export const callUnknownMember = () => (window as any).desktop.nothing?.();
