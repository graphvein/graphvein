import { Context, Effect, Layer } from "effect";
import { RpcClient } from "effect/rpc";
import { ProtocolLive } from "./protocol";
import { Files } from "./rpcs";

/** Provided by a client and, for local work, by an object that sends nothing. */
export class Storage extends Context.Service<Storage, any>()("Storage") {}

export const remote = Layer.effect(Storage, RpcClient.make(Files)).pipe(Layer.provide(ProtocolLive));
export const memory = Layer.succeed(Storage, { "files.write": () => Effect.succeed(0) });

export const callStorage = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const storage = yield* Storage;
      return yield* storage["files.write"]({ path: "a" });
    }).pipe(Effect.provide(remote)),
  );
