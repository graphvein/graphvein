import { Effect } from "effect";
import { RpcServer } from "effect/rpc";
import { Admin, All, Slim } from "./rpcs";

const RPC_PATH = "/rpc";

export const Route = RpcServer.layerHttp({ group: All, path: RPC_PATH, protocol: "http" });

export const adminApp = Effect.gen(function* () {
  return yield* RpcServer.toHttpEffect(Admin);
});

export const slimServer = RpcServer.make(Slim).pipe(Effect.scoped);
