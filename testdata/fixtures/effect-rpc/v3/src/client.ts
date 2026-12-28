import { FetchHttpClient } from "@effect/platform";
import { RpcClient, RpcSerialization } from "@effect/rpc";
import type { RpcClientError } from "@effect/rpc/RpcClientError";
import { Context, Effect, Layer, ManagedRuntime, Stream } from "effect";
import { type Domain, Rpcs } from "./index";
import type { RpcGroup } from "@effect/rpc";

const ProtocolLive = RpcClient.layerProtocolHttp({ url: "http://localhost/rpc" }).pipe(
  Layer.provideMerge(FetchHttpClient.layer),
  Layer.provideMerge(RpcSerialization.layerJson),
);

export class Api extends Effect.Service<Api>()("Api", {
  scoped: RpcClient.make(Rpcs),
  dependencies: [ProtocolLive],
}) {}

export class Users extends Context.Tag("Users")<Users, RpcClient.RpcClient<RpcGroup.Rpcs<typeof Domain.UserRpcs>, RpcClientError>>() {}

const runtime = ManagedRuntime.make(Api.Default);
export const useRpc = () => runtime.runSync(Api);

export const withRpc = <A, E, R>(cb: (rpc: Api) => Effect.Effect<A, E, R>) => Effect.flatMap(Api, cb);

export const callTopLevel = async () => {
  const rpc = useRpc();
  return Effect.runPromise(rpc.UserUpdate({ name: "ada" }));
};

/** The part of a tag before its first dot is a member of the client. */
export const callNested = async () => {
  const rpc = useRpc() as Api;
  await Effect.runPromise(rpc.users.get({ id: "1" }));
  await Effect.runPromise(rpc.users["list.all"]().pipe(Stream.runDrain));
};

export const callThroughService = () => runtime.runPromise(withRpc((rpc) => rpc.FolderDelete()));

export const callThroughLayer = () =>
  Effect.gen(function* () {
    const users = yield* Users;
    yield* users.UserUpdate({ name: "bob" });
  }).pipe(Effect.provide(Layer.scoped(Users, RpcClient.make(Rpcs))), Effect.provide(ProtocolLive), Effect.runPromise);
