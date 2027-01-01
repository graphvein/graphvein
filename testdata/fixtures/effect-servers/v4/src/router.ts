// The router itself, taken out of its context (EH-S4), with an API that nested
// functions build.
import { Effect, Layer, Schema } from "effect";
import * as Context from "effect/Context";
import { HttpEffect, HttpRouter } from "effect/http";
import * as HttpServer from "effect/http/HttpServer";
import { HttpApi, HttpApiBuilder, HttpApiEndpoint, HttpApiGroup } from "effect/http-api";

const EXTRA = [HttpApiEndpoint.get("size", "/queue/size", { success: Schema.String })] as const;
const makeGroup = (name: string) => HttpApiGroup.make("queue").add(...EXTRA).add(HttpApiEndpoint.get("depth", "/queue/depth", { success: Schema.String }).annotate(HttpApi.ParseOptions, {}));
const makeApi = (options: { readonly name: string }) => buildApi(options.name);
const buildApi = (name: string) => HttpApi.make("worker").add(makeGroup(name));
export const WorkerApi = makeApi({ name: "w" });
const QueueLive = HttpApiBuilder.group(WorkerApi, "queue", (handlers) => handlers.handle("depth", () => Effect.succeed("depth")).handle("size", () => Effect.succeed("size")));

export const workerServer = () => {
  const api = HttpApiBuilder.layer(WorkerApi).pipe(Layer.provide(QueueLive), Layer.provideMerge(HttpRouter.layer), Layer.provide(HttpServer.layerServices));
  return Effect.map(Layer.build(api), (context) =>
    Context.get(context, HttpRouter.HttpRouter).asHttpEffect().pipe(HttpEffect.toWebHandlerWith(context)),
  );
};
