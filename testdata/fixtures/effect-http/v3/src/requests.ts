// The same forms with Effect 3: @effect/platform puts no slash between a base
// and a path without one.
import { HttpClient, HttpClientRequest } from "@effect/platform";
import { Effect } from "effect";

export const sendRelease = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  const request = HttpClientRequest.get("https://releases.example/latest").pipe(
    HttpClientRequest.setHeader("accept", "application/json"),
  );
  yield* http.execute(request);
});
export class Store extends Effect.Service<Store>()("Store", {
  effect: Effect.gen(function* () {
    const http = yield* HttpClient.HttpClient;
    const client = http.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://store.example/v1/")));
    return { client };
  }),
}) {}
export const sendItems = Effect.gen(function* () {
  const { client } = yield* Store;
  yield* client.get("/items");
}).pipe(Effect.provide(Store.Default));
export const sendItem = Effect.gen(function* () {
  const store = yield* Store;
  yield* store.client.post("items/1");
}).pipe(Effect.provide(Store.Default));
export const sendGlued = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  yield* http.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://glued.example"))).get("items");
});
