import { Layer } from "effect";
import { HttpRouter } from "effect/http";
import * as HttpServer from "effect/http/HttpServer";
import { HttpApiBuilder } from "effect/http-api";
import { ShopApi } from "./api";
import { FilesLive, SignedLive, UsersLive } from "./handlers";
import { AllRoutes } from "./routes";

const ApiLive = HttpApiBuilder.layer(ShopApi).pipe(Layer.provide([UsersLive, FilesLive]), Layer.provide(SignedLive));
export const webServer = () =>
  HttpRouter.toWebHandler(Layer.mergeAll(ApiLive, AllRoutes).pipe(Layer.provide(HttpServer.layerServices)), { disableLogger: true });
