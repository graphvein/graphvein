// HttpLayerRouter of Effect 3 (EH-S5): a further prefix stands before the first.
import { HttpApiBuilder, HttpLayerRouter, HttpRouter, HttpServer, HttpServerResponse } from "@effect/platform";
import { Effect, Layer } from "effect";

const users = HttpLayerRouter.use((router) => router.prefixed("/api").prefixed("/v1").add("GET", "/users", HttpServerResponse.text("users")));
export const webServer = () => HttpLayerRouter.toWebHandler(users.pipe(Layer.provide(HttpServer.layerContext)), { disableLogger: true });

// EH-SU: the older routers are not read; the file says so.
export const older = HttpRouter.empty.pipe(HttpRouter.get("/older", HttpServerResponse.text("older")), HttpRouter.post("/older", HttpServerResponse.text("made")));
export const Health = HttpApiBuilder.Router.use((router) => router.get("/health", Effect.succeed(HttpServerResponse.text("ok"))));
