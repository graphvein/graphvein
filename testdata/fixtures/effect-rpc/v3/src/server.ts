import { RpcSerialization, RpcServer } from "@effect/rpc";
import { HttpServer } from "@effect/platform";
import { Effect, Layer } from "effect";
import { Domain, Rpcs } from "./index";
import { UsersLive } from "./handlers";

const { handler } = RpcServer.toWebHandler(Domain.UserRpcs, {
  layer: Layer.mergeAll(UsersLive, RpcSerialization.layerJson, HttpServer.layerContext),
});

export const POST = (request: Request) => handler(request);

export const router = () => RpcServer.layerHttpRouter({ group: Rpcs, path: "/api/rpc", protocol: "http" });
export const app = () => Effect.scoped(RpcServer.toHttpApp(Domain.FolderRpcs));
