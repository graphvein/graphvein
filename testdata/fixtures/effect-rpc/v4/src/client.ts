import { Context, Effect, Layer, ManagedRuntime, Stream } from "effect";
import * as RpcClient from "effect/rpc/RpcClient";
import type { RpcClientError } from "effect/rpc/RpcClientError";
import type * as RpcGroup from "effect/rpc/RpcGroup";
import { ProtocolLive } from "./protocol";
import { Admin, All, Files } from "./rpcs";
import { METHODS } from "./tags";

/** A service whose layer makes the client. */
export class Api extends Context.Service<Api, RpcClient.FromGroup<typeof All, RpcClientError>>()("Api") {
  static readonly layer = Layer.effect(Api, RpcClient.make(All)).pipe(Layer.provide(ProtocolLive));
}

/** A service that only its type describes here. */
export class FilesApi extends Context.Service<FilesApi, RpcClient.RpcClient<RpcGroup.Rpcs<typeof Files>, RpcClientError>>()("FilesApi") {}

export const runtime = ManagedRuntime.make(Api.layer);

export const callThroughUse = () => runtime.runPromise(Api.use((client) => client.Ping()));

export const callThroughYield = () =>
  runtime.runPromise(
    Effect.gen(function* () {
      const client = yield* Api;
      const user = yield* client["users.get"]({ id: "1" });
      yield* client[METHODS.usersWatch]().pipe(Stream.runDrain);
      return user;
    }),
  );

export const callThroughPipe = () => runtime.runPromise(Api.pipe(Effect.flatMap((rpc) => rpc.ListUsers())));

export const callThroughFlatMap = () => runtime.runPromise(Effect.flatMap(Api, (rpc) => rpc["files.write"]({ path: "a" })));

export const callThroughRunSync = async () => {
  await runtime.runPromise(Effect.void);
  const client = runtime.runSync(Api);
  return runtime.runPromise(client.Ping());
};

const makeClient = () => RpcClient.make(Files).pipe(Effect.provide(ProtocolLive));

export const callThroughFunction = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const files = yield* makeClient();
      const read = files[METHODS.filesRead];
      yield* read().pipe(Stream.runDrain);
    }).pipe(Effect.scoped),
  );

type AdminClient = Effect.Success<ReturnType<typeof makeAdmin>>;
const makeAdmin = () => RpcClient.make(Admin);

function withAdmin<A, E>(run: (client: AdminClient) => Effect.Effect<A, E>) {
  return Effect.runPromise(makeAdmin().pipe(Effect.flatMap(run), Effect.provide(ProtocolLive), Effect.scoped));
}

export const callThroughCallback = () => withAdmin((admin) => admin["admin.files.write"]({ path: "b" }));

const withFiles = (run) => Effect.runPromise(Effect.flatMap(makeClient(), run).pipe(Effect.scoped));

export const callThroughUntypedCallback = () => withFiles((files) => files["files.write"]({ path: "c" }));

export const callFlat = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* RpcClient.make(All, { flatten: true });
      yield* client("Ping", undefined);
      yield* client(METHODS.filesWrite, { path: "d" });
    }).pipe(Effect.provide(ProtocolLive), Effect.scoped),
  );

interface Session {
  readonly client: RpcClient.FromGroup<typeof All, RpcClientError>;
}

const ping = (session: Session) => session.client.Ping();

export const callThroughProperty = () => runtime.runPromise(Api.use((client) => ping({ client })));

/** Not read: the method is given away, and the tag is computed. */
export const callUnread = (name: "Ping" | "ListUsers") =>
  runtime.runPromise(Api.use((client) => Effect.flatMap(Effect.void, client.Ping)));

export const callUnmatched = () => runtime.runPromise(Api.use((client) => (client as any).Extra()));
