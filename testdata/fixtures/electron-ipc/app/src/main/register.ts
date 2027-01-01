import type { App, IpcMain } from "electron";
import { ALL_WINDOW_CHANNELS } from "../shared/channels";

const handlers = {
  "table:read": async () => "read",
  "table:write": writeTable,
};

function writeTable() {
  return "written";
}

export function registerAll({ app, ipc }: { app: App; ipc: IpcMain }) {
  // One handler for each channel of a list.
  for (const channel of ALL_WINDOW_CHANNELS) {
    ipc.handle(channel, () => `${app.name} ${channel}`);
  }
  // A table of channels and handlers.
  for (const [channel, handler] of Object.entries(handlers)) {
    ipc.handle(channel, () => handler());
  }
  // A name put together from a list.
  ["copy", "paste"].forEach((name) => {
    ipc.on(`clipboard:${name}`, () => console.log(name));
  });
}
