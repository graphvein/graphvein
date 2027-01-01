import { Rpc, RpcGroup } from "effect/rpc";

export const METHODS = { list: "notes.list", save: "notes.save", drop: "notes.drop", ping: "server.ping", open: "server.open" } as const;
export const Notes = RpcGroup.make(
  Rpc.make(METHODS.list),
  Rpc.make(METHODS.save),
  Rpc.make(METHODS.drop),
  Rpc.make(METHODS.ping),
  Rpc.make(METHODS.open),
);
