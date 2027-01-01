import type { IpcMainInvokeEvent } from "electron";

export function loadNote(_event: IpcMainInvokeEvent, id: string) {
  return readStore(id);
}

export function saveNote(text: string) {
  return text.length;
}

function readStore(id: string) {
  return `note ${id}`;
}
