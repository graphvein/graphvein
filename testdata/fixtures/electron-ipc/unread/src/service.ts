import { ipcMain } from "electron";

export interface Method {
  readonly channel: string;
  readonly handler: (value: unknown) => unknown;
}

export interface Registry {
  handle(method: Method): void;
}

// The program gets this object from a container that is not read.
export const provide = (container: { set(name: string, value: Registry): void }) =>
  container.set("registry", {
    handle: ({ channel, handler }) => {
      ipcMain.handle(channel, (_event, value) => handler(value));
    },
  });
