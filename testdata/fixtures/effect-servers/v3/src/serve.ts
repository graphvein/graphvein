// A function that serves the API it is given.
import { type HttpApi, HttpApiBuilder, HttpServer } from "@effect/platform";
import { Layer } from "effect";

export const serveApi = (api: Layer.Layer<HttpApi.Api>) =>
  api.pipe(Layer.merge(HttpServer.layerContext), HttpApiBuilder.toWebHandler);
