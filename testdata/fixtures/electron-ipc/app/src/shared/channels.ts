export const CHANNELS = {
  load: "notes:load",
  save: "notes:save",
  closed: "notes:closed",
} as const;

export enum Channel {
  Theme = "app:theme",
  Zoom = "app:zoom",
}

const FILES = "files";
export const FILE_OPEN = `${FILES}:open`;
export const FILE_CLOSE = FILES + ":close";

export const WINDOW_CHANNELS = ["window:minimize", "window:maximize"] as const;
export const ALL_WINDOW_CHANNELS = [...WINDOW_CHANNELS, "window:restore"];
