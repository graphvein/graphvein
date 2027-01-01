import { Layer } from "effect";
import { HttpRouter } from "effect/http";
import * as HttpServer from "effect/http/HttpServer";
import { HttpApiBuilder } from "effect/http-api";
import { BulkApi, BulkLive, CrudLive, InnerLive, MainApi, MainLive, OtherLive, OuterApi, PickedApi, SpreadApi, SpreadLive, TakenLive } from "./apis";
import { Chosen, Explore, Mounted, Optional, Users, type OldRoute } from "./routes";

export type Served = OldRoute;
// A function of the repository that serves, handed on as a step.
const toFetch = <A, E>(layer: Layer.Layer<A, E, never>) => HttpRouter.toWebHandler(layer as never, { disableLogger: true });
// A function that builds the layer of the API it is given.
const layered = (api: typeof PickedApi) => HttpApiBuilder.layer(api);
const apis = Layer.mergeAll(HttpApiBuilder.layer(MainApi), HttpApiBuilder.layer(BulkApi), HttpApiBuilder.layer(OuterApi), HttpApiBuilder.layer(SpreadApi), layered(PickedApi), CrudLive).pipe(
  Layer.provide([MainLive, OtherLive, BulkLive, InnerLive, SpreadLive, TakenLive]),
);
export const webServer = () =>
  Layer.mergeAll(apis, Users, Optional, Mounted, Chosen, Explore).pipe(Layer.provide(HttpServer.layerServices), toFetch) as { handler: (request: Request) => Promise<Response> };
