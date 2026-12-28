import { Effect } from "effect";
import { RpcTest } from "effect/rpc";
import { UsersLive } from "./handlers";
import { Users } from "./rpcs";

export const callTest = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcTest.makeClient(Users);
      return yield* client.ListUsers();
    }).pipe(Effect.provide(UsersLive), Effect.scoped),
  );
