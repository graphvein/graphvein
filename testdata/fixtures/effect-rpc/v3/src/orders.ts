import { FetchHttpClient } from "@effect/platform";
import { Rpc, RpcClient, RpcGroup, RpcSerialization } from "@effect/rpc";
import { Effect, Layer, Stream } from "effect";
import * as Requests from "./requests";
import { GetOrder } from "./requests";

/** Procedures of request classes (ER-P5). */
export const Orders = RpcGroup.make(Rpc.fromTaggedRequest(GetOrder), Rpc.fromTaggedRequest(Requests.WatchOrders));
export const Unread = RpcGroup.make(Rpc.fromTaggedRequest(Requests.Hidden as any));

const ProtocolLive = RpcClient.layerProtocolHttp({ url: "http://localhost/rpc" }).pipe(Layer.provideMerge(FetchHttpClient.layer), Layer.provideMerge(RpcSerialization.layerJson));

/** A service whose class has its members, and one whose class has not (ER-C4). */
export class OrderApi extends Effect.Service<OrderApi>()("OrderApi", {
  accessors: true,
  scoped: Effect.gen(function* () {
    const client = yield* RpcClient.make(Orders);
    return { client };
  }),
  dependencies: [ProtocolLive],
}) {}
export class PlainApi extends Effect.Service<PlainApi>()("PlainApi", {
  scoped: Effect.gen(function* () {
    const client = yield* RpcClient.make(Orders);
    return { client };
  }),
  dependencies: [ProtocolLive],
}) {}

export const callAccessor = () =>
  Effect.gen(function* () {
    const orders = yield* OrderApi.client;
    yield* orders.GetOrder({ id: "1" });
    yield* orders.WatchOrders({}).pipe(Stream.runDrain);
  }).pipe(Effect.provide(OrderApi.Default), Effect.scoped, Effect.runPromise);

export const callNoAccessor = () =>
  Effect.gen(function* () {
    const orders = yield* (PlainApi as any).client;
    yield* orders.GetOrder({ id: "1" });
  }).pipe(Effect.provide(PlainApi.Default), Effect.scoped, Effect.runPromise as any);
