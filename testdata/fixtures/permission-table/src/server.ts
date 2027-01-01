import { Effect } from "effect";
import { RpcServer } from "effect/rpc";
import { Notes } from "./rpcs";

export const NotesLive = Notes.toLayer({
  "notes.list": () => Effect.succeed([]),
  "notes.save": () => Effect.void,
  "notes.drop": () => Effect.void,
  "server.ping": () => Effect.void,
  "server.open": () => Effect.void,
});
export const ServerLive = RpcServer.layer(Notes);
