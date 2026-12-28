import { Effect, Layer, Schema, ServiceMap } from "effect";
import { FetchHttpClient } from "effect/unstable/http";
import { Rpc, RpcClient, type RpcClientError, RpcGroup, RpcSerialization, RpcServer } from "effect/unstable/rpc";

export class Jobs extends RpcGroup.make(
  Rpc.make("StartJob", { payload: { id: Schema.String }, success: Schema.Struct({ id: Schema.String }) }),
  Rpc.make("StopJob"),
) {}

const startJob = ({ id }: { id: string }) => Effect.succeed({ id });

export const JobsLive = Jobs.toLayer(Effect.succeed({ StartJob: startJob, StopJob: () => Effect.void }));

export const Route = RpcServer.layerHttp({ group: Jobs, path: "/rpc", protocol: "http" });

const ProtocolLive = RpcClient.layerProtocolHttp({ url: "http://localhost/rpc" }).pipe(
  Layer.provide(FetchHttpClient.layer),
  Layer.provide(RpcSerialization.layerJson),
);

export class JobsClient extends ServiceMap.Service<
  JobsClient,
  RpcClient.RpcClient<RpcGroup.Rpcs<typeof Jobs>, RpcClientError.RpcClientError>
>()("JobsClient") {
  static readonly layer = Layer.effect(JobsClient, RpcClient.make(Jobs)).pipe(Layer.provide(ProtocolLive));
}

export const callStop = () =>
  Effect.runPromise(
    Effect.gen(function* () {
      const client = yield* JobsClient;
      return yield* client.StopJob();
    }).pipe(Effect.provide(JobsClient.layer)),
  );
