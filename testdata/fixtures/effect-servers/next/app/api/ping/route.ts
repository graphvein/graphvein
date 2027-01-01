// EH-S7: the API in a Next.js route file. GET is the route of the file; the
// file has no POST, so the API's own is listed.
import { HttpApi, HttpApiBuilder, HttpApiEndpoint, HttpApiGroup, HttpServer } from "@effect/platform";
import { Effect, Layer, Schema } from "effect";

class Api extends HttpApi.make("ping").add(
  HttpApiGroup.make("root")
    .add(HttpApiEndpoint.get("ping", "/api/ping").addSuccess(Schema.String))
    .add(HttpApiEndpoint.post("pong", "/api/ping/pong").addSuccess(Schema.String)),
) {}
const Live = HttpApiBuilder.api(Api).pipe(
  Layer.provide(
    HttpApiBuilder.group(Api, "root", (handlers) =>
      handlers.handle("ping", () => Effect.succeed("ping")).handle("pong", () => Effect.succeed("pong")),
    ),
  ),
);
const { handler } = HttpApiBuilder.toWebHandler(Layer.mergeAll(Live, HttpServer.layerContext));
export const GET = (request: Request) => handler(request);
