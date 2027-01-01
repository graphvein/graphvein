import type { Method, Registry } from "./service";

export const pick: Method = {
  channel: "files:pick",
  handler: (value) => value,
};

const zoom = (value: unknown) => value;
export const setZoom: Method = { channel: "view:zoom", handler: zoom };

export const install = (container: { get(name: string): Registry }) => {
  const registry = container.get("registry");
  registry.handle(pick);
  registry.handle(setZoom);
};
